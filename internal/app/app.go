// Package app 组装应用并运行。New 只构造对象，不做 IO：配置、日志、连接池与迁移由 main 准备好再传进来，
// 构造出的组件都不连外部系统；Run 先执行启动期节假日刷新，再运行 HTTP 服务与中心后台任务管理器。
package app

import (
	"context"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/kzw200015/gokit/background"
	"github.com/kzw200015/gokit/health"
	"github.com/kzw200015/gokit/server"

	"github.com/kzw200015/holiday-api/internal/config"
	holidayhandler "github.com/kzw200015/holiday-api/internal/holiday/handler"
	"github.com/kzw200015/holiday-api/internal/holiday/holidaycn"
	holidaysvc "github.com/kzw200015/holiday-api/internal/holiday/service"
)

// App 装配完成的应用：HTTP 服务、启动前的准备工作与中心后台任务管理器。
type App struct {
	server *server.Server
	bg     *background.Manager
	// startup 在 HTTP 服务和常驻定时任务启动之前依次执行（例如冷启动同步拉取今年节假日），任一出错时 Run 直接返回。
	startup []func(ctx context.Context) error
	// startTasks 应用启动时向 bg 注册常驻后台任务。
	// Run 在 HTTP 排空后再关闭 bg 并等全部后台任务收尾才返回。
	startTasks []func() error
	// runServer 为 nil 时调用 server.Start；测试可替换以在 synctest 中确定性验证关闭顺序。
	runServer func(context.Context) error
}

// New 组装各领域的 service 和 handler（纯内存构造，零 IO）。pool 已连通、已迁移，由调用方在 Run 返回后关闭。
func New(cfg *config.Config, logger *slog.Logger, pool *pgxpool.Pool) *App {
	bg := background.NewManager()
	source := holidaycn.New(holidaycn.Options{
		BaseURL:   cfg.Outbound.BaseURL,
		UserAgent: cfg.Outbound.UserAgent,
		Timeout:   cfg.Outbound.Timeout,
		Proxy:     cfg.Outbound.Proxy,
	})
	holidays := holidaysvc.NewService(pool, source, bg, logger)

	handlers := Handlers{
		Healths:  health.NewHandler(pool, logger),
		Holidays: holidayhandler.NewHandler(holidays),
	}
	return &App{
		server:     server.New(cfg.Server, logger, handlers.Mounts(cfg.Server.MaxBodyBytes), handlers.ServerOptions()),
		bg:         bg,
		startup:    []func(ctx context.Context) error{holidays.RefreshOnStartup},
		startTasks: []func() error{holidays.Start},
	}
}

// Run 先执行启动准备工作，再注册常驻后台任务、运行 HTTP 服务并阻塞。
// 关闭顺序：ctx 取消时先让 HTTP 服务优雅排空在途请求（期间后台管理器仍存活），
// HTTP 服务停止（或启动出错返回）后再关闭后台管理器并等全部任务收尾。
// Run 等后台管理器全部任务停下才返回，调用方之后才能关闭连接池。
func (a *App) Run(ctx context.Context) error {
	defer a.bg.Shutdown()

	for _, fn := range a.startup {
		if err := fn(ctx); err != nil {
			return err
		}
	}

	for _, start := range a.startTasks {
		if err := start(); err != nil {
			return err
		}
	}

	if a.runServer != nil {
		return a.runServer(ctx)
	}
	return a.server.Start(ctx)
}
