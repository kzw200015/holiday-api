package apitest

import (
	"net/http"
	"testing"

	"github.com/kzw200015/gokit/httpx/apierr"
	"github.com/kzw200015/gokit/testutil"

	"github.com/kzw200015/holiday-api/internal/app"
	holidayhandler "github.com/kzw200015/holiday-api/internal/holiday/handler"
	"github.com/kzw200015/holiday-api/internal/testenv"
)

func TestHolidayAPI(t *testing.T) {
	t.Parallel()

	env := testenv.New(t)
	if _, err := env.Pool.Exec(t.Context(),
		`INSERT INTO holiday_days (date, is_off_day, name) VALUES ('2026-01-01', true, '元旦'), ('2026-01-04', false, '元旦')`,
	); err != nil {
		t.Fatalf("seed holiday_days: %v", err)
	}

	srv := newServer(app.Handlers{
		Holidays: holidayhandler.NewHandler(env.Holidays),
	}, nil)

	// 1. is-holiday 在统一信封的 data 中返回布尔值
	for _, tt := range []struct {
		date string
		want string
	}{
		{"2026-01-01", "true"},
		{"2026-01-04", "false"},
		{"2026-01-10", "true"},
		{"2026-01-07", "false"},
	} {
		code, message, data := testutil.CallAPI(t, srv, http.MethodGet, "/api/holiday/is-holiday?date="+tt.date, "", http.StatusOK)
		if code != apierr.CodeOK || message != "ok" {
			t.Fatalf("is-holiday?date=%s envelope = (%d, %q), want (0, ok)", tt.date, code, message)
		}
		testutil.AssertJSON(t, data, tt.want)
	}

	// 2. detail 在统一信封的 data 中返回日期详情
	code, message, data := testutil.CallAPI(t, srv, http.MethodGet, "/api/holiday/detail?date=2026-01-01", "", http.StatusOK)
	if code != apierr.CodeOK || message != "ok" {
		t.Fatalf("detail 2026-01-01 envelope = (%d, %q), want (0, ok)", code, message)
	}
	testutil.AssertJSON(t, data, `{"date":"2026-01-01","isOffDay":true,"name":"元旦"}`)

	code, message, data = testutil.CallAPI(t, srv, http.MethodGet, "/api/holiday/detail?date=2026-01-10", "", http.StatusOK)
	if code != apierr.CodeOK || message != "ok" {
		t.Fatalf("detail 2026-01-10 envelope = (%d, %q), want (0, ok)", code, message)
	}
	testutil.AssertJSON(t, data, `{"date":"2026-01-10","isOffDay":true,"name":""}`)

	// 3. 省略 date 与空 date 均正常响应 200
	for _, target := range []string{"/api/holiday/detail", "/api/holiday/detail?date="} {
		code, message, _ := testutil.CallAPI(t, srv, http.MethodGet, target, "", http.StatusOK)
		if code != apierr.CodeOK || message != "ok" {
			t.Errorf("GET %s envelope = (%d, %q), want (0, ok)", target, code, message)
		}
	}

	// 4. 非法日期与不存在路径/方法返回统一错误响应
	testutil.AssertAPIErrors(t, srv, []testutil.APIErrorCase{
		{Method: http.MethodGet, Target: "/api/holiday/detail?date=2026-1-4", WantStatus: http.StatusBadRequest, WantMessage: "日期要写成 YYYY-MM-DD，且是真实存在的一天"},
		{Method: http.MethodGet, Target: "/api/holiday/is-holiday?date=2026-02-30", WantStatus: http.StatusBadRequest, WantMessage: "日期要写成 YYYY-MM-DD，且是真实存在的一天"},
		{Method: http.MethodGet, Target: "/api/unknown", WantStatus: http.StatusNotFound, WantMessage: "资源不存在"},
		{Method: http.MethodPost, Target: "/api/holiday/detail", WantStatus: http.StatusMethodNotAllowed, WantMessage: "请求方法不支持"},
	})
}
