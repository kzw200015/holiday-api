package app

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/kzw200015/gokit/health"
	"github.com/kzw200015/gokit/server"

	holidayhandler "github.com/kzw200015/holiday-api/internal/holiday/handler"
)

type okPinger struct{}

func (okPinger) Ping(context.Context) error { return nil }

func TestRoutesRegistration(t *testing.T) {
	t.Parallel()

	discard := slog.New(slog.DiscardHandler)
	h := Handlers{
		Healths:  health.NewHandler(okPinger{}, discard),
		Holidays: holidayhandler.NewHandler(nil),
	}
	srv := server.New(server.Config{}, discard, h.Mounts(0), h.ServerOptions())

	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/livez", nil))
	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != "ok" {
		t.Fatalf("GET /api/livez = %d %q, want 200 ok", rec.Code, rec.Body.String())
	}

	for _, path := range []string{"/api/missing", "/api/holiday/unknown"} {
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil))
		if rec.Code != http.StatusNotFound {
			t.Errorf("GET %s status = %d, want 404", path, rec.Code)
		}
	}

	// 部分装配时未提供的 handler 对应路由跳过注册，返回 404
	partialHandlers := Handlers{
		Healths: health.NewHandler(okPinger{}, discard),
	}
	partial := server.New(server.Config{}, discard, partialHandlers.Mounts(0), partialHandlers.ServerOptions())
	rec = httptest.NewRecorder()
	partial.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/holiday/detail", nil))
	if rec.Code != http.StatusNotFound {
		t.Errorf("partial GET /api/holiday/detail status = %d, want 404", rec.Code)
	}
}
