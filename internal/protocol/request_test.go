package protocol

import (
	"encoding/json/jsontext"
	"strings"
	"testing"
)

const validCheck = `{"version":2,"mode":"edit","channel":"message","format":"plain","source":"I use Go.","candidate":"I use Go."}`

func TestDecodeAcceptsValidRequests(t *testing.T) {
	cases := map[string]struct {
		in string
		op Op
	}{
		"check":    {validCheck, OpCheck},
		"locks":    {`{"version":2,"mode":"draft","channel":"interview","format":"markdown","source":"I use Go and C++.","candidate":"x","keep":["C++"],"terms":["Go"],"exclude":["Rust"],"max_words":5}`, OpCheck},
		"ask":      {`{"version":2,"mode":"draft","channel":"message","format":"plain","source":"It is ready.","ask":"Is it ready?","candidate":"Yes, it is ready."}`, OpCheck},
		"brief":    {`{"version":2,"mode":"summary","channel":"linkedin","format":"plain","source":"Notes."}`, OpBrief},
		"preview":  {`{"version":2,"mode":"clean","channel":"message","format":"plain","source":"a\u200bb","footer":"Sent from my phone"}`, OpPreview},
		"apply":    {`{"version":2,"mode":"clean","channel":"message","format":"plain","source":"a\u200bb","edits":[{"start":1,"end":4,"before":"\u200b","after":""}]}`, OpApply},
		"replay":   {`{"version":2,"mode":"clean","channel":"message","format":"plain","source":"ab","candidate":"ab","edits":[]}`, OpCheck},
		"template": {`{"version":2,"mode":"edit","channel":"technical","format":"plain","source":"x"}`, OpTemplate},
	}
	for name, c := range cases {
		if _, err := Decode([]byte(c.in), c.op); err != nil {
			t.Errorf("%s: Decode = %v, want nil", name, err)
		}
	}
}

func TestDecodeFields(t *testing.T) {
	r, err := Decode([]byte(`{"version":2,"mode":"clean","channel":"technical","format":"markdown","source":"a\u200bb\nEnd","edits":[{"start":1,"end":4,"before":"\u200b","after":" "}],"footer":"End","max_words":9,"keep":["a"]}`), OpApply)
	if err != nil {
		t.Fatal(err)
	}
	want := Request{Mode: ModeClean, Channel: ChannelTechnical, Format: FormatMarkdown, Source: "a\u200bb\nEnd",
		Edits: []Edit{{1, 4, "\u200b", " "}}, Footer: "End", MaxWords: 9, Keep: []string{"a"}}
	if r.Mode != want.Mode || r.Channel != want.Channel || r.Format != want.Format || r.Source != want.Source ||
		len(r.Edits) != 1 || r.Edits[0] != want.Edits[0] || r.Footer != want.Footer || r.MaxWords != want.MaxWords || r.Keep[0] != "a" {
		t.Errorf("Decode = %+v, want %+v", r, want)
	}
}

func TestDecodeAsk(t *testing.T) {
	r, err := Decode([]byte(`{"version":2,"mode":"draft","channel":"message","format":"plain","source":"It is ready.","ask":"Is it ready?","candidate":"Yes."}`), OpCheck)
	if err != nil || r.Ask != "Is it ready?" {
		t.Errorf("Decode = ask %q, error %v, want the reader's question", r.Ask, err)
	}
}

func TestDecodeRejects(t *testing.T) {
	base := `"version":2,"mode":"edit","channel":"message","format":"plain","source":"I use Go."`
	cases := map[string]struct {
		in   string
		op   Op
		want string
	}{
		"duplicate key":      {`{` + base + `,"candidate":"x","keep":["Go"],"keep":[]}`, OpCheck, `duplicate field "/keep"`},
		"case alias":         {`{"version":2,"mode":"edit","channel":"message","format":"plain","Source":"x","candidate":"x"}`, OpCheck, "case alias of \"source\""},
		"unknown field":      {`{` + base + `,"candidate":"x","tone":"warm"}`, OpCheck, `unknown field "/tone"`},
		"trailing value":     {`{` + base + `,"candidate":"x"} {}`, OpCheck, "after the JSON value"},
		"null":               {`{` + base + `,"candidate":null}`, OpCheck, "is null"},
		"null in array":      {`{` + base + `,"candidate":"x","keep":[null]}`, OpCheck, "is null"},
		"lone surrogate":     {`{` + base + `,"candidate":"\ud800"}`, OpCheck, "malformed JSON"},
		"invalid utf-8":      {"{" + base + ",\"candidate\":\"\xff\"}", OpCheck, "not valid UTF-8"},
		"string version":     {`{"version":"2","mode":"edit","channel":"message","format":"plain","source":"x","candidate":"x"}`, OpCheck, "wrong type"},
		"fraction":           {`{` + base + `,"candidate":"x","max_words":2.5}`, OpCheck, "integer"},
		"overflow":           {`{` + base + `,"candidate":"x","max_words":99999999999999999999}`, OpCheck, "integer"},
		"too deep":           {`{` + base + `,"candidate":"x","keep":[[["x"]]]}`, OpCheck, "nesting"},
		"not an object":      {`[1]`, OpCheck, "wrong type"},
		"old version":        {`{"version":1,"mode":"edit","channel":"message","format":"plain","source":"x","candidate":"x"}`, OpCheck, "version 1 is not supported"},
		"no version":         {`{"mode":"edit","channel":"message","format":"plain","source":"x","candidate":"x"}`, OpCheck, "\"version\" is required"},
		"bad mode":           {`{"version":2,"mode":"rewrite","channel":"message","format":"plain","source":"x","candidate":"x"}`, OpCheck, "\"mode\""},
		"bad channel":        {`{"version":2,"mode":"edit","channel":"email","format":"plain","source":"x","candidate":"x"}`, OpCheck, "\"channel\""},
		"bad format":         {`{"version":2,"mode":"edit","channel":"message","format":"html","source":"x","candidate":"x"}`, OpCheck, "\"format\""},
		"no source":          {`{"version":2,"mode":"edit","channel":"message","format":"plain","candidate":"x"}`, OpCheck, "\"source\" is required"},
		"blank source":       {`{"version":2,"mode":"edit","channel":"message","format":"plain","source":" \n","candidate":"x"}`, OpCheck, "\"source\" is blank"},
		"blank candidate":    {`{` + base + `,"candidate":"  "}`, OpCheck, "\"candidate\" is blank"},
		"no candidate":       {`{` + base + `}`, OpCheck, "required by check"},
		"blank ask":          {`{` + base + `,"candidate":"x","ask":" "}`, OpCheck, "\"ask\" is blank"},
		"ask in clean mode":  {`{"version":2,"mode":"clean","channel":"message","format":"plain","source":"x","ask":"y"}`, OpPreview, "\"ask\" is not accepted in mode clean"},
		"brief candidate":    {`{` + base + `,"candidate":"x"}`, OpBrief, "only accepted by check"},
		"edits outside":      {`{` + base + `,"candidate":"x","edits":[]}`, OpCheck, "only accepted in mode clean"},
		"footer outside":     {`{` + base + `,"candidate":"x","footer":"End"}`, OpCheck, "only accepted in mode clean"},
		"preview edits":      {`{"version":2,"mode":"clean","channel":"message","format":"plain","source":"x","edits":[]}`, OpPreview, "only accepted by check and clean --apply"},
		"brief edits":        {`{"version":2,"mode":"clean","channel":"message","format":"plain","source":"x","edits":[]}`, OpBrief, "only accepted by check and clean --apply"},
		"apply no edits":     {`{"version":2,"mode":"clean","channel":"message","format":"plain","source":"x"}`, OpApply, "\"edits\" is required"},
		"replay no edits":    {`{"version":2,"mode":"clean","channel":"message","format":"plain","source":"x","candidate":"x"}`, OpCheck, "\"edits\" is required"},
		"template no edits":  {`{"version":2,"mode":"clean","channel":"message","format":"plain","source":"x"}`, OpTemplate, "\"edits\" is required"},
		"preview not clean":  {`{` + base + `}`, OpPreview, "requires mode clean"},
		"apply not clean":    {`{` + base + `}`, OpApply, "requires mode clean"},
		"edit field missing": {`{"version":2,"mode":"clean","channel":"message","format":"plain","source":"x","edits":[{"start":0,"end":1,"before":"x"}]}`, OpApply, "needs start, end, before and after"},
		"edit unknown field": {`{"version":2,"mode":"clean","channel":"message","format":"plain","source":"x","edits":[{"start":0,"end":1,"before":"x","after":"","why":1}]}`, OpApply, "unknown field"},
		"max words zero":     {`{` + base + `,"candidate":"x","max_words":0}`, OpCheck, "max_words"},
		"max words high":     {`{` + base + `,"candidate":"x","max_words":65537}`, OpCheck, "max_words"},
		"keep absent":        {`{` + base + `,"candidate":"x","keep":["Rust"]}`, OpCheck, "keep[0] does not occur"},
		"term inside word":   {`{"version":2,"mode":"edit","channel":"message","format":"plain","source":"I use Google.","candidate":"x","terms":["Go"]}`, OpCheck, "terms[0] does not occur"},
		"blank lock":         {`{` + base + `,"candidate":"x","exclude":[" "]}`, OpCheck, "exclude[0] is blank"},
		"conflict keep":      {`{` + base + `,"candidate":"x","keep":["Go"],"exclude":["go"]}`, OpCheck, "exclude[0] conflicts with keep[0]"},
		"conflict term":      {`{` + base + `,"candidate":"x","terms":["Go"],"exclude":["GO"]}`, OpCheck, "exclude[0] conflicts with terms[0]"},
		"footer two lines":   {`{"version":2,"mode":"clean","channel":"message","format":"plain","source":"x","footer":"a\nb"}`, OpPreview, "single line"},
		"footer blank":       {`{"version":2,"mode":"clean","channel":"message","format":"plain","source":"x","footer":" "}`, OpPreview, "\"footer\" is blank"},
	}
	for name, c := range cases {
		_, err := Decode([]byte(c.in), c.op)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: Decode error = %v, want it to mention %q", name, err, c.want)
		}
	}
}

func TestDecodeLimits(t *testing.T) {
	big := strings.Repeat("a", MaxField+1)
	cases := map[string]string{
		"source too long":   `{"version":2,"mode":"edit","channel":"message","format":"plain","source":"` + big + `","candidate":"x"}`,
		"ask too long":      `{"version":2,"mode":"edit","channel":"message","format":"plain","source":"a","candidate":"a","ask":"` + big + `"}`,
		"too many locks":    `{"version":2,"mode":"edit","channel":"message","format":"plain","source":"a","candidate":"a","exclude":[` + strings.TrimSuffix(strings.Repeat(`"z",`, MaxConstraints+1), ",") + `]}`,
		"lock too long":     `{"version":2,"mode":"edit","channel":"message","format":"plain","source":"a","candidate":"a","exclude":["` + strings.Repeat("z", MaxConstraint+1) + `"]}`,
		"footer too long":   `{"version":2,"mode":"clean","channel":"message","format":"plain","source":"a","footer":"` + strings.Repeat("z", MaxConstraint+1) + `"}`,
		"request too large": `{"version":2,"mode":"edit","channel":"message","format":"plain","source":"a","candidate":"` + strings.Repeat("a", MaxInput) + `"}`,
	}
	for name, in := range cases {
		op := OpCheck
		if strings.Contains(in, "footer") {
			op = OpPreview
		}
		if _, err := Decode([]byte(in), op); err == nil {
			t.Errorf("%s: Decode = nil, want an error", name)
		}
	}
	tooMany := `{"version":2,"mode":"clean","channel":"message","format":"plain","source":"a","edits":[` +
		strings.TrimSuffix(strings.Repeat(`{"start":0,"end":1,"before":"a","after":""},`, MaxEdits+1), ",") + `]}`
	if _, err := Decode([]byte(tooMany), OpApply); err == nil || !strings.Contains(err.Error(), "more than 64 edits") {
		t.Errorf("65 edits: Decode error = %v, want the edit limit", err)
	}
}

func TestErrorsNeverContainUserText(t *testing.T) {
	secret := "Kestrel98765"
	inputs := []string{
		`{"version":2,"mode":"edit","channel":"message","format":"plain","source":"` + secret + `","candidate":"x","keep":["` + secret + `x"]}`,
		`{"version":2,"mode":"edit","channel":"message","format":"plain","source":"` + secret + ` \ud800","candidate":"x"}`,
		`{"version":2,"mode":"clean","channel":"message","format":"plain","source":"x","ask":"` + secret + `"}`,
		`{"version":2,"mode":"edit","channel":"message","format":"plain","source":3,"candidate":"` + secret + `"}`,
		`{"version":2,"mode":"edit","channel":"` + secret + `","format":"plain","source":"x","candidate":"x"}`,
		`{"version":2,"mode":"edit","channel":"message","format":"plain","source":"x","candidate":"x"}` + secret,
	}
	for _, in := range inputs {
		if _, err := Decode([]byte(in), OpCheck); err == nil || strings.Contains(err.Error(), secret) {
			t.Errorf("Decode error = %v, want an error without the caller's text", err)
		}
	}
}

func TestWithCandidate(t *testing.T) {
	r, err := Decode([]byte(`{"version":2,"mode":"edit","channel":"message","format":"plain","source":"x"}`), OpTemplate)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := r.WithCandidate("y"); err != nil || got.Candidate != "y" {
		t.Errorf("WithCandidate(y) = %q, %v; want y, nil", got.Candidate, err)
	}
	if _, err := r.WithCandidate(" "); err == nil {
		t.Error("WithCandidate(blank) = nil error, want an error")
	}
}

func FuzzDecode(f *testing.F) {
	f.Add([]byte(validCheck))
	f.Add([]byte(`{"version":2,"mode":"clean","channel":"message","format":"plain","source":"a\u200bb","edits":[{"start":1,"end":4,"before":"\u200b","after":""}]}`))
	f.Add([]byte(`{"version":2,"mode":"edit","channel":"message","format":"plain","source":"x","candidate":"x","keep":["x"],"keep":[]}`))
	f.Add([]byte(`{"a":[[[[[[1]]]]]]}`))
	f.Fuzz(func(t *testing.T, data []byte) {
		r, err := Decode(data, OpCheck)
		if err != nil {
			return
		}
		if !jsontext.Value(data).IsValid() {
			t.Fatalf("Decode accepted invalid JSON %q", data)
		}
		if strings.TrimSpace(r.Source) == "" || strings.TrimSpace(r.Candidate) == "" {
			t.Fatalf("Decode accepted a blank field: %+v", r)
		}
		if _, err := Decode(data, OpCheck); err != nil {
			t.Fatalf("second Decode = %v, want the same success", err)
		}
	})
}
