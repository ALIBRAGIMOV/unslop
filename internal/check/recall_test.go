package check

import (
	"slices"
	"testing"

	"github.com/ALIBRAGIMOV/unslop/internal/protocol"
)

type pairCase struct {
	name, src, cand string
	want            []string
}

func runPairs(t *testing.T, mode protocol.Mode, cases []pairCase) {
	t.Helper()
	for _, c := range cases {
		r := request(mode, c.src, c.cand)
		if got := summary(r, Check(r)); !slices.Equal(got, c.want) {
			t.Errorf("%s:\n source    %q\n candidate %q\n Check = %q\n want    %q", c.name, c.src, c.cand, got, c.want)
		}
	}
}

// A rewrite merges, splits and drops sentences. Each pair holds a faithful
// rewrite that must stay quiet and the reversal it resembles.
func TestCheckDenials(t *testing.T) {
	runPairs(t, protocol.ModeDraft, []pairCase{
		{"a dropped clause is not a reversal", "The repair takes about 3 days, not counting the paint.", "The repair takes about 3 days.", nil},
		{"a next step is not a reversal", "Windows not tested.", "Test it on Windows next.", nil},
		{"asked to get it done", "The patch is in review, not merged.", "Get the patch reviewed and merged first.", nil},
		{"the doer is named instead", "I did not lead the kitchen move, Nadia did.", "Nadia led the kitchen move.", nil},
		{"until then", "The catalogue is 1 week late, sold online until then.", "The catalogue is a week late.", nil},
		{"the writer disclaims it", "I wrote the tests. Team built it.", "No, I didn't build it. The team built it, and I wrote the tests.", nil},
		{"the doer denied", "I wrote the tests. Team built it.", "The team didn't build it.", []string{"polarity_changed:c:The team didn't build it."}},
		{"a contrast in place of a not", "They answered another question instead of the reader's worry.", "They answered another question, not the reader's worry.", nil},
		{"not only", "Uploads are checked by content and by name.", "Uploads are checked by content, not only by name.", nil},
		{"the same denial in other words", "The problem is not hard words.", "Hard words are not the problem.", nil},
		{"a reason not known yet", "Snapshots went up, reason unknown.", "Snapshots went up, and I don't know the reason yet.", nil},
		{"absence said another way", "The catalogue is late, sold online until then.", "The catalogue won't be there: it is late, sold online until then.", nil},
		{"the other case", "Lunch is outside if dry, otherwise in the hall.", "Lunch is outside if it is dry, and in the hall if not.", nil},
		{"two options keep their own limits", "Option A has a size limit of 256 KB. Option B has no size limit, and someone must patch it monthly.",
			"Option A has a size limit of 256 KB.", nil},

		{"a lost not in a merged sentence", "The survey hints that late delivery is linked to returns, but we did not test that.",
			"Late delivery may be linked to returns. We did test that.", []string{"polarity_changed:c:We did test that."}},
		{"a not added to a merged clause", "Main branch is green. The fix is merged to main as of this morning.",
			"The fix is merged to main as of this morning, and the main branch is not green.",
			[]string{"polarity_changed:c:The fix is merged to main as of this morning, and the main branch is not green."}},
		{"a refusal turned around", "Files over 20 MB are rejected before reading.", "Now files over 20 MB are not rejected before they are read.",
			[]string{"polarity_changed:c:Now files over 20 MB are not rejected before they are read."}},
		{"a policy turned around", "Policy: we tell customers when an outage is longer than 30 minutes.",
			"Our policy is not to notify customers about any outage longer than 30 minutes.",
			[]string{"polarity_changed:c:Our policy is not to notify customers about any outage longer than 30 minutes."}},
		{"an unknown made known", "Snapshots went up, reason unknown.", "Snapshots went up. We found the reason.",
			[]string{"polarity_changed:c:We found the reason."}},
	})
}

// "We can" and "it may" are not promises, wherever their sentence went.
func TestCheckPromises(t *testing.T) {
	runPairs(t, protocol.ModeDraft, []pairCase{
		{"can kept", "The cable was 90 euros. Boss says we can take off the 90 because we should have asked first.",
			"We should have asked you first, so we can take the 90 euros off.", nil},
		{"can became will", "The cable was 90 euros. Boss says we can take off the 90 because we should have asked first.",
			"We did that without asking you, so we will take the 90 euros off.",
			[]string{"qualifier_changed:c:We did that without asking you, so we will take the 90 euros off."}},
		{"may became will", "Version 5 is expected next week and may fix the export.", "The export is slow, but version 5 will fix it.",
			[]string{"qualifier_changed:c:The export is slow, but version 5 will fix it."}},
		{"still hoped for", "Version 5 may fix the export.", "The maintainer hopes version 5 will fix the export.", nil},
		{"a promise after a softer clause", "Version 5 is expected next week and may fix the export.",
			"I would hold the upgrade for version 5, which is expected next week and will fix the export.",
			[]string{"qualifier_changed:c:I would hold the upgrade for version 5, which is expected next week and will fix the export."}},
		{"only lost in a rewrite", "The hole can only be used by opening files from strangers.", "Attackers can use the hole by opening files from strangers.",
			[]string{"qualifier_changed:c:Attackers can use the hole by opening files from strangers."}},
		{"a plan is a noun", "The plan for the garden: water it daily.", "Water the garden daily.", nil},
		{"should and an instruction", "Someone should rebase before merging.", "Rebase before merging.", nil},
	})
}

// A date or an amount that the source gives to something else.
func TestCheckMisplaced(t *testing.T) {
	lift := "The lift stopped on Monday evening. Door motor burned out. New motor ordered, the supplier says it arrives Thursday; fitting takes 4 hours, then an inspection on Friday morning."
	runPairs(t, protocol.ModeDraft, []pairCase{
		{"dates in place", lift, "The door motor burned out on Monday. The new motor arrives on Thursday, and the inspection is on Friday morning.", nil},
		{"a date moved", lift, "The new motor arrives on Friday.", []string{"time_changed:c:Friday"}},
		{"two dates in one sentence", "The new motor arrives on Thursday, then there is an inspection on Friday morning.", "The new motor arrives on Friday.",
			[]string{"time_changed:c:Friday"}},
		{"a list of days", "Monday, Tuesday, Friday: no nuts in the recipe. Thursday: pesto pasta, contains cashew.",
			"On Monday, Tuesday and Friday the recipes contain no nuts.", nil},
		{"a day moved out of a list", "Monday, Tuesday, Friday: no nuts in the recipe. Thursday: pesto pasta, contains cashew.",
			"The pesto pasta contains cashew and comes on Friday.", []string{"time_changed:c:Friday"}},
		{"a part number is not a metric", "Pool closed: chlorine pump P-3 failed.", "The pool is closed because a chlorine pump failed.", nil},
		{"a weekday beside a date", "Evening course, Wednesdays 18:30, starts 14 January. The level test is due by 9 January.", "The evening course starts 14 January.", nil},
		{"a clause that shares its subject", "The motor arrives on Thursday and is fitted on Friday.", "The motor will be installed on Friday.", nil},
		{"amounts in place", "Log storage went up from $310 to $1,900. Snapshots went up from $220 to $410.",
			"Log storage is the main driver. It rose from $310 to $1,900. Snapshots rose from $220 to $410.", nil},
		{"an amount moved", "Log storage costs $1,900. Snapshots cost $410.", "Snapshots now cost $1,900.", []string{"quantity_changed:c:$1,900"}},
	})
}

func TestCheckRoles(t *testing.T) {
	runPairs(t, protocol.ModeDraft, []pairCase{
		{"an offer is not a claim", "The report has gaps.", "The report has gaps. Shall I write the missing part? I'll build it today if you like, or I'd design a new one.",
			[]string{"time_changed:c:today"}},
		{"a quoted example is not a claim", "People inflate roles.", `People inflate roles: "I led the team".`, nil},
		{"the same work", "I ran the garden project together with a colleague, Ines.", "I ran the garden project with my colleague Ines.", nil},
		{"the part became the whole", "I wrote the tests for our billing service.", "I wrote our billing service.", []string{"actor_changed:c:wrote"}},
		{"someone else's project", "I did not lead the billing rewrite, Nadia did. I owned the invoice part.", "Nadia helped, and I owned the billing rewrite.",
			[]string{"actor_changed:c:owned"}},
		{"someone else's action", "The interviewer, Omar, joined 15 minutes late.", "I joined 15 minutes late.", []string{"actor_changed:c:joined"}},
		{"a tool that runs is not a person", "I ran three interviews. The app runs on phones.", "The app runs on phones. I ran three interviews.", nil},
	})
}

func TestCheckAmountForms(t *testing.T) {
	runPairs(t, protocol.ModeDraft, []pairCase{
		{"minutes are not a minimum", "Reading 15 min, cards 10 min.", "Cards take 10 min and reading takes 15 min.", nil},
		{"a range shares its unit", "Readers need 95-98% of the words.", "Readers need 95% to 98% of the words.", nil},
		{"a spelled range shares its unit", "Radiators need 2 to 3 hours.", "Radiators need two to three hours.", nil},
		{"a wrong spelled range", "Radiators need 2 to 3 hours.", "Radiators need two to four hours.", []string{"quantity_changed:c:four hours"}},
		{"a sign after the amount", "It costs 32 euros a night and 5 dollars for food.", "It costs 32 € a night and 5$ for food.", nil},
		{"another currency", "It costs 32 euros a night.", "It costs 32 $ a night.", []string{"quantity_changed:c:32 $"}},
		{"a possessive day is no unit", "The till lost the data of one Sunday.", "The till lost one Sunday's data.", nil},
		{"rounded and said so", "The check takes 5.8 ms.", "The check takes about 6 ms.", nil},
		{"rounded in silence", "The check takes 5.8 ms.", "The check takes 6 ms.", []string{"quantity_changed:c:6 ms"}},
		{"rounded too far", "The check takes 5.2 ms.", "The check takes about 6 ms.", []string{"quantity_changed:c:6 ms"}},
		{"about added", "The trip costs 40 euros.", "The trip costs about 40 euros.", nil},
		{"about lost", "The trip costs about 40 euros.", "The trip costs 40 euros.", []string{"qualifier_changed:c:40 euros"}},
		{"a span between two times", "The site was down from 23:10 to 23:52.", "The site was down for 42 minutes.", nil},
		{"a wrong span", "The site was down from 23:10 to 23:52.", "The site was down for 52 minutes.", []string{"quantity_changed:c:52 minutes"}},
		{"thousands and millions", "Dana expects 95k. We raised $40M and copied 4.2 million rows.", "Dana expects 95,000. We raised 40 million dollars and copied 4,200,000 rows.", nil},
		{"another thousand", "Dana expects 95k.", "Dana expects 85k.", []string{"quantity_changed:c:85k"}},
		{"the writer's own count", "The export is slow. The import fails.", "Two things need work: the export is slow, and the import fails.", nil},
		{"a count the source has", "Three problems are open.", "Two problems are open.", []string{"quantity_changed:c:Two"}},
		{"a number inside a name", "Wait for tool-1.2 and package WP3.", "Wait for version 1.2 of the tool and work package 3.", nil},
		{"a unit another number cannot vouch for", "Library 5.0 is out. It is about 10% slower. Rolling back takes 5 minutes.", "Rolling back takes 5 hours.",
			[]string{"quantity_changed:c:5 hours"}},
		{"any outage", "We tell customers when an outage is longer than 30 minutes.", "We tell customers about any outage longer than 30 minutes.", nil},
		{"when they ran", "Both tests used one folder, and when they ran at once one deleted the other's files.", "Both tests used one folder, and one deleted the other's files.", nil},
	})
}

// A sum the text works out is a note with the arithmetic, so a wrong one
// stands out and a right one does not stop delivery.
func TestCheckDerivedAmounts(t *testing.T) {
	src := "The cake was 65 euros. For 30 people it is 90 euros."
	runPairs(t, protocol.ModeDraft, []pairCase{
		{"a difference", src, "For 30 people it is 90 euros, so you pay 25 euros more.", []string{"quantity_derived:c:25 euros"}},
		{"a wrong difference", src, "For 30 people it is 90 euros, so you pay 35 euros more.", []string{"quantity_changed:c:35 euros"}},
	})
	runPairs(t, protocol.ModeEdit, []pairCase{
		{"an edit works nothing out", "It costs 65 euros, then 90 euros.", "It costs 65 euros, then 25 euros.",
			[]string{"quantity_missing:s:90 euros", "quantity_changed:c:25 euros"}},
	})
	r := request(protocol.ModeDraft, src, "For 30 people it is 90 euros, so you pay 25 euros more.")
	if st := protocol.StatusOf(Check(r)); st != protocol.StatusClear {
		t.Errorf("status with a derived amount = %s, want clear", st)
	}
}

func TestCheckRepeatsOnce(t *testing.T) {
	r := request(protocol.ModeDraft, "The post is ready.", "The post is ready for Berlin. Visit Berlin and thank Berlin.")
	fs := Check(r)
	if got := summary(r, fs); !slices.Equal(got, []string{"name_added:c:Berlin"}) {
		t.Fatalf("a name used three times: Check = %q, want one review", got)
	}
	if want := "This name is not in the source. Keep it only if the source supports it. It appears 3 times."; fs[0].Hint != want {
		t.Errorf("hint = %q, want %q", fs[0].Hint, want)
	}
}

// Hosts fence a message so the user can copy it. Its facts need the same
// check, and code still counts as code.
func TestCheckFencedMessage(t *testing.T) {
	src := "Ask Lena to move the visit to Thursday at 14:00. The leak is under the sink."
	r := request(protocol.ModeDraft, src, "Here is the message:\n\n```\nHi Lena, could we move the visit to Friday at 14:00? The leak is under the sink.\n```\n")
	r.Format = protocol.FormatMarkdown
	if got := summary(r, Check(r)); !slices.Equal(got, []string{"time_changed:c:Friday"}) {
		t.Errorf("a wrong day inside a fence: Check = %q, want time_changed on Friday", got)
	}
	r.Candidate = "Run this:\n\n```sh\ngo test ./... && echo done with every single check in the whole list. Yes.\n```\n"
	if got := summary(r, Check(r)); len(got) != 1 || got[0][:10] != "code_added" {
		t.Errorf("a fenced command: Check = %q, want code_added", got)
	}
}

func TestCheckSourceText(t *testing.T) {
	r := request(protocol.ModeEdit, "Some tests failed. The lift works.", "All tests failed. The lift works.")
	fs := Check(r)
	protocol.Quote(fs, r.Source, r.Candidate)
	if len(fs) != 1 || fs[0].Text != "All tests failed." || fs[0].SourceText != "Some tests failed." {
		t.Fatalf("Check = %+v, want one finding that quotes both sentences", fs)
	}
	if want := "The environment or extent changed. Added: all. Missing: some."; fs[0].Hint != want {
		t.Errorf("hint = %q, want %q", fs[0].Hint, want)
	}
}

// The reader's message settles what they asked and which names they know.
func TestCheckReader(t *testing.T) {
	cases := []struct {
		name, ask, src, cand string
		want                 []string
	}{
		{"answered", "Is the test fixed?", "The test is fixed. The cause was a shared folder.", "Yes, the test is fixed. The cause was a shared folder.", nil},
		{"answered in its own words", "Did the migration finish?", "Migration: all but one step done.", "The migration is all but one step done.", nil},
		{"not answered first", "So, can I merge?", "Two tests shared a folder. The fix is in, merge after a rebase.", "Two tests shared a folder. The fix is in, merge after a rebase.",
			[]string{"answer_late:c:Two tests shared a folder."}},
		{"not a yes-or-no question", "Why did it fail?", "Two tests shared a folder.", "Two tests shared a folder.", nil},
		{"a greeting is not the first sentence", "Is it ready?", "It is ready.", "Hi Sam, it is ready.", []string{"recipient_changed:c:Sam"}},
		{"an inside name", "Why is it slow?", "The T-REX wrapper retries tests, seen on pod-7.", "The T-REX wrapper retries tests, seen on pod-7.",
			[]string{"name_unknown:c:T-REX"}},
		{"a name the reader used", "Is T-REX slow?", "T-REX is slow.", "Yes, T-REX is slow.", nil},
		{"a name explained", "Why is it slow?", "T-REX retries failed tests.", "T-REX (the tool that retries failed tests) is slow.", nil},
		{"a day from the question", "Is the pool open for my lesson on Tuesday?", "We open Tuesday if the test passes. The small pool stays closed until 10 January.",
			"Not yet. The pool may stay closed for your Tuesday lesson.", nil},
		{"a date from the question", "What should I change for next week?", "Homework 4 is too long.", "Shorten homework 4 before next week.", nil},
		{"a number from the question", "Can you feed 30 people?", "We can, with a third layer.", "Yes, we can feed 30 people with a third layer.", nil},
		{"a condition from the question", "Is the trip on if it rains?", "The trip goes ahead. Rain: we go anyway.", "Yes, the trip goes ahead if it rains.", nil},
	}
	for _, c := range cases {
		r := request(protocol.ModeDraft, c.src, c.cand)
		r.Ask = c.ask
		if got := summary(r, Check(r)); !slices.Equal(got, c.want) {
			t.Errorf("%s: ask %q, candidate %q: Check = %q, want %q", c.name, c.ask, c.cand, got, c.want)
		}
	}
	r := request(protocol.ModeDraft, "T-REX retries tests on pod-7.", "T-REX retries tests on pod-7. T-Rex is slow.")
	r.Ask = "Why is it slow?"
	want := "The reader never used these names: T-REX, pod-7. Say what each one is in plain words, or leave it out unless they will look it up."
	if fs := Check(r); len(fs) != 1 || fs[0].Hint != want {
		t.Errorf("Check = %+v, want one note with the hint %q", fs, want)
	}
}
