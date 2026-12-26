package holiday

import (
	"testing"
	"time"
)

func TestParseDate(t *testing.T) {
	t.Parallel()

	got, ok := ParseDate("2026-01-04")
	if !ok || got.Format(DateLayout) != "2026-01-04" {
		t.Fatalf("ParseDate(2026-01-04) = (%v, %v), want 2026-01-04 true", got, ok)
	}

	for _, invalid := range []string{"", "2026-1-4", "2026-02-30", "2026/01/04", "2026-01-04 "} {
		if _, ok := ParseDate(invalid); ok {
			t.Errorf("ParseDate(%q) = ok, want false", invalid)
		}
	}
}

func TestChinaToday(t *testing.T) {
	t.Parallel()

	// UTC 2026-01-03 16:30 在北京时间已是 2026-01-04 00:30
	utc := time.Date(2026, 1, 3, 16, 30, 0, 0, time.UTC)
	if got := ChinaToday(utc).Format(DateLayout); got != "2026-01-04" {
		t.Errorf("ChinaToday(%v) = %q, want 2026-01-04", utc, got)
	}
}

func TestDurationUntilNextDailyRefresh(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		now  time.Time
		want time.Duration
	}{
		{
			name: "当天 04:30 之前等待到当天 04:30",
			now:  time.Date(2026, 1, 3, 20, 0, 0, 0, time.UTC), // 北京 04:00
			want: 30 * time.Minute,
		},
		{
			name: "恰好 04:30 排到次日 04:30",
			now:  time.Date(2026, 1, 3, 20, 30, 0, 0, time.UTC), // 北京 04:30
			want: 24 * time.Hour,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := DurationUntilNextDailyRefresh(tt.now); got != tt.want {
				t.Errorf("DurationUntilNextDailyRefresh() = %v, want %v", got, tt.want)
			}
		})
	}
}
