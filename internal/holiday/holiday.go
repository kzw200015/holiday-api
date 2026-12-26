// Package holiday 定义节假日领域的共享值类型、日期/时区纯计算规则与外部数据源接口。
// 本包不访问数据库，也不依赖 HTTP 层与 apierr；具体外部数据源适配器位于子包 holidaycn。
package holiday

import (
	"context"
	"fmt"
	"time"
)

const (
	// DateLayout 节假日日期的唯一合法格式（YYYY-MM-DD）。
	DateLayout = "2006-01-02"

	chinaOffsetSeconds = 8 * 3600
	dailyRefreshHour   = 4
	dailyRefreshMinute = 30
)

// ChinaLocation 北京时间固定时区（UTC+8，中国无夏令时，不依赖容器 tzdata）。
var ChinaLocation = time.FixedZone("Asia/Shanghai", chinaOffsetSeconds)

// Day 节假日数据源返回的一条日期安排。
type Day struct {
	Date     time.Time
	IsOffDay bool
	Name     string
}

// Source 节假日外部数据源接口：按公历年份拉取该年全部节假日与调休安排。
// 该年尚未发布时返回空切片与 nil 错误。
type Source interface {
	FetchYear(ctx context.Context, year int) ([]Day, error)
}

// SourceErrorKind 区分外部数据源拉取错误与响应内容格式错误。
type SourceErrorKind uint8

const (
	// SourceErrorFetch 网络异常、非 2xx/404 响应（含重定向）或读取响应体失败。
	SourceErrorFetch SourceErrorKind = iota + 1
	// SourceErrorInvalidPayload 响应 JSON 结构或日期格式不合法。
	SourceErrorInvalidPayload
)

// SourceError 外部数据源返回的领域错误，供 service 按场景包装或记录日志。
type SourceError struct {
	Year int
	Kind SourceErrorKind
	Err  error
}

func (e *SourceError) Error() string {
	switch e.Kind {
	case SourceErrorInvalidPayload:
		return fmt.Sprintf("%d 年节假日数据格式不对: %v", e.Year, e.Err)
	default:
		return fmt.Sprintf("拉取 %d 年节假日数据失败: %v", e.Year, e.Err)
	}
}

func (e *SourceError) Unwrap() error { return e.Err }

// ParseDate 严格按 YYYY-MM-DD 解析真实公历日期，拒绝 2026-1-4、2026-02-30 等非法输入。
// 返回 UTC 零点对齐的 time.Time，便于直接与 PostgreSQL DATE 列和格式化交互。
func ParseDate(raw string) (time.Time, bool) {
	if len(raw) != len(DateLayout) || raw[4] != '-' || raw[7] != '-' {
		return time.Time{}, false
	}
	for i := range len(raw) {
		if i == 4 || i == 7 {
			continue
		}
		if raw[i] < '0' || raw[i] > '9' {
			return time.Time{}, false
		}
	}
	d, err := time.ParseInLocation(DateLayout, raw, time.UTC)
	if err != nil {
		return time.Time{}, false
	}
	return d, true
}

// ChinaToday 返回 now 在北京时间下的当天日期（UTC 零点对齐的纯日期）。
func ChinaToday(now time.Time) time.Time {
	y, m, d := now.In(ChinaLocation).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// ChinaYear 返回 now 在北京时间下的公历年份。
func ChinaYear(now time.Time) int {
	return now.In(ChinaLocation).Year()
}

// YearRange 返回指定公历年份的左闭右开日期区间 [year-01-01, (year+1)-01-01)。
func YearRange(year int) (start, end time.Time) {
	start = time.Date(year, time.January, 1, 0, 0, 0, 0, time.UTC)
	end = time.Date(year+1, time.January, 1, 0, 0, 0, 0, time.UTC)
	return start, end
}

// DurationUntilNextDailyRefresh 计算距离下一次北京时间 04:30 的等待时长。
func DurationUntilNextDailyRefresh(now time.Time) time.Duration {
	chinaNow := now.In(ChinaLocation)
	y, m, d := chinaNow.Date()
	target := time.Date(y, m, d, dailyRefreshHour, dailyRefreshMinute, 0, 0, ChinaLocation)
	if !chinaNow.Before(target) {
		target = target.AddDate(0, 0, 1)
	}
	return target.Sub(chinaNow)
}
