package check

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/ALIBRAGIMOV/unslop/internal/protocol"
)

func request(mode protocol.Mode, src, cand string) protocol.Request {
	return protocol.Request{Mode: mode, Channel: protocol.ChannelMessage, Format: protocol.FormatPlain, Source: src, Candidate: cand}
}

// summary renders findings as code:side:text for readable comparisons.
func summary(r protocol.Request, fs []protocol.Finding) []string {
	var out []string
	for _, f := range fs {
		txt := r.Candidate
		if f.Side == protocol.SideSource {
			txt = r.Source
		}
		out = append(out, fmt.Sprintf("%s:%s:%s", f.Code, f.Side[:1], txt[f.Start:f.End]))
	}
	return out
}

func TestCheckCues(t *testing.T) {
	cases := []struct {
		name      string
		mode      protocol.Mode
		src, cand string
		want      []string
	}{
		// Controls: harmless rewrites stay quiet.
		{"identical", protocol.ModeEdit, "Could you review this by Friday?", "Could you review this by Friday?", nil},
		{"reorder", protocol.ModeEdit, "I helped with the rollout and wrote the rollback checks.", "I wrote the rollback checks and helped with the rollout.", nil},
		{"message", protocol.ModeDraft, "Can't make today's interview. Covering an incident. Ask for 6 January.", "I'm sorry, I can't make today's interview. I'm covering an incident at work. Could we move it to 6 January?", nil},
		{"conversion", protocol.ModeEdit, "Uploads are capped at 10 MB after 2 s.", "After 2000 ms, uploads are capped at 10,000 kB.", nil},
		{"dozen", protocol.ModeEdit, "It has 12 packages.", "It has a dozen packages.", nil},
		{"date forms", protocol.ModeEdit, "Due 2027-01-06 at 3pm.", "Due 6 January 2027 at 15:00.", nil},
		{"split sentence", protocol.ModeDraft, "Removing every mark broke 10 of 14 cases.", "I tried removing every mark. That broke 10 of 14 cases.", nil},
		{"team credit", protocol.ModeDraft, "I wrote tests for Go service. Team built it.", "The team built the service. I wrote the tests.", nil},
		{"summary omits", protocol.ModeSummary, "All 14 services moved on Monday. Latency is unchanged.", "All 14 services moved on Monday.", nil},
		// Each cue fires on its own change.
		{"time", protocol.ModeEdit, "Meet on Thursday.", "Meet on Friday.", []string{"time_missing:s:Thursday", "time_changed:c:Friday"}},
		{"time draft", protocol.ModeDraft, "Meet on Thursday.", "Meet soon.", nil},
		{"amount", protocol.ModeEdit, "The budget is $5,000.", "The budget is $50,000.", []string{"quantity_missing:s:$5,000", "quantity_changed:c:$50,000"}},
		{"invented", protocol.ModeDraft, "The cache helped.", "The cache cut latency by 40%.", []string{"quantity_changed:c:40%"}},
		{"unit case", protocol.ModeEdit, "Upload 5 MB.", "Upload 5 Mb.", []string{"unit_case:c:Mb"}},
		{"bound scope", protocol.ModeEdit, "Staging p95 is 180 ms.", "Production p95 is 180 ms.", []string{"scope_changed:c:180 ms"}},
		{"qualifier", protocol.ModeEdit, "It saves up to 3 hours.", "It saves 3 hours.", []string{"qualifier_changed:c:3 hours"}},
		{"locale", protocol.ModeEdit, "We processed 1.000 files.", "We processed 1,000 files.", []string{"quantity_missing:s:1.000", "quantity_changed:c:1,000"}},
		{"polarity", protocol.ModeEdit, "The fix isn't live yet.", "The fix is live.", []string{"polarity_changed:c:The fix is live."}},
		{"condition", protocol.ModeEdit, "Deploy on Monday if the tests pass.", "Deploy on Monday unless the tests pass.", []string{"condition_changed:c:Deploy on Monday unless the tests pass."}},
		{"condition dropped", protocol.ModeEdit, "If QA approves, deploy on Monday.", "Deploy on Monday.", []string{"condition_changed:c:Deploy on Monday."}},
		{"order rewrite", protocol.ModeEdit, "Download it, then run make.", "Run make after you download it.", nil},
		{"order swap", protocol.ModeEdit, "Deploy after QA approves.", "Deploy before QA approves.", []string{"condition_changed:c:Deploy before QA approves."}},
		{"merged sentences", protocol.ModeEdit, "Uploads are capped at 5 MB. Jobs time out after 2 s.", "Uploads are capped at 5 MB, and jobs time out after 2000 ms.", nil},
		{"for is not a recipient", protocol.ModeDraft, "See the guide for Mac.", "See the guide for Linux.", nil},
		{"only", protocol.ModeEdit, "The migration only affects new logins.", "The migration affects new logins.", []string{"qualifier_changed:c:The migration affects new logins."}},
		{"hedge", protocol.ModeEdit, "We expect to ship on Friday.", "We will ship on Friday.", []string{"qualifier_changed:c:We will ship on Friday."}},
		{"hedge added", protocol.ModeEdit, "We ship on Friday.", "We may ship on Friday.", nil},
		{"scope word", protocol.ModeEdit, "Some tests failed.", "All tests failed.", []string{"scope_changed:c:All tests failed."}},
		{"recipient", protocol.ModeEdit, "Send the parcel to Anna today.", "Send the parcel to Maria today.", []string{"recipient_changed:c:Maria"}},
		{"greeting", protocol.ModeEdit, "Hi Sam, it is ready.", "Hi Pat, it is ready.", []string{"recipient_changed:c:Pat"}},
		{"modifier not recipient", protocol.ModeDraft, "I wrote tests for Go service.", "I wrote the tests.", nil},
		{"new claim", protocol.ModeDraft, "I wrote the tests.", "I built the service.", []string{"actor_changed:c:built"}},
		{"team to me", protocol.ModeEdit, "We migrated billing.", "I migrated billing.", []string{"actor_changed:c:migrated"}},
		{"me to team", protocol.ModeEdit, "I built the service.", "The team built the service.", []string{"actor_changed:c:built"}},
		{"coordinated", protocol.ModeDraft, "I wrote tests.", "I wrote tests and deployed them.", []string{"actor_changed:c:deployed"}},
		{"and after subject", protocol.ModeEdit, "I helped with the rollout and wrote the rollback checks.", "I supported the rollout and built the rollback checks.", []string{"actor_changed:c:built"}},
		{"noun not claim", protocol.ModeDraft, "I deployed the change.", "I deployed the fix.", nil},
		{"hidden", protocol.ModeEdit, "See you tomorrow.", "See you tomorrow.\u202e", []string{"hidden_char:c:\u202e"}},
		{"emoji kept", protocol.ModeEdit, "Pairing today.", "Pairing today 👩\u200d💻.", nil},
		{"stock", protocol.ModeEdit, "I shipped a tool.", "I'm thrilled to announce that I shipped a tool.", []string{"stock_phrase:c:thrilled to announce"}},
		{"stock opening", protocol.ModeEdit, "Can we talk?", "Certainly! Can we talk?", []string{"stock_opening:c:Certainly!"}},
		{"stock kept", protocol.ModeEdit, "Great question, really.", "Great question, really.", nil},
		{"url", protocol.ModeEdit, "Slides: https://ex.org/deck.", "Slides: https://ex.org/deck2.", []string{"link_changed:s:https://ex.org/deck", "link_added:c:https://ex.org/deck2"}},
		{"placeholder", protocol.ModeDraft, "Ask Sam for 6 January.", "Hi [Name], could we meet on 6 January? Best, <your name>", []string{"placeholder:c:[Name]", "placeholder:c:<your name>"}},
		{"placeholder kept", protocol.ModeEdit, "Fill in [date] later.", "Fill in [date] later.", nil},
		{"range", protocol.ModeEdit, "Set it to 5 MB.", "Limit: 5 MB.", nil},
		{"repeat", protocol.ModeDraft, "Meet today at 3pm.", "Today: meet at 3pm. See you today.", nil},
		{"hyphen id", protocol.ModeDraft, "Logs are in the build folder.", "Logs are in build-752039059 and SHA-256 checks passed.", nil},
		{"range kept", protocol.ModeEdit, "It takes 10-20 minutes.", "It takes 10-30 minutes.", []string{"quantity_missing:s:20 minutes", "quantity_changed:c:30 minutes"}},
		{"url dropped in draft", protocol.ModeDraft, "Slides: https://ex.org/deck.", "Slides are ready.", nil},
	}
	for _, c := range cases {
		r := request(c.mode, c.src, c.cand)
		if got := summary(r, Check(r)); !slices.Equal(got, c.want) {
			t.Errorf("%s: Check = %q, want %q", c.name, got, c.want)
		}
	}
}

func TestCheckMarkdown(t *testing.T) {
	src := "Run `go test ./...` and read [the guide](https://ex.org/guide)."
	cases := []struct {
		name, cand string
		mode       protocol.Mode
		want       []string
	}{
		{"moved", "Read [the guide](https://ex.org/guide), then run `go test ./...`.", protocol.ModeEdit, nil},
		{"code changed", "Run `go test` and read [the guide](https://ex.org/guide).", protocol.ModeEdit, []string{"code_changed:s:go test ./..."}},
		{"code invented", "Run `go vet` and read [the guide](https://ex.org/guide).", protocol.ModeDraft, []string{"code_added:c:go vet"}},
		{"label backticked", "Run `go test ./...` and read [`the guide`](https://ex.org/guide).", protocol.ModeEdit, nil},
		{"label reworded", "Run `go test ./...` and read [the docs](https://ex.org/guide).", protocol.ModeEdit, []string{"link_label_changed:c:the docs"}},
		{"label reworded draft", "Run `go test ./...` and read [the docs](https://ex.org/guide).", protocol.ModeDraft, nil},
		{"target added", "Run `go test ./...` and read [the guide](https://ex.org/guide) and [this](https://evil.example).", protocol.ModeDraft, []string{"link_added:c:this"}},
		{"html", "Run `go test ./...` and read <a href=\"https://ex.org/guide\">the guide</a>.", protocol.ModeDraft, []string{"unsupported_format:c:<a href=\"https://ex.org/guide\">", "unsupported_format:c:</a>"}},
	}
	for _, c := range cases {
		r := request(c.mode, src, c.cand)
		r.Format = protocol.FormatMarkdown
		if got := summary(r, Check(r)); !slices.Equal(got, c.want) {
			t.Errorf("%s: Check = %q, want %q", c.name, got, c.want)
		}
	}
}

func TestCheckLocksAndOrder(t *testing.T) {
	r := request(protocol.ModeEdit, "I use Go on Monday.", "I use Google on Tuesday.")
	r.Terms = []string{"Go"}
	fs := Check(r)
	if len(fs) < 2 || fs[0].Code != "term_missing" || fs[0].Level != protocol.LevelBlock {
		t.Errorf("Check = %v, want term_missing (block) first", summary(r, fs))
	}
	if protocol.StatusOf(fs) != protocol.StatusBlock {
		t.Errorf("status = %s, want block", protocol.StatusOf(fs))
	}
}

func TestCheckCleanModeReplays(t *testing.T) {
	r := protocol.Request{Mode: protocol.ModeClean, Format: protocol.FormatPlain, Source: "a\u200bb", Candidate: "ab",
		Edits: []protocol.Edit{{Start: 1, End: 4, Before: "\u200b"}}}
	if fs := Check(r); len(fs) != 0 {
		t.Errorf("clean replay = %v, want nothing", fs)
	}
	r.Candidate = "aXb"
	if fs := Check(r); len(fs) != 1 || fs[0].Code != "clean_mismatch" {
		t.Errorf("clean replay of a changed candidate = %v, want clean_mismatch", fs)
	}
}

func TestLexicon(t *testing.T) {
	for verb := range strings.FieldsSeq("build create design lead launch ship write implement develop deliver own architect manage " +
		"reduce improve increase deploy migrate fix drive spearhead scale optimize optimise grow run author maintain introduce cut " +
		"release rewrite refactor automate help contribute assist establish invent start oversee coordinate mentor co-write organize organise") {
		if !inSet(ownershipStems, stem(verb)) {
			t.Errorf("stem(%q) = %q, which ownershipStems does not list", verb, stem(verb))
		}
	}
	stems := map[string]string{"shipped": "ship", "shipping": "ship", "ships": "ship", "built": "build", "wrote": "writ",
		"meetings": "meet", "approves": "approv", "approved": "approv", "tries": "try", "classes": "class", "bus": "bus",
		"billing": "bill", "led": "lead", "studied": "study", "status": "status", "analysis": "analysis"}
	for w, want := range stems {
		if got := stem(w); got != want {
			t.Errorf("stem(%q) = %q, want %q", w, got, want)
		}
	}
	numbers := map[string]int{"twelve": 12, "dozen": 12, "twenty-five": 25, "zero": 0, "ninety-nine": 99}
	for w, want := range numbers {
		if got, ok := numberWord(w); !ok || got != want {
			t.Errorf("numberWord(%q) = %d, %v; want %d", w, got, ok, want)
		}
	}
	for _, w := range []string{"one", "five-twenty", "twenty-ten", "hundred", "x-y", ""} {
		if n, ok := numberWord(w); ok {
			t.Errorf("numberWord(%q) = %d, want not a number", w, n)
		}
	}
	if v, ok := lookup(irregular, "wrote"); !ok || v != "write" {
		t.Errorf("lookup(wrote) = %q, %v", v, ok)
	}
	if _, ok := lookup(irregular, "rote"); ok {
		t.Error("lookup must match whole keys only")
	}
	for w, want := range map[string]bool{"p95": true, "p999": true, "median": true, "p": false, "pX1": false, "pod": false} {
		if isMetric(w) != want {
			t.Errorf("isMetric(%q) = %v, want %v", w, !want, want)
		}
	}
	if normWord("Today’s") != "today" || normWord("DON’T") != "don't" {
		t.Errorf("normWord = %q, %q", normWord("Today’s"), normWord("DON’T"))
	}
}

func TestUnits(t *testing.T) {
	cases := []struct {
		unit, dim, size string
	}{
		{"ms", "time", "1/1000"}, {"s", "time", "1"}, {"hours", "time", "3600"}, {"µs", "time", "1/1000000"},
		{"B", "data", "8"}, {"b", "data", "1"}, {"kB", "data", "8000"}, {"KB", "data", "8000"}, {"MB", "data", "8000000"},
		{"Mb", "data", "1000000"}, {"MiB", "data", "8388608"}, {"Gbit", "data", "1000000000"}, {"TB", "data", "8000000000000"},
		{"%", "percent", "1"}, {"USD", "currency:USD", "1"},
	}
	for _, c := range cases {
		dim, size, ok := unitOf(c.unit)
		if !ok || dim != c.dim || size.RatString() != c.size {
			t.Errorf("unitOf(%q) = %s %v %v, want %s %s", c.unit, dim, size, ok, c.dim, c.size)
		}
	}
	for _, u := range []string{"m", "mb", "XB", "kiB", "Mbps", "files"} {
		if _, _, ok := unitOf(u); ok {
			t.Errorf("unitOf(%q) is known, want unknown", u)
		}
	}
}

func TestTimes(t *testing.T) {
	s := "On 6 January, January 6th, 2027-01-06, Jan 6, 2027 at 3pm, 3:30 p.m., 15:00, 9:00, noon, EOD, next Monday, Friday, in March 2027, may 5."
	var got []string
	for _, te := range findTimes(s) {
		got = append(got, te.norm)
	}
	want := []string{"date:2027-01-06", "date:-01-06", "date:-01-06", "date:2027-01-06", "clock:15:00", "clock:15:30",
		"clock:15:00", "clock12:9:00", "clock:12:00", "day:end of day", "day:next monday", "weekday:friday", "month:03-2027"}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("findTimes = %q\nwant %q", got, want)
	}
	if ts := findTimes("31 February is fake, 32 March too."); len(ts) != 1 || ts[0].norm != "date:-02-31" {
		t.Errorf("findTimes of impossible days = %v, want only 31 February kept", ts)
	}
}

func TestQuantityContext(t *testing.T) {
	qs := findQuantities("Staging p95 fell from about 260 ms to 180 ms. We have 1.27.5 and ~5% and 4xx and v2 and 3rd.")
	var got []string
	for _, q := range qs {
		got = append(got, q.literal+"|"+q.dim+"|"+q.quals+"|"+q.scope)
	}
	want := []string{"260|time|about,from|staging,p95", "180|time|to|staging,p95", "1.27.5|count||", "5|percent|about|"}
	if !slices.Equal(got, want) {
		t.Errorf("findQuantities = %q\nwant %q", got, want)
	}
}

func TestQuantityBindsToNearestScope(t *testing.T) {
	cases := map[string]string{
		"We saw two timeouts in staging, but no production data.": "staging,",
		"Staging is 180 ms and production is 260 ms.":             "staging,",
		"In production, p99 was 9 ms.":                            "production,p99",
	}
	for s, want := range cases {
		if qs := findQuantities(s); len(qs) == 0 || qs[0].scope != want {
			t.Errorf("findQuantities(%q) first scope = %v, want %q", s, qs, want)
		}
	}
	r := request(protocol.ModeDraft, "I wrote tests for Go service. Team built it. Two timeouts in staging. No production data.",
		"No, the team built the service. I wrote the tests. We saw two timeouts in staging, but we have no production data yet.")
	if got := summary(r, Check(r)); len(got) != 0 {
		t.Errorf("an answer that starts with No and merges facts = %q, want nothing", got)
	}
}

func FuzzCheckIdentity(f *testing.F) {
	f.Add("Staging p95 fell from 260 ms to 180 ms on 6 January. I built it; we did not ship billing.", false)
	f.Add("Run `go test` and see [docs](https://ex.org). Hi Sam 👩\u200d💻 \u202e", true)
	f.Fuzz(func(t *testing.T, s string, markdown bool) {
		if !utf8.ValidString(s) || strings.TrimSpace(s) == "" {
			return
		}
		r := request(protocol.ModeEdit, s, s)
		if markdown {
			r.Format = protocol.FormatMarkdown
		}
		fs := Check(r)
		for _, f := range fs {
			if f.Level != protocol.LevelNote && f.Code != "unsupported_format" {
				t.Fatalf("an unchanged text got %s at [%d,%d)", f.Code, f.Start, f.End)
			}
			if f.Start < 0 || f.End > len(s) || f.Start > f.End || !utf8.RuneStart(s[min(f.Start, len(s)-1)]) && f.Start < len(s) {
				t.Fatalf("finding %s has an invalid range [%d,%d) for %d bytes", f.Code, f.Start, f.End, len(s))
			}
		}
	})
}

func FuzzCheckOffsets(f *testing.F) {
	f.Add("I wrote the tests on 6 January for 5 MB.", "I built it on 7 January for 5 Mb.", false)
	f.Add("[a](https://x.y) `c`", "[b](https://x.z) `d`", true)
	f.Fuzz(func(t *testing.T, src, cand string, markdown bool) {
		if !utf8.ValidString(src) || !utf8.ValidString(cand) || strings.TrimSpace(src) == "" || strings.TrimSpace(cand) == "" {
			return
		}
		r := request(protocol.ModeEdit, src, cand)
		if markdown {
			r.Format = protocol.FormatMarkdown
		}
		first := Check(r)
		for _, f := range first {
			txt := cand
			if f.Side == protocol.SideSource {
				txt = src
			}
			if f.Start < 0 || f.Start > f.End || f.End > len(txt) {
				t.Fatalf("finding %s has range [%d,%d) outside %d bytes", f.Code, f.Start, f.End, len(txt))
			}
			if !utf8.ValidString(txt[f.Start:f.End]) {
				t.Fatalf("finding %s splits a character", f.Code)
			}
		}
		if again := Check(r); !slices.EqualFunc(first, again, func(a, b protocol.Finding) bool {
			return a.Code == b.Code && a.Start == b.Start && a.End == b.End && a.Side == b.Side
		}) {
			t.Fatal("Check is not deterministic")
		}
	})
}

// BenchmarkCheck uses the design's swapped staging and production p95 pair.
func BenchmarkCheck(b *testing.B) {
	r := request(protocol.ModeEdit, "Staging p95 is 180 ms. Production p95 is 260 ms.", "Staging p95 is 260 ms. Production p95 is 180 ms.")
	for b.Loop() {
		Check(r)
	}
}

func BenchmarkCheckLarge(b *testing.B) {
	para := "The team shipped the billing migration on 6 January. Staging p95 fell from 260 ms to 180 ms. I wrote the rollback checks. "
	src := strings.Repeat(para, 500)
	cand := strings.Replace(src, "180 ms", "160 ms", 1)
	r := request(protocol.ModeEdit, src, cand)
	b.SetBytes(int64(len(src) + len(cand)))
	for b.Loop() {
		Check(r)
	}
}
