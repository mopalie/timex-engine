package schedule

import (
	"fmt"
	"strconv"
	"strings"
)

const minutesPerDay = 24 * 60

// unboundedWindowMinutes ranks tasks with no deadline last (sort only, not a physiological threshold).
const unboundedWindowMinutes = minutesPerDay * 7

// ParseClock converts "HH:MM" (24h, zero-padded) to minutes from 00:00.
func ParseClock(s string) (int, error) {
	if len(s) != 5 || s[2] != ':' {
		return 0, fmt.Errorf("invalid clock %q", s)
	}
	h, err := strconv.Atoi(s[:2])
	if err != nil {
		return 0, fmt.Errorf("invalid clock %q", s)
	}
	m, err := strconv.Atoi(s[3:])
	if err != nil {
		return 0, fmt.Errorf("invalid clock %q", s)
	}
	if h < 0 || h > 23 || m < 0 || m > 59 {
		return 0, fmt.Errorf("invalid clock %q", s)
	}
	if _, err := strconv.Atoi(strings.ReplaceAll(s, ":", "")); err != nil {
		return 0, fmt.Errorf("invalid clock %q", s)
	}
	return h*60 + m, nil
}

// FormatClock renders minutes-from-midnight as "HH:MM".
func FormatClock(min int) string {
	if min < 0 {
		min = 0
	}
	h := min / 60
	m := min % 60
	return fmt.Sprintf("%02d:%02d", h, m)
}
