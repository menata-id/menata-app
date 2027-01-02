package domain

import (
	"strconv"
	"strings"
	"time"
)

// A Field's `default:` may name a value that is only known when a record is made: the day, counted from today, on a date
// Field (`$today`, `$today+7`, `$today-1`), and whoever is signed in on a person Field (`$current_user`). It is a
// starting value, not a rule: a person may choose another. What the runtime alone writes is a `stamp:`.
const (
	DefaultDayToken         = "$today"
	DefaultCurrentUserToken = "$current_user"
)

// DayOffset reads `$today`, `$today+N` or `$today-N` as the number of days from today.
func DayOffset(s string) (int, bool) {
	rest, ok := strings.CutPrefix(s, DefaultDayToken)
	if !ok {
		return 0, false
	}
	if rest == "" {
		return 0, true
	}
	if rest[0] != '+' && rest[0] != '-' {
		return 0, false
	}
	days, err := strconv.Atoi(rest)
	return days, err == nil
}

// resolveDefault turns a token default of a Field of type t into its value for a record made at now by actorID. A default
// that is no token is itself; `$current_user` with nobody signed in has no value.
func (m *Machine) resolveDefault(t FieldType, def string, now time.Time, actorID string) (string, bool) {
	switch {
	case t == FieldTypeDate:
		if days, ok := DayOffset(def); ok {
			return m.LocalTime(now).AddDate(0, 0, days).Format("2006-01-02"), true
		}
	case t == FieldTypePerson && def == DefaultCurrentUserToken:
		return actorID, actorID != ""
	}
	return def, true
}

// DefaultValue is f's declared default as it applies to a record made at now by actorID; false when f has none, or has one
// that needs a person and there is none.
func (m *Machine) DefaultValue(f Field, now time.Time, actorID string) (any, bool) {
	s, isText := f.Default.(string)
	if !isText {
		return f.Default, f.Default != nil
	}
	v, ok := m.resolveDefault(f.Type, s, now, actorID)
	if !ok {
		return nil, false
	}
	return v, true
}

// ResolveInputDefaults replaces the token defaults of a form's controls (CreateFormInputs) with their values, so the form
// shows what would be saved.
func (m *Machine) ResolveInputDefaults(inputs []FormInput, now time.Time, actorID string) {
	for i, in := range inputs {
		f, ok := m.FieldByID(in.FieldID)
		if !ok || in.Default == "" {
			continue
		}
		if declared, isText := f.Default.(string); !isText || declared != in.Default {
			continue
		}
		inputs[i].Default, _ = m.resolveDefault(f.Type, in.Default, now, actorID)
		if f.Type == FieldTypePerson && inputs[i].Default == DefaultCurrentUserToken {
			inputs[i].Default = ""
		}
	}
}
