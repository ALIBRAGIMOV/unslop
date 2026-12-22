package check

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/ALIBRAGIMOV/unslop/internal/protocol"
	"github.com/ALIBRAGIMOV/unslop/internal/text"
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
		{"for is not a recipient", protocol.ModeDraft, "See the guide for Mac.", "See the guide for Linux.", []string{"name_added:c:Linux"}},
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
		{"helped lead", protocol.ModeEdit, "I helped with the rollout and wrote the rollback checks.", "I helped lead the rollout and wrote the rollback checks.", []string{"actor_changed:c:lead"}},
		{"helped to lead kept", protocol.ModeEdit, "I helped lead the rollout.", "I helped to lead the rollout.", nil},
		{"helped lead to led", protocol.ModeEdit, "I helped lead the rollout.", "I led the rollout.", []string{"actor_changed:c:led"}},
		{"help is not a claim alone", protocol.ModeDraft, "The guide can help lead users to the right page.", "The guide helps lead users to the right page.", nil},
		{"wrote is authored", protocol.ModeEdit, "I helped with the rollout and wrote the rollback checks.", "I supported the rollout and authored the rollback checks.", nil},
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
		{"hyphen id", protocol.ModeDraft, "Logs are in the build folder.", "Logs are in build-752039059 and SHA-256 checks passed.", []string{"name_added:c:SHA-256"}},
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

// TestCheckStrength covers the strength of a claim: evidence verbs,
// reporting verbs and added emphasis.
func TestCheckStrength(t *testing.T) {
	cases := []struct {
		name, src, cand string
		want            []string
	}{
		{"suggests to shows", "The data suggests the cache causes the slowdown.", "The data shows the cache causes the slowdown.",
			[]string{"qualifier_changed:c:The data shows the cache causes the slowdown."}},
		{"shows to proves", "The data shows the cache causes the slowdown.", "The data proves the cache causes the slowdown.",
			[]string{"qualifier_changed:c:The data proves the cache causes the slowdown."}},
		{"appears to", "The cache appears to cause the slowdown.", "The cache causes the slowdown.",
			[]string{"qualifier_changed:c:The cache causes the slowdown."}},
		{"reportedly", "The outage reportedly started in the cache.", "The outage started in the cache.",
			[]string{"qualifier_changed:c:The outage started in the cache."}},
		{"said to warned", "The engineer said the bridge needs inspection.", "The engineer warned the bridge needs inspection.",
			[]string{"qualifier_changed:c:The engineer warned the bridge needs inspection."}},
		{"added emphasis", "The cache cut the build time.", "The cache significantly cut the build time.",
			[]string{"qualifier_changed:c:The cache significantly cut the build time."}},
		{"hedge reworded", "The survey suggests returns are rising.", "The survey indicates returns are rising.", nil},
		{"weaker is fine", "The data proves the cache causes the slowdown.", "The data suggests the cache causes the slowdown.", nil},
		{"it appears", "It appears the cache is stale.", "The cache is stale.", []string{"qualifier_changed:c:The cache is stale."}},
		{"proposal", "I suggest we meet on Tuesday.", "Let's meet on Tuesday.", nil},
		{"request", "Please indicate your preferred date.", "Please tell us your preferred date.", nil},
		{"imperative", "Suggest a new date to the client.", "Propose a new date to the client.", nil},
		{"literal appears", "The dialog appears when you click Save.", "The dialog shows when you click Save.", nil},
		{"strong word moved", "QA warned us about the cache. The cache fix is in.", "The cache fix is in, as QA warned.", nil},
		{"same strength", "She warned that the bridge needs inspection.", "She warned the bridge needs an inspection.", nil},
	}
	for _, c := range cases {
		r := request(protocol.ModeEdit, c.src, c.cand)
		if got := summary(r, Check(r)); !slices.Equal(got, c.want) {
			t.Errorf("%s: Check = %q, want %q", c.name, got, c.want)
		}
	}
}

// TestCheckFaithfulRewrites holds rewrites that keep the meaning and once
// raised a false alarm, each next to the real change it resembles.
func TestCheckFaithfulRewrites(t *testing.T) {
	cases := []struct {
		name, src, cand string
		want            []string
	}{
		{"what if", "What if we moved the launch to Friday?", "We could move the launch to Friday.", nil},
		{"real condition", "Move the launch if QA approves.", "Move the launch.", []string{"condition_changed:c:Move the launch."}},
		{"era idiom", "In today's fast-paced world, teams need clear notes.", "Teams need clear notes.", nil},
		{"real today", "Today's release is delayed.", "The release is delayed.", []string{"time_missing:s:Today"}},
		{"generic day", "The export is slow, and you feel it on a Tuesday afternoon.", "The export is slow, and you feel it.", nil},
		{"real day", "The export review is on Tuesday afternoon.", "The export review is soon.", []string{"time_missing:s:Tuesday"}},
		{"compressed negation", "This matters because the vendor isn't waiting.", "The vendor is.", []string{"polarity_changed:c:The vendor is."}},
		{"down from", "We cut p95 from 260 ms to 180 ms.", "p95 is now 180 ms, down from 260 ms.", nil},
		{"direction flipped", "Latency fell from 260 ms to 180 ms.", "Latency fell from 180 ms to 260 ms.",
			[]string{"qualifier_changed:c:180 ms", "qualifier_changed:c:260 ms"}},
		{"starting price", "Plans start from $5 a month.", "Plans cost $5 a month.", []string{"qualifier_changed:c:$5"}},
		{"up from", "Latency rose from 180 ms to 260 ms.", "Latency is now 260 ms, up from 180 ms.", nil},
		{"one amount in two roles, reordered", "p95 went from 200 ms to 180 ms, then from 180 ms to 150 ms.",
			"p95 went from 180 ms to 150 ms, having gone from 200 ms to 180 ms.", nil},
		{"direction flipped with a borrowed unit", "It went from 14 to 11 minutes.", "It went from 11 minutes to 14 minutes.",
			[]string{"qualifier_changed:c:11 minutes", "qualifier_changed:c:14 minutes"}},
		{"borrowed unit, lost qualifier", "It dropped from about 14 to 11 minutes.", "It dropped from 14 minutes to 11 minutes.",
			[]string{"qualifier_changed:c:14 minutes"}},
		{"unit said once", "It dropped from 14 to 11 minutes.", "It dropped from 14 minutes to 11 minutes.", nil},
		{"unit from the sentence before", "Exporting a 2 GB file used to take 14 minutes. Now it takes 11.",
			"Exporting a 2 GB file now takes 11 minutes, down from 14.", nil},
		{"unit moved", "Upload 5 MB in 3 chunks.", "Upload 5 chunks of 3 MB.",
			[]string{"quantity_missing:s:5 MB", "quantity_missing:s:3", "quantity_changed:c:5", "quantity_changed:c:3 MB"}},
		{"unit invented", "The limit is 5.", "The limit is 5 MB.", []string{"quantity_missing:s:5", "quantity_changed:c:5 MB"}},
		{"repeat said once", "We need 99% of requests under 400 ms. In the test, 99.4% finished under 400 ms.",
			"In the test, 99.4% finished under 400 ms, beating our 99% target.", nil},
		{"amount dropped", "Uploads are capped at 5 MB and jobs at 2 GB.", "Uploads are capped at 5 MB.", []string{"quantity_missing:s:2 GB"}},
	}
	for _, c := range cases {
		r := request(protocol.ModeEdit, c.src, c.cand)
		if got := summary(r, Check(r)); !slices.Equal(got, c.want) {
			t.Errorf("%s: Check = %q, want %q", c.name, got, c.want)
		}
	}
}

// TestCheckPublishedExamples runs before-and-after examples that five
// popular writing skills publish as good rewrites (stop-slop, humanizer,
// no-ai-slop, academic-humanizer and avoid-ai-writing; all MIT licensed,
// read on 2026-12-19). want lists the codes a changed meaning must raise;
// nil means the rewrite must stay clear. Two rows record limits: the meaning
// moved and the checker cannot see it.
func TestCheckPublishedExamples(t *testing.T) {
	cases := []struct {
		name, before, after string
		want                []string
	}{
		{"stop-slop 1: complex becomes manageable",
			"Here's the thing: building products is hard. Not because the technology is complex. Because people are complex. Let that sink in.",
			"Building products is hard. Technology is manageable. People aren't.", []string{"polarity_changed"}},
		{"stop-slop 2: most teams becomes teams",
			"It turns out that most teams struggle with alignment. The uncomfortable truth is that nobody wants to admit they're confused. And that's okay.",
			"Teams struggle with alignment. Nobody admits confusion.", []string{"scope_changed"}},
		{"stop-slop 3: isn't waiting becomes is",
			"In today's fast-paced landscape, we need to lean into discomfort and navigate uncertainty with clarity. This matters because your competition isn't waiting.",
			"Move faster. Your competition is.", []string{"polarity_changed"}},
		{"stop-slop 4: limit, a dropped only in merged fragments",
			"Speed. Quality. Cost. You can only pick two. That's it. That's the tradeoff.", "Speed, quality, cost—pick two.", nil},
		{"stop-slop 5: faithful",
			"What if I told you that the best teams don't optimize for productivity? Here's what I mean: they optimize for learning. Think about it.",
			"The best teams optimize for learning, not productivity.", nil},
		{"humanizer 13: faithful merge",
			"Exporting a 2 GB file used to take 14 minutes. Now it takes 11. That's the kind of improvement that changes how teams think about work. You feel it on a Tuesday afternoon when someone's waiting for a file.",
			"Exporting a 2 GB file now takes 11 minutes, down from 14.", nil},
		{"humanizer 26: faithful, a repeat said once",
			"As you know, we agreed that we need 99% of requests under 400 ms. The results are in. Across 41,228 requests, 99.4% finished under 400 ms. So yes, we can ship today.",
			"Yes, we can ship today. Across 41,228 requests, 99.4% finished under 400 ms, beating our 99% target.", nil},
		{"humanizer 12: added facts without numbers",
			"Additionally, the widespread adoption of pasta is an enduring testament to Italian influence on the Somali culinary landscape.",
			"Pasta dishes such as baasto became common in Somalia under Italian colonial rule.", []string{"content_added"}},
		{"humanizer 9: faithful, uncertainty kept",
			"It could potentially be argued that the survey might suggest returns are rising. We can't tell whether the policy caused it.",
			"The survey suggests returns may be rising. We can't tell whether the policy caused it.", nil},
		{"no-ai-slop: figures the draft never had",
			"The integration improved efficiency.", "The integration cut deploy time from 40 minutes to 4.", []string{"quantity_changed"}},
		{"no-ai-slop: more figures the draft never had",
			"The tool significantly improves engineering productivity.", "The tool cut review time from 30 minutes to 8.", []string{"quantity_changed"}},
		{"academic-humanizer 2.1: figures the draft never had",
			"We prove that our method significantly outperforms all prior approaches.",
			"Our method improves held-out accuracy by 4--7 points over the strongest prior approach (Table 3); the gain is significant at p < 0.01 by a paired test.",
			[]string{"content_added", "quantity_changed"}},
		{"academic-humanizer layer 4: figures the draft never had",
			"Our method is more robust.",
			"Our method's accuracy drops by 2 points under distribution shift, versus 11 points for the baseline (Figure 3).",
			[]string{"content_added", "quantity_changed"}},
		{"avoid-ai-writing demo: faithful",
			"Certainly! Acme Analytics, a vibrant startup nestled in the heart of Boulder's thriving tech ecosystem, has secured $40M in Series B funding — marking a watershed moment for the observability landscape. The platform serves as a unified hub, featuring real-time dashboards, boasting sub-second queries, and presenting a seamless integration layer. Moreover, experts believe Acme is poised to disrupt the market. In conclusion, the future looks bright!",
			"Acme Analytics, a Boulder-based startup, raised a $40M Series B. Its observability platform has real-time dashboards, runs queries in under a second, and includes an integration layer.", nil},
	}
	for _, c := range cases {
		var got []string
		for _, f := range Check(request(protocol.ModeEdit, c.before, c.after)) {
			if f.Level != protocol.LevelNote && !slices.Contains(got, f.Code) {
				got = append(got, f.Code)
			}
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: codes = %q, want %q", c.name, got, c.want)
		}
	}
}

func TestCheckQuotes(t *testing.T) {
	said := `She wrote, "The pilot starts with two clinics in Leeds."`
	cases := []struct {
		name, src, cand string
		mode            protocol.Mode
		want            []string
	}{
		{"exact", said, `Her note reads: "The pilot starts with two clinics in Leeds."`, protocol.ModeEdit, nil},
		{"curly marks", said, "Her note reads: “The pilot starts with two clinics in Leeds.”", protocol.ModeEdit, nil},
		{"shortened", said, `"The pilot starts with two clinics," she wrote.`, protocol.ModeEdit, nil},
		{"reworded", said, `She wrote, "The pilot will start with two clinics in Leeds."`, protocol.ModeEdit,
			[]string{"quote_changed:c:The pilot will start with two clinics in Leeds."}},
		{"paraphrase without marks", said, "She wrote that the pilot will start with two clinics in Leeds.", protocol.ModeEdit, nil},
		{"invented", "The pilot went well.", `As the lead put it, "this pilot changed everything for us."`, protocol.ModeDraft,
			[]string{"quote_changed:c:this pilot changed everything for us."}},
		{"quoted label", "Click Save and continue.", `Click "Save and continue" to finish.`, protocol.ModeDraft, nil},
		{"short label", "Mark the ticket as done.", `Set the status to "in review".`, protocol.ModeDraft, nil},
		{"a line to say", "I wrote the tests. Team built it.", `"The team built it. I wrote the tests for it."`, protocol.ModeDraft, nil},
		{"a curly line to say", "I wrote the tests. Team built it.", "“The team built it. I wrote the tests for it.”\n", protocol.ModeDraft, nil},
		{"a framed line to say quotes nobody", "I wrote the tests. Team built it.", `My answer: "The team built it. I wrote the tests for it."`, protocol.ModeDraft, nil},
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
	for word := range strings.FieldsSeq("prove proves proved proven proving guarantee guarantees guaranteed definitely significantly " +
		"warned warns warning claimed admitted insists conceded alleges boasted complained threatened vowed denied demanded promised") {
		if !inSet(strongStems, stem(word)) {
			t.Errorf("stem(%q) = %q, which strongStems does not list", word, stem(word))
		}
	}
	for word := range strings.FieldsSeq("suggests suggested indicates indicating seems appeared implies implied") {
		if !inSet(evidenceStems, stem(word)) {
			t.Errorf("stem(%q) = %q, which evidenceStems does not list", word, stem(word))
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
	const amounts = "Staging p95 fell from about 260 ms to 180 ms. We have 1.27.5 and ~5% and 4xx and v2 and 3rd."
	qs := findQuantities(amounts, amounts)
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
		if qs := findQuantities(s, s); len(qs) == 0 || qs[0].scope != want {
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
		if len(src)%2 == 0 { // also try a draft that answers a message
			r.Mode, r.Ask = protocol.ModeDraft, strings.ToValidUTF8(src[:len(src)/2], "")
		}
		first := Check(r)
		protocol.Quote(first, src, cand)
		for _, f := range first {
			txt := cand
			if f.Side == protocol.SideSource {
				txt = src
			}
			if f.Start < 0 || f.Start > f.End || f.End > len(txt) {
				t.Fatalf("finding %s has range [%d,%d) outside %d bytes", f.Code, f.Start, f.End, len(txt))
			}
			if !utf8.ValidString(txt[f.Start:f.End]) || !utf8.ValidString(f.Text) || !utf8.ValidString(f.SourceText) {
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

// BenchmarkCheck checks a swapped staging and production p95 pair.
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

// The line-of-thought notes come from a reply its reader could not follow:
// an arrow chain of stages nobody asked for, contrast lines and caveat
// after caveat. Notes never change the status.
func TestCheckLineOfThought(t *testing.T) {
	cases := []struct {
		name      string
		src, cand string
		want      []string
	}{
		{"new arrow chain", "Together, a teacher and a brain scientist give three stages: notice, automate, consolidate.", "Together they give three stages: **notice → automate → consolidate**.",
			[]string{"frame_added:c:notice → automate → consolidate"}},
		{"ascii arrows", "Fix the reply.", "Plan -> draft -> check, then send.", []string{"frame_added:c:Plan -> draft -> check"}},
		{"chain from the source", "The flow is notice -> automate -> consolidate.", "It runs notice → automate → consolidate.", nil},
		{"one replacement arrow", "Use the adverb.", `Change "happy" → "happily".`, nil},
		{"two separate pairs", "Swap big for large and small for tiny.", "Swap big → large, small → tiny.", nil},
		{"three new caveats", "Sleep helps. A later study disagreed. It is cheap. The effect is small.", "Sleep helps. One caveat: a later study disagreed. That said, it is cheap, though the effect is small.",
			[]string{"caveat_pile:c:though the"}},
		{"two caveats", "Sleep helps. A later study disagreed. It is cheap.", "Sleep helps. One caveat: a later study disagreed. That said, it is cheap.", nil},
		{"caveats from the source", "Results are mixed. That said, it is cheap. One caveat: it is small.", "Results are mixed. That said, it is cheap. One caveat: it is small.", nil},
		{"although counts once", "Rest helps.", "Rest helps, although the effect is small. To be fair, it is cheap.", nil},
		{"feels like contrast", "Repeating feels like cheating. It is the mechanism.", "Repeating feels like cheating, but it's the mechanism.",
			[]string{"stock_phrase:c:feels like cheating, but it's"}},
		{"isn't contrast", "Plan the reply.", "This isn't a style problem, it's a planning problem.",
			[]string{"stock_phrase:c:This isn't a style problem, it's"}},
		{"not just contrast", "It is not just faster; it is cheaper too.", "It is not just faster, but cheaper.", []string{"stock_phrase:c:not just faster, but"}},
		{"contrast from the source", "It isn't a bug, it's a feature.", "It isn't a bug, it's a feature.", nil},
		{"plain negation", "The shop is not open.", "It is not open.", nil},
	}
	for _, c := range cases {
		r := request(protocol.ModeDraft, c.src, c.cand)
		fs := Check(r)
		if got := summary(r, fs); !slices.Equal(got, c.want) {
			t.Errorf("%s: Check(%q) = %q, want %q", c.name, c.cand, got, c.want)
		}
		if st := protocol.StatusOf(fs); st != protocol.StatusClear {
			t.Errorf("%s: status %s, want clear: notes never ask for review", c.name, st)
		}
	}
}

func TestArrowChainsInMarkdown(t *testing.T) {
	r := protocol.Request{Mode: protocol.ModeDraft, Channel: protocol.ChannelMessage, Format: protocol.FormatMarkdown,
		Source: "The hot path has ears, a judge and a gate. Run `a -> b -> c`.", Candidate: "Run `a -> b -> c` in code.\n\n| Stage | Flow |\n| --- | --- |\n| Hot path | Ears → Judge → Gate |\n"}
	want := []string{"frame_added:c:Ears → Judge → Gate"}
	if got := summary(r, Check(r)); !slices.Equal(got, want) {
		t.Errorf("Check(markdown) = %q, want %q: code is not prose, a table cell is", got, want)
	}
}

// The phrase lists are searched with FindFolded, so every entry must be
// spelled the way text.Fold spells it.
func TestPhraseListsAreFolded(t *testing.T) {
	for _, list := range []string{caveatMarkers, stockOpenings, stockPhrases} {
		for m := range strings.SplitSeq(list, "|") {
			if got := text.Fold("x " + strings.ToLower(m) + " y").FindFolded(m); len(got) != 1 {
				t.Errorf("Fold(%q).FindFolded(%q) found %d matches, want 1: the entry is not in folded form", strings.ToLower(m), m, len(got))
			}
		}
	}
}

// Added content is the invented fact with no number in it: a sentence that
// says mostly what the source does not, or a name the source never gives.
func TestCheckAdded(t *testing.T) {
	notes := "Maya designed the app. I wrote the onboarding copy and ran three user interviews. Sign-ups rose after the launch."
	cases := []struct {
		name      string
		mode      protocol.Mode
		src, cand string
		want      []string
	}{
		{"invented story", protocol.ModeDraft, notes,
			"I wrote the onboarding copy. Late one night, a frustrated customer emailed our founder and changed how the whole company thinks about design.",
			[]string{"content_added:c:Late one night, a frustrated customer emailed our founder and changed how the whole company thinks about design."}},
		{"invented reason", protocol.ModeEdit, "The release slipped by a week.",
			"The release slipped by a week because the security review uncovered problems in the payment module.",
			[]string{"content_added:c:The release slipped by a week because the security review uncovered problems in the payment module."}},
		{"faithful expansion", protocol.ModeDraft, notes,
			"Maya designed the app, and I wrote the onboarding copy. I also ran three user interviews. After the launch, sign-ups rose.", nil},
		{"courtesy line", protocol.ModeDraft, "Can't make today's call. Ask for Thursday.",
			"Thanks for your patience, and sorry for the late notice. I can't make today's call. Could we move it to Thursday?", nil},
		{"related word forms", protocol.ModeEdit, "We agreed to simplify the installer for Italian users after testing.",
			"After the tests, there was agreement on a simpler installation for users in Italy.", nil},
		{"new name", protocol.ModeDraft, notes, "Maya designed the app with help from Stripe, and I wrote the onboarding copy.",
			[]string{"name_added:c:Stripe"}},
		{"new two-word name", protocol.ModeDraft, notes, "I wrote the onboarding copy for Acme Analytics.",
			[]string{"name_added:c:Acme Analytics"}},
		{"name from the source in another case", protocol.ModeEdit, "we deploy with github actions", "We deploy with GitHub Actions.", nil},
		{"possessive and compound of a source name", protocol.ModeEdit, "The startup is in Boulder.", "It is a Boulder-based startup, and Boulder's rents are high.", nil},
		{"longer form of a source word", protocol.ModeEdit, "It runs on a Mac.", "It runs on a MacBook.", nil},
		{"sentence start is not a name", protocol.ModeEdit, "The parser is slow.", "Parsing is slow. Honestly, the parser is slow.", nil},
		{"after a colon", protocol.ModeEdit, "The result is that the deploy failed.", "Result: Deploy failed.", nil},
		{"weekday and month", protocol.ModeEdit, "We meet next week.", "We meet on Tuesday in March.",
			[]string{"time_missing:s:next week", "time_changed:c:Tuesday", "time_changed:c:March"}},
		{"title-case heading", protocol.ModeEdit, "Notes on how it works.", "How It Works\nNotes on how it works.", nil},
		{"other scripts are not judged", protocol.ModeEdit, "Созвон с клиентом в четверг.",
			"Привет! Созвон с нашим новым важным клиентом из Казани пройдёт в четверг.", nil},
	}
	for _, c := range cases {
		r := request(c.mode, c.src, c.cand)
		if got := summary(r, Check(r)); !slices.Equal(got, c.want) {
			t.Errorf("%s: Check(%q) = %q, want %q", c.name, c.cand, got, c.want)
		}
	}
}

// The courtesy list is matched against stems, so each word a polite line
// uses must reduce to an entry.
func TestCourtesyStems(t *testing.T) {
	for w := range strings.FieldsSeq("thanks sorry apologies apologize apologise appreciate grateful glad happy pleased pleasure welcome regards wishes kind kindly patience") {
		if !inSet(courtesyStems, stem(w)) {
			t.Errorf("stem(%q) = %q, which courtesyStems lacks", w, stem(w))
		}
	}
}

// A multiplier is an amount: "3x", "3×" and "3 times" are the same claim,
// and a new or changed one is reported like any other number.
func TestCheckMultipliers(t *testing.T) {
	cases := []struct {
		name, src, cand string
		want            []string
	}{
		{"changed", "The cache made it 3x faster.", "The cache made it 5x faster.", []string{"quantity_missing:s:3x", "quantity_changed:c:5x"}},
		{"invented", "Search got faster.", "Search got 10X faster.", []string{"quantity_changed:c:10X"}},
		{"same in words", "The cache made it 3 times faster.", "The cache made it 3x faster.", nil},
		{"same with a sign", "The cache made it three times faster.", "The cache made it 3× faster.", nil},
		{"a size is not a multiplier", "The screen is 1920x1080.", "The screen is 1920x1080.", nil},
		{"an error class is not a multiplier", "We saw 4xx errors.", "We saw 4xx errors.", nil},
	}
	for _, c := range cases {
		r := request(protocol.ModeEdit, c.src, c.cand)
		if got := summary(r, Check(r)); !slices.Equal(got, c.want) {
			t.Errorf("%s: Check(%q) = %q, want %q", c.name, c.cand, got, c.want)
		}
	}
}

// These cases come from answers real hosts wrote from notes: each was
// faithful and still drew a review, or was wrong and drew none.
func TestCheckHostAnswers(t *testing.T) {
	queue := "Option A, managed queue: $310 a month at current load, no servers to run, maximum message size 256 KB, setup about 2 days. Our messages are about 4 KB."
	cases := []struct {
		name      string
		mode      protocol.Mode
		src, cand string
		want      []string
	}{
		{"a metric word binds its own amount", protocol.ModeDraft, queue,
			"Option A costs $310 a month at current load. Setup takes about 2 days. Our messages are about 4 KB, and its maximum message size is 256 KB.", nil},
		{"a metric moved to another amount", protocol.ModeDraft, queue,
			"Option A allows a maximum of $310 a month.", []string{"scope_changed:c:$310"}},
		{"sentences merged into one", protocol.ModeDraft, "A heap profile shows most live memory in the thumbnail cache. The cache has no size limit.",
			"The heap profile puts most live memory in the thumbnail cache, and that cache has no size limit.", nil},
		{"a merge that drops the negation", protocol.ModeDraft, "A heap profile shows most live memory in the thumbnail cache. The cache has no size limit.",
			"The heap profile puts most live memory in the thumbnail cache, and that cache has a size limit.",
			[]string{"polarity_changed:c:The heap profile puts most live memory in the thumbnail cache, and that cache has a size limit."}},
		{"an answer to a question", protocol.ModeDraft, "Did you finish the migration? Step 5 is not done.",
			"No, the migration is not finished. Step 5 is not done.", nil},
		{"a question rewritten as its opposite", protocol.ModeEdit, "Could you review this by Friday?", "Could you not review this by Friday?",
			[]string{"polarity_changed:c:Could you not review this by Friday?"}},
		{"advice is not a claim", protocol.ModeDraft, "The test covered 2 hours.", "The test covered 2 hours. I would run a longer test.", nil},
		{"a count of the list that follows", protocol.ModeDraft, "The test was short. The renderer was not tested.",
			"Two gaps:\n- The test was short.\n- The renderer was not tested.", nil},
		{"a count that disagrees with its list", protocol.ModeDraft, "The test was short. The renderer was not tested.",
			"Three gaps:\n- The test was short.\n- The renderer was not tested.", []string{"quantity_changed:c:Three"}},
		{"numbered lines", protocol.ModeDraft, "Renew the password. Rerun the job.", "1. Renew the password.\n2. Rerun the job.", nil},
		{"an amount said twice", protocol.ModeDraft, "A patch adds a limit of 500 entries. The load test ran for 2 hours.",
			"A patch adds a limit of 500 entries, and the load test ran for 2 hours. With the 500 entries limit, memory stayed flat.", nil},
		{"a compound states the same amount", protocol.ModeDraft, "The password rotates every 90 days. The pilot ran for 3 weeks.",
			"After the 3-week pilot, we kept the 90-day rotation.", nil},
		{"a compound with another amount", protocol.ModeDraft, "The password rotates every 90 days.", "We kept the 30-day rotation.",
			[]string{"quantity_changed:c:30-day"}},
		{"an environment in a later clause", protocol.ModeDraft, "A patch adds a limit of 500 entries. Old entries are freed. Run a test in production next.",
			"Check the limit of 500 entries, confirm that old entries are freed, and then run a test in production.", nil},
		{"a step number is a label", protocol.ModeDraft,
			"Step 1, the backup, is finished. Step 4 is finished on staging and production. Step 5, dropping the old columns, is blocked.",
			"Steps 1 to 4 are complete. Step 5, dropping the old columns, is blocked.", nil},
		{"a changed step number", protocol.ModeEdit, "Step 5 is blocked.", "Step 4 is blocked.", []string{"quantity_missing:s:5", "quantity_changed:c:4"}},
		{"contributed is helped", protocol.ModeEdit, "I helped with the rollout and wrote the rollback checks.",
			"I contributed to the rollout and wrote the rollback checks.", nil},
		{"co-led is more than helped", protocol.ModeEdit, "I helped with the rollout.", "I co-led the rollout.", []string{"actor_changed:c:co-led"}},
		{"led is more than co-led", protocol.ModeEdit, "I co-led the rollout.", "I led the rollout.", []string{"actor_changed:c:led"}},
		{"the verb mean is not a metric", protocol.ModeEdit, "Here is what I mean: they optimize for learning.", "They optimize for learning.", nil},
	}
	for _, c := range cases {
		r := request(c.mode, c.src, c.cand)
		if got := summary(r, Check(r)); !slices.Equal(got, c.want) {
			t.Errorf("%s: Check(%q) = %q, want %q", c.name, c.cand, got, c.want)
		}
	}
}

// An unchanged text adds nothing, and a text with one new sentence adds only
// that sentence, whatever its names look like. The fuzz target found the
// first case: a name cut down to one letter was never looked up.
func TestAddedNamesSurviveMarkup(t *testing.T) {
	texts := []string{
		"See the A-Z list and the X-1 jet.",
		"We met at the Q's office, then at O'Brien's.",
		"Thanks to _Sam_ and __Lee__ for the help.",
		"Run `Redis` first. Then Redis starts.",
		"Read [the Guide](https://ex.org/Guide) and ask Mr. T-1000.",
	}
	for _, s := range texts {
		for _, markdown := range []bool{false, true} {
			r := request(protocol.ModeEdit, s, s)
			if markdown {
				r.Format = protocol.FormatMarkdown
			}
			if got := summary(r, Check(r)); len(got) != 0 {
				t.Errorf("unchanged %q (markdown %v): Check = %q, want none", s, markdown, got)
			}
			r.Candidate = s + " It also works."
			for _, f := range Check(r) {
				if f.Code == "name_added" || f.Code == "content_added" {
					t.Errorf("%q plus a plain sentence (markdown %v): got %s at [%d,%d), want no added name or content", s, markdown, f.Code, f.Start, f.End)
				}
			}
		}
	}
}

// A text made of unknown names must not cost more than a long ordinary one.
func BenchmarkCheckManyNames(b *testing.B) {
	var sb strings.Builder
	for i := range 4000 {
		fmt.Fprintf(&sb, "we met Zq%dx and Vr%dy there. ", i, i)
	}
	r := request(protocol.ModeDraft, strings.Repeat("The team shipped the billing migration. ", 800), sb.String())
	b.SetBytes(int64(len(r.Source) + len(r.Candidate)))
	for b.Loop() {
		Check(r)
	}
}
