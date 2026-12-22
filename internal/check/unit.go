package check

import (
	"math/big"
	"strconv"
	"strings"

	"github.com/ALIBRAGIMOV/unslop/internal/text"
)

// unitOf returns the dimension of a unit and its size in the base unit:
// seconds for time, bits for data. Case matters: MB is megabytes and Mb is
// megabits. The ambiguous "m" (minutes or metres) is not a unit here.
func unitOf(u string) (string, *big.Rat, bool) {
	if ns := timeUnit(u); ns > 0 {
		return "time", big.NewRat(ns, 1e9), true
	}
	if base, exp, bits := dataUnit(u); bits > 0 {
		size := new(big.Int).Exp(big.NewInt(base), big.NewInt(exp), nil)
		return "data", new(big.Rat).SetInt(size.Mul(size, big.NewInt(bits))), true
	}
	switch u {
	case "%", "percent", "pct":
		return "percent", big.NewRat(1, 1), true
	case "USD", "EUR", "GBP":
		return "currency:" + u, big.NewRat(1, 1), true
	case "dollar", "dollars", "$":
		return "currency:USD", big.NewRat(1, 1), true
	case "euro", "euros", "€":
		return "currency:EUR", big.NewRat(1, 1), true
	case "pound", "pounds", "£":
		return "currency:GBP", big.NewRat(1, 1), true
	case "yen", "¥":
		return "currency:JPY", big.NewRat(1, 1), true
	case "x", "X", "×", "times":
		return "times", big.NewRat(1, 1), true // "3x faster" is "3 times faster"
	}
	return "", nil, false
}

// isUnit reports whether unitOf knows u, without building its size.
func isUnit(u string) bool {
	if timeUnit(u) > 0 {
		return true
	}
	if _, _, bits := dataUnit(u); bits > 0 {
		return true
	}
	return inSet(" % percent pct USD EUR GBP dollar dollars $ euro euros € pound pounds £ yen ¥ x X × times ", u)
}

// timeUnits gives each time unit's length in nanoseconds.
const timeUnits = " ns=1 nanosecond=1 nanoseconds=1 µs=1000 μs=1000 us=1000 microsecond=1000 microseconds=1000" +
	" ms=1000000 millisecond=1000000 milliseconds=1000000" +
	" s=1000000000 sec=1000000000 secs=1000000000 second=1000000000 seconds=1000000000" +
	" min=60000000000 mins=60000000000 minute=60000000000 minutes=60000000000" +
	" h=3600000000000 hr=3600000000000 hrs=3600000000000 hour=3600000000000 hours=3600000000000" +
	" day=86400000000000 days=86400000000000 week=604800000000000 weeks=604800000000000 "

// timeUnit returns a time unit's length in nanoseconds, or 0.
func timeUnit(u string) int64 {
	v, ok := lookup(timeUnits, u)
	if !ok {
		return 0
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil {
		return 0
	}
	return n
}

// dataUnit reads B, b, bit, and SI or binary prefixes: kB, MB, MiB, Gb, Mbit.
// The unit is base to the power exp, times bits, which is 0 for other words.
func dataUnit(u string) (base, exp, bits int64) {
	switch u {
	case "b", "bit", "bits":
		return 1, 1, 1
	case "B", "byte", "bytes":
		return 1, 1, 8
	}
	var prefix string
	switch {
	case strings.HasSuffix(u, "bit"):
		prefix, bits = strings.TrimSuffix(u, "bit"), 1
	case strings.HasSuffix(u, "B"):
		prefix, bits = strings.TrimSuffix(u, "B"), 8
	case strings.HasSuffix(u, "b"):
		prefix, bits = strings.TrimSuffix(u, "b"), 1
	default:
		return 0, 0, 0
	}
	base = 1000
	if p, ok := strings.CutSuffix(prefix, "i"); ok {
		if p == "k" {
			return 0, 0, 0 // IEC binary prefixes are Ki, Mi, Gi, Ti, Pi
		}
		prefix, base = p, 1024
	}
	if prefix == "K" {
		prefix = "k"
	}
	if len(prefix) != 1 || !strings.Contains("kMGTP", prefix) {
		return 0, 0, 0
	}
	return base, int64(strings.Index("kMGTP", prefix) + 1), bits
}

// currencySigns names the currency of each sign, so "€65" is "65 euros".
const currencySigns = " $=USD €=EUR £=GBP ¥=JPY "

// magnitude reads the word or letter that scales the number ending at j, as
// in "95k", "$40M" or "4.2 million", and returns the scale and where it ends.
// "B" is bytes unless money comes before it, and "m" could be minutes.
func magnitude(s string, sent text.Span, j int, money bool) (int64, int) {
	end := j
	for end < sent.End && (s[end] >= 'a' && s[end] <= 'z' || s[end] >= 'A' && s[end] <= 'Z') {
		end++
	}
	switch s[j:end] {
	case "k", "K":
		return 1e3, end
	case "M", "mn":
		return 1e6, end
	case "bn":
		return 1e9, end
	case "B":
		if money {
			return 1e9, end
		}
	case "":
		if j < sent.End && s[j] == ' ' {
			for _, w := range []struct {
				word  string
				scale int64
			}{{"thousand", 1e3}, {"million", 1e6}, {"billion", 1e9}} {
				k := j + 1 + len(w.word)
				if strings.HasPrefix(s[j+1:sent.End], w.word) && (k == sent.End || s[k] < 'a' || s[k] > 'z') {
					return w.scale, k
				}
			}
		}
	}
	return 1, j
}
