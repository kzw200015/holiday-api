package service_test

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/kzw200015/gokit/database"
	"github.com/kzw200015/gokit/httpx/apierr"

	"github.com/kzw200015/holiday-api/internal/holiday"
	holidaysvc "github.com/kzw200015/holiday-api/internal/holiday/service"
	"github.com/kzw200015/holiday-api/internal/locks"
	"github.com/kzw200015/holiday-api/internal/testenv"
)

func TestMain(m *testing.M) { testenv.Main(m) }

func TestQueryRules(t *testing.T) {
	t.Parallel()

	env := testenv.New(t)
	year := holiday.ChinaYear(time.Now())
	env.Source.SetFetch(func(_ context.Context, y int) ([]holiday.Day, error) {
		if y != year {
			return nil, nil
		}
		return []holiday.Day{
			{Date: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), IsOffDay: true, Name: "元旦"},
			{Date: time.Date(2026, 1, 4, 0, 0, 0, 0, time.UTC), IsOffDay: false, Name: "元旦"},
		}, nil
	})
	// 直接把 2026 年的样例数据插入，不依赖系统年份恰好为 2026
	if _, err := env.Pool.Exec(t.Context(),
		`INSERT INTO holiday_days (date, is_off_day, name) VALUES ('2026-01-01', true, '元旦'), ('2026-01-04', false, '元旦')`,
	); err != nil {
		t.Fatalf("seed holiday_days: %v", err)
	}

	tests := []struct {
		name string
		date string
		want holidaysvc.Detail
	}{
		{"表内法定假日", "2026-01-01", holidaysvc.Detail{Date: "2026-01-01", IsOffDay: true, Name: "元旦"}},
		{"表内调休上班的周日优先于周末规则", "2026-01-04", holidaysvc.Detail{Date: "2026-01-04", IsOffDay: false, Name: "元旦"}},
		{"表外普通周六按周末判断", "2026-01-10", holidaysvc.Detail{Date: "2026-01-10", IsOffDay: true, Name: ""}},
		{"表外普通周三按工作日判断", "2026-01-07", holidaysvc.Detail{Date: "2026-01-07", IsOffDay: false, Name: ""}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := env.Holidays.Query(t.Context(), tt.date)
			if err != nil {
				t.Fatalf("Query(%q) err = %v", tt.date, err)
			}
			if diff := cmp.Diff(tt.want, got); diff != "" {
				t.Errorf("Detail (-want +got):\n%s", diff)
			}
		})
	}

	for _, invalid := range []string{"2026-1-4", "2026-02-30"} {
		_, err := env.Holidays.Query(t.Context(), invalid)
		if !errors.Is(err, apierr.ErrBadRequest) {
			t.Errorf("Query(%q) err = %v, want apierr.ErrBadRequest", invalid, err)
		}
	}
}

func TestRefreshAtomicReplaceAndGuards(t *testing.T) {
	t.Parallel()

	env := testenv.New(t)
	year := holiday.ChinaYear(time.Now())
	jan01 := time.Date(year, time.January, 1, 0, 0, 0, 0, time.UTC)
	jan02 := time.Date(year, time.January, 2, 0, 0, 0, 0, time.UTC)
	// 选当年第一个周日作为调休上班日，确保删除后必然按周末规则变为 true
	firstSunday := jan01
	for firstSunday.Weekday() != time.Sunday || firstSunday.Equal(jan01) || firstSunday.Equal(jan02) {
		firstSunday = firstSunday.AddDate(0, 0, 1)
	}

	env.Source.SetFetch(func(_ context.Context, y int) ([]holiday.Day, error) {
		if y != year {
			return nil, nil
		}
		return []holiday.Day{
			{Date: jan01, IsOffDay: true, Name: "元旦"},
			{Date: firstSunday, IsOffDay: false, Name: "元旦"},
		}, nil
	})
	if err := env.Holidays.Refresh(t.Context()); err != nil {
		t.Fatalf("initial Refresh err = %v", err)
	}

	// 1. 拉到空列表时不动库
	env.Source.SetFetch(func(context.Context, int) ([]holiday.Day, error) { return nil, nil })
	if err := env.Holidays.Refresh(t.Context()); err != nil {
		t.Fatalf("empty Refresh err = %v", err)
	}
	got, err := env.Holidays.Query(t.Context(), jan01.Format(holiday.DateLayout))
	if err != nil || got.Name != "元旦" {
		t.Fatalf("after empty refresh Query = (%+v, %v), want 元旦", got, err)
	}

	// 2. 数据源拉取失败时报错且不动库
	env.Source.SetFetch(func(_ context.Context, y int) ([]holiday.Day, error) {
		if y == year {
			return nil, &holiday.SourceError{Year: y, Kind: holiday.SourceErrorFetch, Err: errors.New("HTTP 502")}
		}
		return nil, nil
	})
	if err := env.Holidays.Refresh(t.Context()); err == nil || !strings.Contains(err.Error(), "拉取") {
		t.Fatalf("failed Refresh err = %v, want fetch error", err)
	}
	got, err = env.Holidays.Query(t.Context(), jan01.Format(holiday.DateLayout))
	if err != nil || got.Name != "元旦" {
		t.Fatalf("after failed refresh Query = (%+v, %v), want 元旦", got, err)
	}

	// 3. 整年原子替换：新数据里没有的调休周日会被删掉，回到按周末判断
	env.Source.SetFetch(func(_ context.Context, y int) ([]holiday.Day, error) {
		if y != year {
			return nil, nil
		}
		return []holiday.Day{{Date: jan02, IsOffDay: true, Name: "元旦"}}, nil
	})
	if err := env.Holidays.Refresh(t.Context()); err != nil {
		t.Fatalf("replace Refresh err = %v", err)
	}

	gotJan02, err := env.Holidays.Query(t.Context(), jan02.Format(holiday.DateLayout))
	if err != nil {
		t.Fatalf("Query(jan02) err = %v", err)
	}
	wantJan02 := holidaysvc.Detail{Date: jan02.Format(holiday.DateLayout), IsOffDay: true, Name: "元旦"}
	if diff := cmp.Diff(wantJan02, gotJan02); diff != "" {
		t.Errorf("jan02 (-want +got):\n%s", diff)
	}

	gotSunday, err := env.Holidays.Query(t.Context(), firstSunday.Format(holiday.DateLayout))
	if err != nil {
		t.Fatalf("Query(firstSunday) err = %v", err)
	}
	wantSunday := holidaysvc.Detail{Date: firstSunday.Format(holiday.DateLayout), IsOffDay: true, Name: ""}
	if diff := cmp.Diff(wantSunday, gotSunday); diff != "" {
		t.Errorf("firstSunday (-want +got):\n%s", diff)
	}
}

func TestRefreshReturnsInProgressWhenLeaseHeld(t *testing.T) {
	t.Parallel()

	env := testenv.New(t)
	lease, ok, err := database.TryLease(t.Context(), env.Pool, slog.New(slog.DiscardHandler), locks.LeaseHolidayRefresh)
	if err != nil || !ok {
		t.Fatalf("TryLease = (%v, %v), want ok", ok, err)
	}
	defer lease.Release()

	if err := env.Holidays.Refresh(t.Context()); !errors.Is(err, holidaysvc.ErrRefreshInProgress) {
		t.Fatalf("Refresh with lease held = %v, want ErrRefreshInProgress", err)
	}
}

func TestRefreshOnStartup(t *testing.T) {
	t.Parallel()

	env := testenv.New(t)
	env.Source.SetFetch(func(_ context.Context, y int) ([]holiday.Day, error) {
		return nil, &holiday.SourceError{Year: y, Kind: holiday.SourceErrorFetch, Err: errors.New("network down")}
	})

	// 库里没有今年安排且数据源不可达：拒绝启动
	err := env.Holidays.RefreshOnStartup(t.Context())
	if err == nil || !strings.Contains(err.Error(), "库里没有今年的节假日安排") {
		t.Fatalf("RefreshOnStartup without data = %v, want startup refusal", err)
	}

	// 写入一条今年安排后，数据源不可达也照常启动（刷新放到后台，不阻塞启动）
	year := holiday.ChinaYear(time.Now())
	jan01 := time.Date(year, time.January, 1, 0, 0, 0, 0, time.UTC).Format(holiday.DateLayout)
	if _, err := env.Pool.Exec(t.Context(),
		`INSERT INTO holiday_days (date, is_off_day, name) VALUES ($1::date, true, '元旦')`,
		jan01,
	); err != nil {
		t.Fatalf("seed current year: %v", err)
	}

	if err := env.Holidays.RefreshOnStartup(t.Context()); err != nil {
		t.Fatalf("RefreshOnStartup with existing data = %v, want nil", err)
	}

	got, err := env.Holidays.Query(t.Context(), jan01)
	if err != nil || got.Name != "元旦" {
		t.Fatalf("Query(%s) = (%+v, %v), want 元旦", jan01, got, err)
	}
}

// TestDailyRefreshAndChinaTodayInSyncTest 在 testing/synctest 气泡里验证：
// 1. 省略日期时按北京时间（UTC+8）解析今天；
// 2. 每日定时任务在推进假时间至下一次北京时间 04:30 时自动触发刷新。
func TestDailyRefreshAndChinaTodayInSyncTest(t *testing.T) {
	t.Parallel()

	testenv.SyncTest(t, func(t *testing.T, pool *pgxpool.Pool) {
		// synctest 气泡的初始假时间为 2000-01-01 00:00:00 UTC（北京时间 2000-01-01 08:00:00）
		var calls atomic.Int32
		src := testenv.NewFakeSource(2000)
		src.SetFetch(func(_ context.Context, y int) ([]holiday.Day, error) {
			if y == 2000 {
				calls.Add(1)
				return []holiday.Day{
					{Date: time.Date(2000, time.January, 1, 0, 0, 0, 0, time.UTC), IsOffDay: true, Name: "元旦"},
				}, nil
			}
			return nil, nil
		})
		env := testenv.NewWithPool(t, pool, src)

		if err := env.Holidays.Start(); err != nil {
			t.Fatalf("Start() err = %v", err)
		}
		synctest.Wait()
		if calls.Load() != 0 {
			t.Fatalf("before 04:30 calls = %d, want 0", calls.Load())
		}

		// 推进 16.5 小时到达 UTC 16:30（北京时间次日 00:30），验证默认日期已按北京时间翻天到 2000-01-02
		time.Sleep(16*time.Hour + 30*time.Minute)
		gotToday, err := env.Holidays.Query(t.Context(), "")
		if err != nil {
			t.Fatalf("Query('') err = %v", err)
		}
		if gotToday.Date != "2000-01-02" {
			t.Errorf("Query('') date = %q, want 2000-01-02", gotToday.Date)
		}

		// 再推进 4 小时到达北京时间 04:30，定时任务自动触发刷新并写入数据库
		time.Sleep(4 * time.Hour)
		synctest.Wait()
		if calls.Load() != 1 {
			t.Fatalf("at 04:30 calls = %d, want 1", calls.Load())
		}
		got, err := env.Holidays.Query(t.Context(), "2000-01-01")
		if err != nil || got.Name != "元旦" {
			t.Fatalf("after daily refresh Query(2000-01-01) = (%+v, %v), want 元旦", got, err)
		}
	})
}
