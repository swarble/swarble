package models

import (
	"testing"
	"time"
)

func TestNextRun(t *testing.T) {
	istanbul, _ := time.LoadLocation("Europe/Istanbul")
	// A Friday, 10:30 in Istanbul.
	after := time.Date(2026, 12, 18, 10, 30, 0, 0, istanbul)
	for _, tc := range []struct{ cron, tz, want string }{
		{"*/15 * * * *", "Europe/Istanbul", "2026-12-18 10:45"},
		{"0 9 * * *", "Europe/Istanbul", "2026-12-19 09:00"},
		{"0 9 * * 1-5", "Europe/Istanbul", "2026-12-21 09:00"}, // the Monday after
		{"30 8 * * 1", "Europe/Istanbul", "2026-12-21 08:30"},
		{"0 9 1 * *", "Europe/Istanbul", "2027-01-01 09:00"},
		{"@every 2h", "Europe/Istanbul", "2026-12-18 12:30"},
		{"0 9 * * *", "UTC", "2026-12-18 12:00"}, // 09:00 UTC is 12:00 in Istanbul, later today
	} {
		next, err := NextRun(tc.cron, tc.tz, after)
		if err != nil {
			t.Errorf("%s in %s: %v", tc.cron, tc.tz, err)
			continue
		}
		if got := next.In(istanbul).Format("2006-01-02 15:04"); got != tc.want {
			t.Errorf("%s in %s: next %s, want %s", tc.cron, tc.tz, got, tc.want)
		}
	}
	for _, tc := range []struct{ cron, tz string }{
		{"", "UTC"},
		{"every day", "UTC"},
		{"0 9 * *", "UTC"},
		{"@every 30s", "UTC"},
		{"0 9 * * *", "Mars/Olympus"},
		{"0 0 30 2 *", "UTC"}, // the 30th of February
	} {
		if _, err := NextRun(tc.cron, tc.tz, after); err == nil {
			t.Errorf("%q in %s: no error", tc.cron, tc.tz)
		}
	}
}
