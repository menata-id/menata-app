package domain

import (
	"fmt"
	"regexp"
	"strconv"
	"time"
)

// A timezone is declared as hours from UTC (`timezone: "+7"`, `-3`, `+5:30`), on a Workspace or on an Application, which
// wins. It decides which date "today" is and how a clock time reads; what is stored stays in UTC. A fixed offset does not
// follow daylight saving.

var timezonePattern = regexp.MustCompile(`^([+-])?(\d{1,2})(?::(00|30|45))?$`)

// ParseTimezone reads a declared timezone. The range is the one real zones use, -12 to +14.
func ParseTimezone(s string) (*time.Location, bool) {
	m := timezonePattern.FindStringSubmatch(s)
	if m == nil {
		return nil, false
	}
	hours, _ := strconv.Atoi(m[2])
	minutes, _ := strconv.Atoi(m[3])
	offset, sign := hours*60+minutes, "+"
	if m[1] == "-" {
		offset, sign = -offset, "-"
	}
	if offset < -12*60 || offset > 14*60 {
		return nil, false
	}
	return time.FixedZone(fmt.Sprintf("%s%02d:%02d", sign, hours, minutes), offset*60), true
}

// LocalTime is t as a clock in zone reads it; no zone is UTC.
func LocalTime(t time.Time, zone *time.Location) time.Time {
	if zone == nil {
		return t.UTC()
	}
	return t.In(zone)
}

// LocalTime is t as this Machine's records are dated: in the timezone of the Application that claims it, or the
// Workspace's.
func (m *Machine) LocalTime(t time.Time) time.Time { return LocalTime(t, m.Zone) }

// TimezoneChoices are the offsets a settings screen offers, in order: every whole hour in range and the half and quarter
// hours places actually use. A file may declare any offset ParseTimezone reads.
var TimezoneChoices = []string{
	"-12", "-11", "-10", "-9:30", "-9", "-8", "-7", "-6", "-5", "-4", "-3:30", "-3", "-2", "-1",
	"+0", "+1", "+2", "+3", "+3:30", "+4", "+4:30", "+5", "+5:30", "+5:45", "+6", "+6:30", "+7", "+8", "+8:45",
	"+9", "+9:30", "+10", "+10:30", "+11", "+12", "+12:45", "+13", "+14",
}
