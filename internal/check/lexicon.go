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
	// softStems are stem() forms of other words that leave a claim open. They
	// answer a hedge the source has: "is estimated" and "my estimate".
	softStems = " estimat guess think believ suspect unsur uncertain unclear unknown probabl possibl chanc potential" +
		" potentially risk assum tend expect look want wish hop "
	// hedgeVerbs are the hedge words that are also nouns: "the plan".
	hedgeVerbs = " expect expects plan plans aim aims hope hopes estimate "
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
	// answerWords answer a yes-or-no question, or say why there is no answer.
	answerWords = " yes no yeah yep nope not almost nearly mostly partly partially depends unknown wait go "
	// questionWords open a question that asks for more than yes or no.
	questionWords = " what which who whom whose when where why how "
	// knownShorthand is common in any workplace, so a reader needs no help.
	knownShorthand = " cve dns tls ssl ram cpu gpu vpn usb wifi kpi roi hr qa ceo cto vat gdpr eur usd gbp utc gmt q1 q2 q3 q4 mb gb tb kb ms "
	// personalVerbs take a person as their subject, and peopleWords are the
	// subjects of such verbs that name nobody.
	personalVerbs = " said says told asked asks thinks wants joined expects signed wrote emailed called replied agreed" +
		" approved confirmed suggested recommended promised prefers believes knows likes hopes offered accepted declined scored "
	peopleWords = " everyone everybody someone somebody nobody people customers users clients students readers support" +
		" management legal finance sales marketing engineering product team staff "
	// letteredWords are everyday words that take a letter: "option A".
	letteredWords = " option plan part section appendix exhibit vitamin series class grade type team group point figure table "
	// doing are the negations of an action, unlike "isn't" and "can't".
	doing = " don't didn't doesn't haven't hasn't hadn't "
	// commonVerbs are too frequent to show that two sentences share a matter.
	commonVerbs = " say tell do get mak go know see want need think hav tak com giv find us work look us "
	// openWords say that something is not known or not settled.
	openWords = " unknown unclear undecided unsure "
	// negativeStems are stem() forms of words that deny or withhold.
	negativeStems = " fail lack miss absent prevent avoid stop block refus reject forbid forbidden exclud except wrong" +
		" fals wrongly falsely pend await cancel hardly barely neither neith "
	// strongNouns are strong words that are also nouns: "each claim".
	strongNouns    = " claim claims promise promises demand demands guarantee guarantees "
	qualifierWords = " only approximately roughly nearly almost partly partially mostly largely mainly fully" +
		" completely entirely initially temporarily "
	envWords = " staging production prod dev development local canary preview sandbox "
	// everydayEnvs name an environment only beside a machine word or "in".
	everydayEnvs = " development local preview "
	machines     = " environment env server servers build builds machine machines cluster database setup "
	metricWords  = " median mean average avg max maximum min minimum peak "
	// restrictions settle how far a claim reaches, one way or the other.
	restrictions    = " only just solely alone exclusively except unless also both well too "
	limitStems      = " limit cap ceiling "
	centreWords     = " median mean average avg "
	quantifierWords = " all every each some most many few several "
	otherPronouns   = " we we're we've we'd we'll they they're they've they'd he she he's she's "
	subjectNouns    = " team colleagues colleague everyone someone others nobody "
	recipientPreps  = " to cc hi hello hey dear "
	greetings       = " hi hello hey dear "
	// sendingStems are stem() forms of verbs whose "to" names a recipient.
	sendingStems = " send giv forward write email mail messag tell hand deliver ask talk speak reply address say" +
		" show report introduc assign pass thank writ post offer ship return "
	auxiliaries = " is are was were be do does did can will has have had should would could may might must "
	determiners = " the a an this that these those my our your his her its their any of each every no all some other own "
	// backWords open a sentence that goes on about the one before.
	backWords = " it its they their this that these those he she his her both "
	// nounPreps after "not" or "instead" mean the negation is about a noun:
	// "not for text", "instead of the goal".
	nounPreps   = " of than for in on at by with to from about as "
	clauseWords = " and but or so because while although though which who "
	// onceBefore and onceAfter stand next to an "once" that counts.
	onceBefore = " at only than just more i you we they he she was is were had have has been did not "
	onceAfter  = " a an per in at for on of or and every again more when "
	// senses gives cue words of one sense one name.
	senses = " every=all each=all when=if whenever=if once=if provided=if assuming=if largely=mostly mainly=mostly" +
		" partially=partly completely=fully entirely=fully roughly=approximately nearly=approximately almost=approximately" +
		" max=maximum min=minimum avg=average mean=average p50=median "
	// cueWords never count as content for alignment.
	cueWords  = conditionWords + qualifierWords
	timeWords = " january february march april may june july august september october november december" +
		" monday tuesday wednesday thursday friday saturday sunday today tomorrow yesterday tonight morning" +
		" afternoon evening week weeks month months year years quarter next last eod eow "
	stopWords = " a an the this that these those i me my mine we us our ours you your yours he him his she" +
		" her it its they them their i'm i've i'd i'll you're it's that's there's here's am is are was were be" +
		" been being have has had do does did will would shall can could may might must should to of in on at" +
		" by for with from into onto about as than over under up out off and or but so yet nor just also very" +
		" one ones any ever against really then there here please now still even too while which who whom what because together again "
	// claimAdverbs may sit between a subject and its verb. "would" is not
	// one: "I would run a longer test" is advice, not a claim of work done.
	claimAdverbs = " also just personally then mostly mainly actually originally initially later recently already" +
		" successfully single-handedly quickly really have had 've 'd did was were will can could "
	// offers are how a writer proposes future work: "I'll fix it", "shall I".
	offers = " i'll will shall would can could should may might "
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
	// outlineStems are stem() forms of nouns a writer counts to structure a
	// text: "two things", "three reasons".
	outlineStems = " thing part half halv reason way point caus gap step problem question idea kind side option chang" +
		" fix risk task example rule lesson goal choice issue job piece note topic action concern "
	quantityQualifiers = " about=about approximately=about approx=about around=about roughly=about circa=about" +
		" nearly=almost almost=almost over=more above=more under=less below=less from=from to=to by=by" +
		" only=only exactly=exactly "
	pairQualifiers = " up_to=most at_least=least at_most=most more_than=more less_than=less fewer_than=less "
)

// commonNames are written in capitals and name nothing a reader would check.
const commonNames = " ai api apis ok pdf url urls id ids faq cv pr prs ci ui tv pc csv json html sql http https cli internet web english "

func inSet(set, w string) bool {
	return entry(set, w, ' ') >= 0
}

// entry returns where w ends in a list whose entries start after a space and
// end before stop, or -1. It looks for w itself, because a search for the
// space in front of it would halt at every entry of the list.
func entry(list, w string, stop byte) int {
	if w == "" {
		return -1
	}
	for at := 1; at < len(list); {
		i := strings.Index(list[at:], w)
		if i < 0 {
			return -1
		}
		start, end := at+i, at+i+len(w)
		if list[start-1] == ' ' && end < len(list) && list[end] == stop {
			return end
		}
		at = start + 1
	}
	return -1
}

// lookup returns the value of key in a " key=value " list.
func lookup(list, key string) (string, bool) {
	end := entry(list, key, '=')
	if end < 0 {
		return "", false
	}
	value, _, _ := strings.Cut(list[end+1:], " ")
	return value, true
}

// normWord lower-cases a token, straightens its apostrophes and drops a
// possessive 's.
func normWord(tok string) string {
	if !strings.ContainsFunc(tok, func(r rune) bool { return r < 'a' || r > 'z' }) {
		return tok
	}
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
	case w == "used" || w == "using":
		return "use"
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

// meanSubjects come before the verb "mean".
const meanSubjects = " i you we they it that this what which who do does did don't doesn't didn't to would could should can may might will "

// isMetric reports scope words that name a measurement, such as p95.
func isMetric(w string) bool {
	if inSet(metricWords, w) {
		return true
	}
	if len(w) < 3 || w[0] != 'p' || !isDigit(w[1]) {
		return false // "p95", but not the pump "P-3"
	}
	_, err := strconv.Atoi(w[1:])
	return err == nil
}
