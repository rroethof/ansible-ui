package api

import (
	"testing"
	"time"
)

func TestAmsterdamClockChanges(t *testing.T) {
	for _, tc := range []struct {
		now, first, second string
		index              int
	}{
		{"2026-03-27T23:00:00Z", "2026-03-28T02:30:00+01:00", "2026-03-30T02:30:00+02:00", 1},
		{"2026-10-24T22:00:00Z", "2026-10-25T02:30:00+02:00", "2026-10-25T02:30:00+01:00", 1},
	} {
		now, _ := time.Parse(time.RFC3339, tc.now)
		got, err := nextOccurrences("30 2 * * *", "Europe/Amsterdam", now)
		if err != nil || len(got) != 5 || got[0].At != tc.first || got[1].At != tc.second || got[tc.index].Transition == "" {
			t.Fatalf("%v %v", got, err)
		}
	}
	for _, args := range [][2]string{{"TZ=bad", ""}, {"* * * * *", "Mars/Crater"}, {"0 0 31 2 *", "UTC"}, {"TZ=UTC * * * * *", "Europe/Amsterdam"}} {
		if _, err := nextOccurrences(args[0], args[1], time.Now()); err == nil {
			t.Error(args)
		}
	}
}
