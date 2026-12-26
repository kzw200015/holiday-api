package app

import (
	"github.com/go-chi/chi/v5"
	"github.com/kzw200015/gokit/health"
	"github.com/kzw200015/gokit/server"

	holidayhandler "github.com/kzw200015/holiday-api/internal/holiday/handler"
)

// Handlers 汇集各业务领域的 HTTP handler；任一字段可为 nil（测试按需装配子集时跳过对应路由）。
type Handlers struct {
	Healths  *health.Handler
	Holidays *holidayhandler.Handler
}

// Mounts 返回按前缀挂载的后端路由组。
func (h Handlers) Mounts(maxBodyBytes int64) []server.Mount {
	return []server.Mount{
		{Prefix: "/api", Register: h.registerAPI(maxBodyBytes)},
	}
}

// ServerOptions 返回传给 server.New 的日志过滤选项（跳过健康探针的请求日志）。
func (h Handlers) ServerOptions() server.Options {
	return server.Options{
		SkipLogPaths: []string{"/api/livez", "/api/readyz"},
	}
}

// registerAPI 集中注册 /api 下的全部路由。
func (h Handlers) registerAPI(maxBodyBytes int64) server.RegisterFunc {
	return func(api chi.Router, s *server.Server) {
		api.Use(s.BodyLimit(maxBodyBytes))

		if h.Healths != nil {
			api.Get("/livez", s.Handle(h.Healths.Livez))
			api.Get("/readyz", s.Handle(h.Healths.Readyz))
		}

		if h.Holidays != nil {
			api.Route("/holiday", func(r chi.Router) {
				r.Get("/is-holiday", s.Handle(h.Holidays.IsHoliday))
				r.Get("/detail", s.Handle(h.Holidays.Detail))
			})
		}
	}
}
