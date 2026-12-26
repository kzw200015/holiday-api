package apitest

import (
	"bytes"
	"net/http"
	"strings"
	"testing"

	"github.com/kzw200015/gokit/health"
	"github.com/kzw200015/gokit/testutil"

	"github.com/kzw200015/holiday-api/internal/app"
	"github.com/kzw200015/holiday-api/internal/testenv"
)

func TestHealthProbes(t *testing.T) {
	tests := []struct {
		name       string
		path       string
		dbDown     bool
		wantStatus int
		wantBody   string
		wantLogErr bool
	}{
		{"livez 不依赖数据库", "/api/livez", true, http.StatusOK, "ok", false},
		{"readyz 数据库正常", "/api/readyz", false, http.StatusOK, "ok", false},
		{"readyz 数据库不可用", "/api/readyz", true, http.StatusServiceUnavailable, "database unavailable", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			pool := testenv.Pool(t)
			if tt.dbDown {
				pool.Close()
			}
			var logs bytes.Buffer
			log := testutil.NewJSONLogger(&logs)
			srv := newServer(app.Handlers{
				Healths: health.NewHandler(pool, log),
			}, log)

			rec := testutil.Serve(t, srv, http.MethodGet, tt.path, "")
			if rec.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
			if got := strings.TrimSpace(rec.Body.String()); got != tt.wantBody {
				t.Errorf("body = %q, want %q", got, tt.wantBody)
			}
			if tt.wantLogErr {
				entry := testutil.DecodeErrorLogEntry(t, logs.String())
				if entry.Level != "ERROR" || entry.Msg != "request failed" || entry.Route != "/api/readyz" || entry.RequestID == "" {
					t.Errorf("error log = %+v, want ERROR /api/readyz with request_id", entry)
				}
			}
		})
	}
}
