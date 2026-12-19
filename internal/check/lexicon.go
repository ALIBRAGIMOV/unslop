package check

import (
	"strconv"
	"strings"
)

// Word lists are space-delimited constants: a lookup is one substring
// search, and nothing is mutable at package level. Every entry is lower
// case with a straight apostrophe, as normWord produces.
const (
	negators = " not no never none nobody nothing neither nor without cannot can't don't didn't doesn't" +
		" won't isn't aren't wasn't weren't haven't hasn't hadn't shouldn't wouldn't couldn't mustn't needn't "
	conditionWords = " if unless when whenever once until provided assuming after before "
	hedgeWords     = " may might could possibly probably likely perhaps maybe expect expects expected expecting" +
		" plan plans planned planning aim aims aiming hope hopes should would estimate estimated tentatively" +
		" apparently reportedly allegedly presumably supposedly seemingly "
	// evidenceStems are stem() forms of verbs that mark a claim as inferred:
	// "the data suggests". evidential says when they do.
	evidenceStems = " suggest indicat seem appear imply "
	// proposers come before the same verbs when a person is proposing:
	// "I suggest", "please indicate", "to suggest".
	proposers = " i we you they he she i'd we'd you'd they'd he'd she'd please to let's "
	// strongStems are stem() forms of words that raise a claim's strength:
	// proof, certainty, emphasis, and reporting verbs that judge the speaker.
	strongStems = " prov guarante guarant definitely certainly undoubtedly conclusively significantly dramatically" +
		" drastically massively hugely vastly warn claim admit insist conced alleg boast complain threaten vow" +
		" deny demand promis "
	qualifierWords = " only approximately roughly nearly almost partly partially mostly largely mainly fully" +
		" completely entirely initially temporarily "
	envWords        = " staging production prod dev development local canary preview sandbox "
	metricWords     = " median mean average avg max maximum min minimum peak "
	quantifierWords = " all every each some most many few several "
	otherPronouns   = " we we're we've we'd we'll they they're they've they'd he she he's she's "
	subjectNouns    = " team colleagues colleague everyone someone others nobody "
	recipientPreps  = " to cc hi hello hey dear "
	timeWords       = " january february march april may june july august september october november december" +
		" monday tuesday wednesday thursday friday saturday sunday today tomorrow yesterday tonight morning" +
		" afternoon evening week weeks month months year years quarter next last eod eow "
	stopWords = " a an the this that these those i me my mine we us our ours you your yours he him his she" +
		" her it its they them their i'm i've i'd i'll you're it's that's there's here's am is are was were be" +
		" been being have has had do does did will would shall can could may might must should to of in on at" +
		" by for with from into onto about as than over under up out off and or but so yet nor just also very" +
		" really then there here please now still even too while which who whom what because "
	// claimAdverbs may sit between a subject and its verb. "would" is not
	// one: "I would run a longer test" is advice, not a claim of work done.
	claimAdverbs = " also just personally then mostly mainly actually originally initially later recently already" +
		" successfully single-handedly quickly really have had 've 'd did was were will can could "
	// ownershipStems are stem() forms of verbs that claim who did the work.
	ownershipStems = " build creat design lead launch ship writ implement develop deliver own architect manag" +
		" reduc improv increas deploy migrat fix driv spearhead scal optimiz optimis grow run maintain" +
		" introduc cut releas rewrit refactor automat help establish invent start overse" +
		" coordinat mentor co-writ organiz organis "
	// irregular maps a form to the word stem() should reduce. "author" is
	// filed under "write", and "contribute" and "assist" under "help": to a
	// reader they are the same act.
	irregular = " built=build wrote=write written=write author=write authors=write authored=write authoring=write led=lead ran=run drove=drive driven=drive grew=grow" +
		" contribute=help contributes=help contributed=help contributing=help assist=help assists=help assisted=help assisting=help" +
		" grown=grow made=make took=take taken=take won=win began=begin begun=begin did=do done=do saw=see" +
		" seen=see went=go gone=go fell=fall fallen=fall rose=rise risen=rise sent=send spent=spend found=find" +
		" got=get gotten=get gave=give given=give kept=keep left=leave lost=lose met=meet paid=pay said=say" +
		" sold=sell spoke=speak spoken=speak taught=teach thought=think told=tell understood=understand" +
		" chose=choose chosen=choose broke=break broken=break brought=bring bought=buy caught=catch held=hold" +
		" meant=mean proven=prove rewrote=rewrite rewritten=rewrite co-wrote=co-write oversaw=oversee overseen=oversee "
	numberWords = " zero=0 two=2 three=3 four=4 five=5 six=6 seven=7 eight=8 nine=9 ten=10 eleven=11 twelve=12" +
		" thirteen=13 fourteen=14 fifteen=15 sixteen=16 seventeen=17 eighteen=18 nineteen=19 twenty=20" +
		" thirty=30 forty=40 fifty=50 sixty=60 seventy=70 eighty=80 ninety=90 dozen=12 "
	quantityQualifiers = " about=about approximately=about approx=about around=about roughly=about circa=about" +
		" nearly=almost almost=almost over=more above=more under=less below=less from=from to=to by=by" +
		" only=only exactly=exactly "
	pairQualifiers = " up_to=most at_least=least at_most=most more_than=more less_than=less fewer_than=less "
)

func inSet(set, w string) bool {
	return w != "" && strings.Contains(set, " "+w+" ")
}

// lookup returns the value of key in a " key=value " list.
func lookup(list, key string) (string, bool) {
	if key == "" {
		return "", false
	}
	_, rest, ok := strings.Cut(list, " "+key+"=")
	if !ok {
		return "", false
	}
	value, _, _ := strings.Cut(rest, " ")
	return value, true
}

// normWord lower-cases a token, straightens its apostrophes and drops a
// possessive 's.
func normWord(tok string) string {
	w := strings.ToLower(strings.ReplaceAll(tok, "’", "'"))
	return strings.TrimSuffix(w, "'s")
}

// numberWord returns the value of a spelled-out number such as "twelve",
// "dozen" or "twenty-five".
func numberWord(w string) (int, bool) {
	if v, ok := lookup(numberWords, w); ok {
		n, err := strconv.Atoi(v)
		return n, err == nil
	}
	tens, units, ok := strings.Cut(w, "-")
	if !ok {
		return 0, false
	}
	t, okT := numberWord(tens)
	u, okU := numberWord(units)
	if !okT || !okU || t < 20 || t%10 != 0 || u >= 10 {
		return 0, false
	}
	return t + u, true
}

// stem reduces a word so inflections compare equal: "shipped", "shipping"
// and "ships" all become "ship", and "built" becomes "build".
func stem(w string) string {
	if base, ok := lookup(irregular, w); ok {
		w = base
	}
	switch {
	case len(w) > 4 && strings.HasSuffix(w, "ies"):
		w = w[:len(w)-3] + "y"
	case strings.HasSuffix(w, "sses"):
		w = w[:len(w)-2]
	case len(w) > 3 && strings.HasSuffix(w, "s") && !strings.HasSuffix(w, "ss") &&
		!strings.HasSuffix(w, "us") && !strings.HasSuffix(w, "is"):
		w = w[:len(w)-1]
	}
	switch {
	case len(w) > 4 && strings.HasSuffix(w, "ied"):
		w = w[:len(w)-3] + "y"
	case len(w) > 4 && strings.HasSuffix(w, "ed"):
		w = undouble(w[:len(w)-2])
	case len(w) > 5 && strings.HasSuffix(w, "ing"):
		w = undouble(w[:len(w)-3])
	}
	if len(w) > 3 && strings.HasSuffix(w, "e") {
		w = w[:len(w)-1]
	}
	return w
}

// undouble drops one of a doubled final consonant, as in "shipp".
func undouble(w string) string {
	n := len(w)
	if n >= 2 && w[n-1] == w[n-2] && !strings.ContainsRune("aeiouylsz", rune(w[n-1])) {
		return w[:n-1]
	}
	return w
}

// isMetric reports scope words that name a measurement, such as p95.
// meanSubjects come before the verb "mean".
const meanSubjects = " i you we they it that this what which who do does did don't doesn't didn't to would could should can may might will "

func isMetric(w string) bool {
	if inSet(metricWords, w) {
		return true
	}
	if len(w) < 3 || w[0] != 'p' {
		return false
	}
	_, err := strconv.Atoi(w[1:])
	return err == nil
}
