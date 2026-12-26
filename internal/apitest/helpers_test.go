package apitest

import (
	"log/slog"
	"testing"

	"github.com/kzw200015/gokit/server"

	"github.com/kzw200015/holiday-api/internal/app"
	"github.com/kzw200015/holiday-api/internal/config"
	"github.com/kzw200015/holiday-api/internal/testenv"
)

func TestMain(m *testing.M) { testenv.Main(m) }

// newServer 按 app.Handlers 装配测试用的 HTTP 服务（跳过未提供的 handler）。
func newServer(h app.Handlers, log *slog.Logger) *server.Server {
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	cfg := config.Defaults().Server
	return server.New(cfg, log, h.Mounts(cfg.MaxBodyBytes), h.ServerOptions())
}
