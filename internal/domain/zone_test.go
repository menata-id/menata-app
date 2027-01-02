package domain

import (
	"testing"
	"time"
)

func TestTimezoneIsHoursAheadOrBehindUTC(t *testing.T) {
	late := time.Date(2027, 1, 1, 23, 0, 0, 0, time.UTC)
	for _, c := range []struct{ in, want string }{
		{"+7", "2027-01-02 06:00 +07:00"},
		{"7", "2027-01-02 06:00 +07:00"},
		{"-3", "2027-01-01 20:00 -03:00"},
		{"+5:30", "2027-01-02 04:30 +05:30"},
		{"0", "2027-01-01 23:00 +00:00"},
	} {
		zone, ok := ParseTimezone(c.in)
		if !ok {
			t.Errorf("%q refused", c.in)
			continue
		}
		if got := LocalTime(late, zone).Format("2006-01-02 15:04 -07:00"); got != c.want {
			t.Errorf("%q: %s, want %s", c.in, got, c.want)
		}
	}
	for _, bad := range []string{"", "Asia/Jakarta", "+15", "-13", "+7:10", "7.5", "+07:00:00"} {
		if _, ok := ParseTimezone(bad); ok {
			t.Errorf("%q accepted", bad)
		}
	}
	if got := LocalTime(late, nil); !got.Equal(late) || got.Location() != time.UTC {
		t.Errorf("no timezone is UTC, got %v", got)
	}
}
