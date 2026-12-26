// Package testenv 测试用的应用环境：在 dbtest 的独立库上按 app.New 的依赖关系组装各领域的 service；
// 与业务无关的断言与并发辅助在 gokit/testutil，数据库测试套件实例由本包共享 testpg.Config 构造。
package testenv

import (
	"context"
	"log/slog"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/kzw200015/gokit/background"
	"github.com/kzw200015/gokit/database/dbtest"

	"github.com/kzw200015/holiday-api/internal/holiday"
	holidaysvc "github.com/kzw200015/holiday-api/internal/holiday/service"
	"github.com/kzw200015/holiday-api/internal/testpg"
)

var dbSuite = dbtest.New(testpg.Config)

// Main 在 TestMain 中调用：运行测试并在结束时清理懒启动的容器与连接池。
func Main(m *testing.M) { dbSuite.Main(m) }

// Pool 从模板库复制出独立测试库并返回连接池（-short 时跳过）。
func Pool(t testing.TB) *pgxpool.Pool {
	t.Helper()
	return dbSuite.Pool(t)
}

// Config 从模板库复制出独立测试库并返回连接配置（-short 时跳过）。
func Config(t testing.TB) *pgxpool.Config {
	t.Helper()
	return dbSuite.Config(t)
}

// FakeSource 内存中的可切换节假日数据源测试桩。
type FakeSource struct {
	mu    sync.RWMutex
	fetch func(ctx context.Context, year int) ([]holiday.Day, error)
}

var _ holiday.Source = (*FakeSource)(nil)

// NewFakeSource 构造默认回放当前年份节假日样本（1月1日放假、1月4日调休上班）的数据源桩。
func NewFakeSource(year int) *FakeSource {
	return &FakeSource{
		fetch: func(_ context.Context, y int) ([]holiday.Day, error) {
			if y != year {
				return nil, nil
			}
			return []holiday.Day{
				{Date: time.Date(year, time.January, 1, 0, 0, 0, 0, time.UTC), IsOffDay: true, Name: "元旦"},
				{Date: time.Date(year, time.January, 4, 0, 0, 0, 0, time.UTC), IsOffDay: false, Name: "元旦"},
			}, nil
		},
	}
}

// SetFetch 替换拉取实现，便于在单个测试中切换成功、空数据与异常响应。
func (f *FakeSource) SetFetch(fn func(ctx context.Context, year int) ([]holiday.Day, error)) {
	f.mu.Lock()
	f.fetch = fn
	f.mu.Unlock()
}

func (f *FakeSource) FetchYear(ctx context.Context, year int) ([]holiday.Day, error) {
	f.mu.RLock()
	fn := f.fetch
	f.mu.RUnlock()
	return fn(ctx, year)
}

// Env 组装好的领域 service 与可控数据源。常驻后台任务默认未注册，需要时调用 Start 或在 synctest 气泡里启动；
// 测试结束时自动 Shutdown Background。
type Env struct {
	Pool       *pgxpool.Pool
	Background *background.Manager
	Source     *FakeSource
	Holidays   *holidaysvc.Service
}

// New 在独立的库上组装。-short 时跳过当前测试。
func New(t testing.TB) *Env {
	t.Helper()
	return NewWithPool(t, Pool(t), nil)
}

// NewWithPool 用给定的连接池与可选数据源组装，例如在 testing/synctest 气泡里新建的连接池。
func NewWithPool(t testing.TB, pool *pgxpool.Pool, source *FakeSource) *Env {
	t.Helper()
	if source == nil {
		source = NewFakeSource(holiday.ChinaYear(time.Now()))
	}
	bg := background.NewManager()
	t.Cleanup(bg.Shutdown) // 在关闭连接池之前停掉在途后台任务
	log := slog.New(slog.DiscardHandler)
	return &Env{
		Pool:       pool,
		Background: bg,
		Source:     source,
		Holidays:   holidaysvc.NewService(pool, source, bg, log),
	}
}

// SyncTest 在 synctest 气泡里运行 f，f 拿到一个新库的连接池。
// 连接池在气泡里创建、在气泡里关闭：pgx 连接内部的 channel 不能跨气泡使用。
func SyncTest(t *testing.T, f func(t *testing.T, pool *pgxpool.Pool)) {
	t.Helper()
	cfg := Config(t)
	synctest.Test(t, func(t *testing.T) {
		pool := dbtest.Open(t, cfg)
		f(t, pool)
	})
}
