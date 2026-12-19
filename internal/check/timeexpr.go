package check

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/ALIBRAGIMOV/unslop/internal/text"
)

// timeExpr is a date, weekday, clock time or relative day, normalised so
// that "6 January" and "January 6th" compare equal.
type timeExpr struct {
	span text.Span
	norm string
}

const monthPattern = `(January|February|March|April|May|June|July|August|September|October|November|December|` +
	`Jan|Feb|Mar|Apr|Jun|Jul|Aug|Sep|Sept|Oct|Nov|Dec)`

var (
	isoDate   = regexp.MustCompile(`\b(\d{4})-(\d{2})-(\d{2})\b`)
	dayMonth  = regexp.MustCompile(`\b(\d{1,2})(?:st|nd|rd|th)?(?:\s+of)?\s+` + monthPattern + `\b\.?(?:,?\s+(\d{4})\b)?`)
	monthDay  = regexp.MustCompile(`\b` + monthPattern + `\.?\s+(\d{1,2})(?:st|nd|rd|th)?\b(?:,?\s+(\d{4})\b)?`)
	clock     = regexp.MustCompile(`(?i)\b(\d{1,2}):(\d{2})(?:\s*([ap])\.?m\b\.?)?`)
	clockHour = regexp.MustCompile(`(?i)\b(\d{1,2})\s*([ap])\.?m\b\.?`)
	dayWord   = regexp.MustCompile(`(?i)\b(noon|midnight|today|tomorrow|yesterday|tonight|eod|eow|` +
		`(?:this|next|last)\s+(?:morning|afternoon|evening|week|month|quarter|year|` +
		`monday|tuesday|wednesday|thursday|friday|saturday|sunday)|end\s+of\s+(?:the\s+)?(?:day|week|month))\b`)
	weekday    = regexp.MustCompile(`\b(Monday|Tuesday|Wednesday|Thursday|Friday|Saturday|Sunday)s?\b`)
	monthAlone = regexp.MustCompile(`\b(?:in|by|since|until|before|after|during|early|late|mid|end of)\s+` +
		`(January|February|March|April|May|June|July|August|September|October|November|December)\b(?:\s+(\d{4})\b)?`)
)

// findTimes returns the time expressions in s, earliest pattern first, never
// overlapping. Each pattern runs on text with earlier matches blanked, so
// the optional year of "January 6th, 2027-01-06" cannot borrow the ISO
// date's year.
func findTimes(s string) []timeExpr {
	var out []timeExpr
	add := func(re *regexp.Regexp, group int, norm func([]string) string) {
		masked := maskTimes(s, out)
		for _, m := range re.FindAllStringSubmatchIndex(masked, -1) {
			sp := text.Span{Start: m[2*group], End: m[1]}
			if overlapsTime(out, sp) {
				continue
			}
			if n := norm(submatches(masked, m)); n != "" {
				out = append(out, timeExpr{span: sp, norm: n})
			}
		}
	}
	add(isoDate, 0, func(g []string) string { return date(g[1], g[2], g[3]) })
	add(dayMonth, 0, func(g []string) string { return date(g[3], monthNumber(g[2]), g[1]) })
	add(monthDay, 0, func(g []string) string { return date(g[3], monthNumber(g[1]), g[2]) })
	add(clock, 0, func(g []string) string { return clockTime(g[1], g[2], g[3]) })
	add(clockHour, 0, func(g []string) string { return clockTime(g[1], "00", g[2]) })
	add(dayWord, 0, func(g []string) string { return relative(g[1]) })
	add(weekday, 0, func(g []string) string { return "weekday:" + strings.ToLower(g[1]) })
	add(monthAlone, 1, func(g []string) string { return "month:" + strings.TrimSuffix(monthNumber(g[1])+"-"+g[2], "-") })
	return out
}

func submatches(s string, m []int) []string {
	g := make([]string, len(m)/2)
	for i := range g {
		if m[2*i] >= 0 {
			g[i] = s[m[2*i]:m[2*i+1]]
		}
	}
	return g
}

func overlapsTime(ts []timeExpr, sp text.Span) bool {
	for _, t := range ts {
		if t.span.Overlaps(sp) {
			return true
		}
	}
	return false
}

func monthNumber(name string) string {
	const months = "janfebmaraprmayjunjulaugsepoctnovdec"
	i := strings.Index(months, strings.ToLower(name[:3]))
	return fmt.Sprintf("%02d", i/3+1)
}

// date normalises a calendar date, or returns "" for an impossible day.
func date(year, month, day string) string {
	d, err := strconv.Atoi(day)
	if err != nil || d < 1 || d > 31 {
		return ""
	}
	return fmt.Sprintf("date:%s-%s-%02d", year, month, d)
}

// clockTime normalises to 24-hour time. Without am or pm, an hour from 1 to
// 12 is ambiguous and only matches itself.
func clockTime(hour, minute, meridiem string) string {
	h, err := strconv.Atoi(hour)
	if err != nil || h > 24 {
		return ""
	}
	switch strings.ToLower(meridiem) {
	case "a":
		h %= 12
	case "p":
		h = h%12 + 12
	default:
		if h >= 1 && h <= 12 {
			return "clock12:" + strconv.Itoa(h) + ":" + minute
		}
	}
	return fmt.Sprintf("clock:%02d:%s", h, minute)
}

func relative(phrase string) string {
	p := strings.Join(strings.Fields(strings.ToLower(phrase)), " ")
	p = strings.Replace(p, "end of the ", "end of ", 1)
	switch p {
	case "noon":
		return "clock:12:00"
	case "midnight":
		return "clock:00:00"
	case "eod":
		p = "end of day"
	case "eow":
		p = "end of week"
	}
	return "day:" + p
}

// maskTimes blanks the bytes of each time expression so their digits are
// not read again as amounts.
func maskTimes(s string, ts []timeExpr) string {
	b := []byte(s)
	for _, t := range ts {
		for i := t.span.Start; i < t.span.End; i++ {
			b[i] = ' '
		}
	}
	return string(b)
}
