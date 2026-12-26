// Package service 节假日查询与刷新业务层：
//   - 查询优先返回数据库中的法定节假日/调休安排，表中无记录时按周末规则判断
//   - 刷新同时拉取当年与次年数据，进程内并发调用合并为一次，跨实例经 leases 表租约互斥并在事务内原子替换
//   - 启动时库里已有今年数据则放到后台刷新，连今年数据都没有时同步拉取失败则拒绝启动
package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/kzw200015/gokit/background"
	"github.com/kzw200015/gokit/database"
	"github.com/kzw200015/gokit/httpx/apierr"
	"golang.org/x/sync/errgroup"

	"github.com/kzw200015/holiday-api/internal/holiday"
	"github.com/kzw200015/holiday-api/internal/holiday/dao"
	"github.com/kzw200015/holiday-api/internal/locks"
)

const (
	startupRefreshTaskID = "holiday-startup-refresh"
	dailyRefreshTaskID   = "holiday-daily-refresh"
	invalidDateMessage   = "日期要写成 YYYY-MM-DD，且是真实存在的一天"
)

var (
	// ErrRefreshInProgress 另一实例正持有节假日刷新租约。
	ErrRefreshInProgress = errors.New("holiday refresh already in progress")

	errInvalidDate = apierr.ErrBadRequest.WithMessage(invalidDateMessage)
)

// Detail 某一天的节假日查询结果；name 为空表示该日不在法定节假日安排内（普通工作日或普通周末）。
type Detail struct {
	Date     string `json:"date"`
	IsOffDay bool   `json:"isOffDay"`
	Name     string `json:"name"`
}

type refreshCall struct {
	done chan struct{}
	err  error
}

// Service 节假日领域的业务服务。
type Service struct {
	pool   *pgxpool.Pool
	q      *dao.Queries
	source holiday.Source
	bg     *background.Manager
	logger *slog.Logger

	mu       sync.Mutex
	inflight *refreshCall
}

// NewService 构造节假日服务（只组装对象，不做 IO）。
func NewService(pool *pgxpool.Pool, source holiday.Source, bg *background.Manager, logger *slog.Logger) *Service {
	if pool == nil {
		panic("holiday/service: nil pool")
	}
	if source == nil {
		panic("holiday/service: nil source")
	}
	if bg == nil {
		panic("holiday/service: nil background manager")
	}
	if logger == nil {
		panic("holiday/service: nil logger")
	}
	return &Service{
		pool:   pool,
		q:      dao.New(pool),
		source: source,
		bg:     bg,
		logger: logger,
	}
}

// Query 查询指定日期（rawDate 为空时取北京时间的今天）是否为休息日及节假日名称。
func (s *Service) Query(ctx context.Context, rawDate string) (Detail, error) {
	var target time.Time
	if rawDate == "" {
		target = holiday.ChinaToday(time.Now())
	} else {
		parsed, ok := holiday.ParseDate(rawDate)
		if !ok {
			return Detail{}, errInvalidDate
		}
		target = parsed
	}

	row, err := s.q.GetHolidayDay(ctx, target)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			wd := target.Weekday()
			return Detail{
				Date:     target.Format(holiday.DateLayout),
				IsOffDay: wd == time.Saturday || wd == time.Sunday,
				Name:     "",
			}, nil
		}
		return Detail{}, fmt.Errorf("get holiday day %s: %w", target.Format(holiday.DateLayout), err)
	}

	return Detail{
		Date:     row.Date.Format(holiday.DateLayout),
		IsOffDay: row.IsOffDay,
		Name:     row.Name,
	}, nil
}

// RefreshOnStartup 启动阶段的节假日刷新：
//   - 库里已有今年安排时放到后台异步刷新，不阻塞启动，失败仅记日志
//   - 库里没有今年安排时同步拉取，失败则拒绝启动，避免服务带着空表返回错误结果
func (s *Service) RefreshOnStartup(ctx context.Context) error {
	year := holiday.ChinaYear(time.Now())
	has, err := s.hasYear(ctx, year)
	if err != nil {
		return fmt.Errorf("check holiday year %d: %w", year, err)
	}
	if has {
		if err := s.bg.Add(startupRefreshTaskID, func(taskCtx context.Context) {
			if err := s.Refresh(taskCtx); err != nil && !errors.Is(err, context.Canceled) {
				if errors.Is(err, ErrRefreshInProgress) {
					s.logger.InfoContext(taskCtx, "已有其他实例正在刷新节假日数据，跳过本次启动刷新")
					return
				}
				s.logger.ErrorContext(taskCtx, "启动时刷新节假日数据失败，先用库里已有的数据", "error", err)
			}
		}); err != nil && !errors.Is(err, background.ErrTaskExists) {
			return fmt.Errorf("schedule startup holiday refresh: %w", err)
		}
		return nil
	}

	if err := s.Refresh(ctx); err != nil {
		return fmt.Errorf("库里没有今年的节假日安排，启动时又没拉到: %w", err)
	}
	return nil
}

// Start 向中心后台任务管理器注册每日北京时间 04:30 的定时刷新循环。
func (s *Service) Start() error {
	return s.bg.Add(dailyRefreshTaskID, s.runDailyRefresh)
}

func (s *Service) runDailyRefresh(ctx context.Context) {
	timer := time.NewTimer(holiday.DurationUntilNextDailyRefresh(time.Now()))
	defer timer.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
		if ctx.Err() != nil {
			return
		}
		if err := s.Refresh(ctx); err != nil && ctx.Err() == nil {
			if errors.Is(err, ErrRefreshInProgress) {
				s.logger.InfoContext(ctx, "已有其他实例正在刷新节假日数据，跳过本次定时刷新")
			} else {
				s.logger.ErrorContext(ctx, "定时刷新节假日数据失败", "error", err)
			}
		}
		if ctx.Err() != nil {
			return
		}
		timer.Reset(holiday.DurationUntilNextDailyRefresh(time.Now()))
	}
}

// Refresh 刷新当年与次年的节假日数据；同一进程内的并发调用会合并为一次执行，多实例经租约互斥。
func (s *Service) Refresh(ctx context.Context) error {
	s.mu.Lock()
	if call := s.inflight; call != nil {
		s.mu.Unlock()
		select {
		case <-call.done:
			return call.err
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	call := &refreshCall{done: make(chan struct{})}
	s.inflight = call
	s.mu.Unlock()

	err := s.refreshWithLease(ctx)

	s.mu.Lock()
	call.err = err
	s.inflight = nil
	close(call.done)
	s.mu.Unlock()

	return err
}

func (s *Service) refreshWithLease(ctx context.Context) error {
	lease, ok, err := database.TryLease(ctx, s.pool, s.logger, locks.LeaseHolidayRefresh)
	if err != nil {
		return err
	}
	if !ok {
		return ErrRefreshInProgress
	}
	defer lease.Release()

	leaseCtx := lease.Context()
	year := holiday.ChinaYear(time.Now())
	years := [2]int{year, year + 1}
	fetched := make([][]holiday.Day, len(years))

	// 外部网络请求在事务外并行执行，任一年拉取或校验失败即整体放弃写入
	g, fetchCtx := errgroup.WithContext(leaseCtx)
	for i, y := range years {
		g.Go(func() error {
			days, err := s.source.FetchYear(fetchCtx, y)
			if err != nil {
				return err
			}
			fetched[i] = days
			return nil
		})
	}
	if err := g.Wait(); err != nil {
		return err
	}

	for i, y := range years {
		if err := s.replaceYear(leaseCtx, lease, y, fetched[i]); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) replaceYear(ctx context.Context, lease *database.Lease, year int, days []holiday.Day) error {
	// 一年的安排公布后不会变回空列表；拉到空说明尚未发布或上游异常，绝不能清掉已有安排
	if len(days) == 0 {
		s.logger.InfoContext(ctx, "节假日安排尚未发布", "year", year)
		return nil
	}

	start, end := holiday.YearRange(year)
	dates := make([]time.Time, len(days))
	isOffDays := make([]bool, len(days))
	names := make([]string, len(days))
	for i, d := range days {
		dates[i] = d.Date
		isOffDays[i] = d.IsOffDay
		names[i] = d.Name
	}

	if err := lease.InTx(ctx, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		if err := q.DeleteHolidayDaysInRange(ctx, dao.DeleteHolidayDaysInRangeParams{
			StartDate: start,
			EndDate:   end,
		}); err != nil {
			return fmt.Errorf("delete holiday days %d: %w", year, err)
		}
		if err := q.InsertHolidayDays(ctx, dao.InsertHolidayDaysParams{
			Dates:     dates,
			IsOffDays: isOffDays,
			Names:     names,
		}); err != nil {
			return fmt.Errorf("insert holiday days %d: %w", year, err)
		}
		return nil
	}); err != nil {
		return err
	}

	s.logger.InfoContext(ctx, "已刷新节假日安排", "year", year, "days", len(days))
	return nil
}

func (s *Service) hasYear(ctx context.Context, year int) (bool, error) {
	start, end := holiday.YearRange(year)
	return s.q.HasHolidayDaysInRange(ctx, dao.HasHolidayDaysInRangeParams{
		StartDate: start,
		EndDate:   end,
	})
}
