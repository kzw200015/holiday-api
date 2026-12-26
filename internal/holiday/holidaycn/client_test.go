package holidaycn

import (
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/kzw200015/gokit/testutil"

	"github.com/kzw200015/holiday-api/internal/holiday"
)

func TestFetchYear(t *testing.T) {
	t.Parallel()

	t.Run("正常解析 text/plain 的 JSON 并附带 User-Agent", func(t *testing.T) {
		t.Parallel()
		tr := testutil.NewFakeTransport(t, map[string][]testutil.FakeResponse{
			"/holiday-cn/2026.json": {{
				Status:      http.StatusOK,
				ContentType: "text/plain; charset=utf-8",
				Body:        testutil.LoadFixture(t, "2026.json"),
			}},
		})
		client := New(Options{
			BaseURL:   "https://example.test/holiday-cn",
			UserAgent: "test-agent/1.0",
			Timeout:   5 * time.Second,
			Transport: tr,
		})

		got, err := client.FetchYear(t.Context(), 2026)
		if err != nil {
			t.Fatalf("FetchYear(2026) err = %v", err)
		}
		want := []holiday.Day{
			{Date: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), IsOffDay: true, Name: "元旦"},
			{Date: time.Date(2026, 1, 4, 0, 0, 0, 0, time.UTC), IsOffDay: false, Name: "元旦"},
		}
		if diff := cmp.Diff(want, got); diff != "" {
			t.Errorf("days (-want +got):\n%s", diff)
		}
		if ua := tr.LastRequest().Header.Get("User-Agent"); ua != "test-agent/1.0" {
			t.Errorf("User-Agent = %q, want test-agent/1.0", ua)
		}
	})

	t.Run("404 视为尚未发布返回空切片", func(t *testing.T) {
		t.Parallel()
		tr := testutil.NewFakeTransport(t, map[string][]testutil.FakeResponse{
			"/holiday-cn/2027.json": {{Status: http.StatusNotFound, Body: []byte("404: Not Found")}},
		})
		client := New(Options{BaseURL: "https://example.test/holiday-cn", Timeout: 5 * time.Second, Transport: tr})

		got, err := client.FetchYear(t.Context(), 2027)
		if err != nil || len(got) != 0 {
			t.Fatalf("FetchYear(2027) = (%v, %v), want empty nil", got, err)
		}
	})

	t.Run("异常状态码与重定向按拉取失败返回且不跟随重定向", func(t *testing.T) {
		t.Parallel()
		for _, status := range []int{http.StatusBadGateway, http.StatusFound} {
			tr := testutil.NewFakeTransport(t, map[string][]testutil.FakeResponse{
				"/holiday-cn/2026.json": {{Status: status}},
			})
			client := New(Options{BaseURL: "https://example.test/holiday-cn", Timeout: 5 * time.Second, Transport: tr})

			_, err := client.FetchYear(t.Context(), 2026)
			srcErr, ok := errors.AsType[*holiday.SourceError](err)
			if !ok || srcErr.Kind != holiday.SourceErrorFetch {
				t.Errorf("status=%d err = %v, want SourceErrorFetch", status, err)
			}
			if tr.TotalCalls() != 1 {
				t.Errorf("status=%d total calls = %d, want 1", status, tr.TotalCalls())
			}
		}
	})

	t.Run("非法日期按格式错误返回", func(t *testing.T) {
		t.Parallel()
		tr := testutil.NewFakeTransport(t, map[string][]testutil.FakeResponse{
			"/holiday-cn/2026.json": {testutil.JSONResponse([]byte(`{"days":[{"name":"元旦","date":"2026-1-2","isOffDay":true}]}`))},
		})
		client := New(Options{BaseURL: "https://example.test/holiday-cn", Timeout: 5 * time.Second, Transport: tr})

		_, err := client.FetchYear(t.Context(), 2026)
		srcErr, ok := errors.AsType[*holiday.SourceError](err)
		if !ok || srcErr.Kind != holiday.SourceErrorInvalidPayload {
			t.Fatalf("err = %v, want SourceErrorInvalidPayload", err)
		}
	})
}
