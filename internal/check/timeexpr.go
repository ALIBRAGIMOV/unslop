package check

import (
	"fmt"
	"regexp"
	"slices"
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
	weekday = regexp.MustCompile(`\b(Monday|Tuesday|Wednesday|Thursday|Friday|Saturday|Sunday)s?\b`)
	// eraIdiom is "in today's fast-paced world": an era, not a day.
	eraIdiom = regexp.MustCompile(`(?i)\bin\s+today['’]s\s+(?:[\w-]+\s+){0,3}` +
		`(?:world|landscape|age|era|market|economy|climate|environment|society|workplace)\b`)
	// genericDay is "on a Tuesday afternoon": any such day, not a date.
	genericDay = regexp.MustCompile(`(?i)\b(?:a|any)\s+(?:monday|tuesday|wednesday|thursday|friday|saturday|sunday)\b`)
	monthAlone = regexp.MustCompile(`\b(?:in|by|since|until|before|after|during|early|late|mid|end of)\s+` +
		`(January|February|March|April|May|June|July|August|September|October|November|December)\b(?:\s+(\d{4})\b)?`)
)

// findTimes returns the time expressions in s, earliest pattern first, never
// overlapping. Each pattern runs on text with earlier matches blanked, so
// the optional year of "January 6th, 2027-01-06" cannot borrow the ISO
// date's year. Phrases that only sound like a time are blanked first.
func findTimes(s string) []timeExpr {
	// Both phrases hold "day", so most texts skip the two searches.
	if strings.Contains(s, "day") || strings.Contains(s, "DAY") {
		for _, re := range []*regexp.Regexp{eraIdiom, genericDay} {
			for _, m := range re.FindAllStringIndex(s, -1) {
				s = s[:m[0]] + strings.Repeat(" ", m[1]-m[0]) + s[m[1]:]
			}
		}
	}
	var out []timeExpr
	masked := s
	add := func(re *regexp.Regexp, group int, norm func([]string) string) {
		found := len(out)
		for _, m := range re.FindAllStringSubmatchIndex(masked, -1) {
			sp := text.Span{Start: m[2*group], End: m[1]}
			if overlapsTime(out, sp) {
				continue
			}
			if n := norm(submatches(masked, m)); n != "" {
				out = append(out, timeExpr{span: sp, norm: n})
			}
		}
		if len(out) > found {
			masked = maskTimes(s, out)
		}
	}
	// Most texts lack a month, a colon or a weekday, and need not be searched
	// for a pattern that holds one.
	digit, month := strings.ContainsAny(s, "0123456789"), hasMonth(s)
	if digit {
		add(isoDate, 0, func(g []string) string { return date(g[1], g[2], g[3]) })
	}
	if digit && month {
		add(dayMonth, 0, func(g []string) string { return date(g[3], monthNumber(g[2]), g[1]) })
		add(monthDay, 0, func(g []string) string { return date(g[3], monthNumber(g[1]), g[2]) })
	}
	if digit && strings.Contains(s, ":") {
		add(clock, 0, func(g []string) string { return clockTime(g[1], g[2], g[3]) })
	}
	if digit {
		add(clockHour, 0, func(g []string) string { return clockTime(g[1], "00", g[2]) })
	}
	add(dayWord, 0, func(g []string) string { return relative(g[1]) })
	if strings.Contains(s, "day") {
		add(weekday, 0, func(g []string) string { return "weekday:" + strings.ToLower(g[1]) })
	}
	if month {
		add(monthAlone, 1, func(g []string) string { return "month:" + strings.TrimSuffix(monthNumber(g[1])+"-"+g[2], "-") })
	}
	return out
}

// hasMonth reports the first three letters of a month's name anywhere in s.
func hasMonth(s string) bool {
	for i := 0; i+3 <= len(s); i++ {
		if s[i] < 'A' || s[i] > 'S' {
			continue
		}
		if inSet(" Jan Feb Mar Apr May Jun Jul Aug Sep Oct Nov Dec ", s[i:i+3]) {
			return true
		}
	}
	return false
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
	if len(ts) == 0 {
		return s
	}
	b := []byte(s)
	for _, t := range ts {
		end := t.span.End
		for _, own := range []string{"'s", "’s"} { // or "one Sunday's" would leave "one s"
			if strings.HasPrefix(s[end:], own) {
				end += len(own)
			}
		}
		for i := t.span.Start; i < end; i++ {
			b[i] = ' '
		}
	}
	return string(b)
}

// spans returns the lengths in seconds between neighbouring clock times, both
// ways around midnight, so "42 minutes" follows from "23:10 to 23:52".
func spans(ts []timeExpr) []int64 {
	const day = 24 * 60
	var clocks []timeExpr
	for _, t := range ts {
		if strings.HasPrefix(t.norm, "clock") {
			clocks = append(clocks, t)
		}
	}
	slices.SortFunc(clocks, func(a, b timeExpr) int { return a.span.Start - b.span.Start })
	var out []int64
	for i := 1; i < len(clocks); i++ {
		d := (minuteOf(clocks[i].norm) - minuteOf(clocks[i-1].norm) + day) % day
		out = append(out, d*60, (day-d)*60)
	}
	return out
}

// minuteOf reads the minute of the day from a normalised clock time.
func minuteOf(norm string) int64 {
	_, rest, _ := strings.Cut(norm, ":")
	hour, minute, _ := strings.Cut(rest, ":")
	h, errH := strconv.ParseInt(hour, 10, 64)
	m, errM := strconv.ParseInt(minute, 10, 64)
	if errH != nil || errM != nil {
		return 0
	}
	return h*60 + m
}
