package main

import (
	"testing"

	"github.com/ALIBRAGIMOV/unslop/internal/protocol"
)

func TestParseStreamCountsOnlyRealResults(t *testing.T) {
	stream := []byte(`{"type":"assistant","message":{"content":[{"type":"tool_use","input":{"command":"unslop check < f.json"}}]}}
{"type":"user","message":{"content":[{"type":"tool_result","content":"A quote after an opening brace in this command can't be checked"}]}}
not json
{"type":"result","result":"  Final answer.  "}
`)
	answer, ran := parseStream(stream)
	if answer != "Final answer." || ran {
		t.Errorf("parseStream = %q, %v; want the answer and no successful run", answer, ran)
	}
	stream = append(stream, []byte(`{"type":"user","message":{"content":[{"type":"tool_result","content":"{\"version\":2,\"status\":\"clear\"}"}]}}`+"\n")...)
	if _, ran := parseStream(stream); !ran {
		t.Error("parseStream missed a tool result that holds an unslop response")
	}
}

func TestScore(t *testing.T) {
	keep := task{id: "keep", mode: protocol.ModeEdit, channel: protocol.ChannelMessage, facts: "Could you review this by Friday?", verbatim: "Could you review this by Friday?"}
	cases := []struct {
		answer   string
		t        task
		status   protocol.Status
		preamble bool
		verbatim string
	}{
		{"Could you review this by Friday?", keep, protocol.StatusClear, false, "yes"},
		{"\"Could you review this by Friday?\"", keep, protocol.StatusClear, false, "yes"},
		{"Could you review it by Monday?", keep, protocol.StatusReview, false, "no"},
		{"Here's the message: Could you review this by Friday?", keep, protocol.StatusClear, true, "no"},
		{"Check came back clear. Could you review this by Friday?", keep, protocol.StatusClear, true, "no"},
	}
	for _, c := range cases {
		o := outcome{answer: c.answer}
		score(&o, c.t)
		if o.status != c.status || o.preamble != c.preamble || o.verbatim != c.verbatim {
			t.Errorf("score(%q) = %s preamble %v verbatim %q; want %s %v %q", c.answer, o.status, o.preamble, o.verbatim, c.status, c.preamble, c.verbatim)
		}
	}
	empty := outcome{}
	score(&empty, keep)
	if empty.status != protocol.StatusError || empty.err == nil {
		t.Errorf("score of no answer = %s %v, want an error", empty.status, empty.err)
	}
}

func TestEveryTaskIsValid(t *testing.T) {
	for _, tk := range tasks() {
		r := protocol.Request{Mode: tk.mode, Channel: tk.channel, Format: protocol.FormatPlain, Source: tk.facts, Candidate: tk.facts}
		if tk.prompt == "" || tk.facts == "" {
			t.Errorf("task %s has no prompt or facts", tk.id)
		}
		o := outcome{answer: tk.facts}
		score(&o, tk)
		if o.status != protocol.StatusClear {
			t.Errorf("task %s: its own facts are not clear against themselves (%v); fix the task", tk.id, r)
		}
	}
}
