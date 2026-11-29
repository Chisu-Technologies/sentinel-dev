package cli

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"unicode/utf8"
)

// What a coding agent's program keeps in view of one tool answer has a size.
// Past it, the program saves the answer to a file and shows the first lines:
// "Output too large (58.9KB). Full output saved to: ... Preview (first 2KB)".
// A subagent that has only the two session tools cannot read that file. These
// tests hold every answer of the two tools under a size that stays in view.
const answerInView = 30000

// longSession plays the mailbox of a session whose instructions, and one of
// whose tool answers, are long.
type longSession struct {
	*httptest.Server
	mu           sync.Mutex
	opens        int
	instructions string
	content      string
}

func newLongSession(t *testing.T) *longSession {
	t.Helper()
	line := "A rule of the session on a line of its own, with an accent: verificación.\n"
	s := &longSession{
		instructions: "# Instructions\n" + strings.Repeat(line, 620),
		content:      "lines 1-900 of 'docs/agents/README.md':\n" + strings.Repeat("12: a line of the file the tool read, \"quoted\"\n", 1100),
	}
	if len(s.instructions) < 46000 || len(s.content) < 50000 {
		t.Fatalf("the session should be as long as the measured one: %d and %d bytes", len(s.instructions), len(s.content))
	}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.ReadAll(r.Body)
		switch r.URL.Path {
		case "/api/org/agent-sessions/S2/open":
			s.mu.Lock()
			s.opens++
			s.mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{
				"token": "tok-123456789012345", "role": "implementer", "run_id": "R2",
				"instructions": s.instructions,
				"tools":        []map[string]any{{"name": "read_file", "description": "Read a file", "input_schema": map[string]any{"type": "object"}}},
			})
		case "/api/org/agent-sessions/S2/call":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status": "answered", "call": 7,
				"result": map[string]any{"messages": []map[string]any{{"role": "tool", "content": s.content}}},
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(s.Close)
	return s
}

func TestLongInstructionsReachTheSubagentWholeAndInView(t *testing.T) {
	s := newLongSession(t)
	vars := map[string]string{"SENTINEL_URL": s.URL, "SENTINEL_API_KEY": verifyKey}
	lines := []string{call(1, "sentinel_session_open", `{"session_id":"S2","model":"claude-opus"}`)}
	for part := 2; part <= 6; part++ {
		lines = append(lines, call(part, "sentinel_session_open", `{"session_id":"S2","model":"claude-opus","part":`+strconv.Itoa(part)+`}`))
	}
	answers, _ := mcpSession(t, vars, lines...)

	var read strings.Builder
	parts := 0
	for part := 1; part <= 6; part++ {
		text, isError := toolText(t, answers[strconv.Itoa(part)])
		if part > 1 && parts > 0 && part > parts {
			if !isError {
				t.Errorf("part %d of %d should be refused, got %q", part, parts, text)
			}
			continue
		}
		if isError {
			t.Fatalf("part %d: unexpected tool error: %s", part, text)
		}
		if len(text) > answerInView {
			t.Fatalf("part %d is %d bytes: more than the %d an agent keeps in view", part, len(text), answerInView)
		}
		var got struct {
			Token        string            `json:"token"`
			Instructions string            `json:"instructions"`
			Part         int               `json:"instructions_part"`
			Parts        int               `json:"instructions_parts"`
			Next         string            `json:"next"`
			Tools        []json.RawMessage `json:"tools"`
		}
		if err := json.Unmarshal([]byte(text), &got); err != nil {
			t.Fatalf("part %d is not JSON: %v", part, err)
		}
		if got.Part != part || got.Parts < 3 {
			t.Fatalf("part %d should say which part it is of at least 3, got %d of %d", part, got.Part, got.Parts)
		}
		parts = got.Parts
		if !utf8.ValidString(got.Instructions) {
			t.Errorf("part %d cuts a character in two", part)
		}
		if (part == 1) != (got.Token != "" && len(got.Tools) == 1) {
			t.Errorf("the token and the tools go with the first part only, part %d has token=%v tools=%d", part, got.Token != "", len(got.Tools))
		}
		if (part < got.Parts) != strings.Contains(got.Next, `"part": `+strconv.Itoa(part+1)) {
			t.Errorf("part %d of %d should say how to read the next one, and only then: %q", part, got.Parts, got.Next)
		}
		read.WriteString(got.Instructions)
	}
	if read.String() != s.instructions {
		t.Errorf("the parts together should be the instructions, byte for byte: got %d bytes, want %d", read.Len(), len(s.instructions))
	}
	if s.opens != 1 {
		t.Errorf("the session is opened once, its later parts come from this process: opened %d times", s.opens)
	}
}

func TestALongAnswerOfAToolReachesTheSubagentWholeAndInView(t *testing.T) {
	s := newLongSession(t)
	vars := map[string]string{"SENTINEL_URL": s.URL, "SENTINEL_API_KEY": verifyKey}
	lines := []string{call(1, "sentinel_session_call", `{"session_id":"S2","token":"tok-123456789012345","tool":"read_file","input":{"path":"docs/agents/README.md"}}`)}
	for part := 2; part <= 6; part++ {
		lines = append(lines, call(part, "sentinel_session_call", `{"session_id":"S2","token":"tok-123456789012345","call":7,"part":`+strconv.Itoa(part)+`}`))
	}
	answers, _ := mcpSession(t, vars, lines...)

	var read strings.Builder
	parts := 0
	for part := 1; part <= 6; part++ {
		text, isError := toolText(t, answers[strconv.Itoa(part)])
		if parts > 0 && part > parts {
			if !isError {
				t.Errorf("part %d of %d should be refused, got %q", part, parts, text)
			}
			continue
		}
		if isError {
			t.Fatalf("part %d: unexpected tool error: %s", part, text)
		}
		if len(text) > answerInView {
			t.Fatalf("part %d is %d bytes: more than the %d an agent keeps in view", part, len(text), answerInView)
		}
		var got struct {
			Status string `json:"status"`
			Call   int    `json:"call"`
			Result string `json:"result"`
			Part   int    `json:"result_part"`
			Parts  int    `json:"result_parts"`
			Next   string `json:"next"`
		}
		if err := json.Unmarshal([]byte(text), &got); err != nil {
			t.Fatalf("part %d: the answer of a long call carries its text, got %v in %.200q", part, err, text)
		}
		if got.Status != "answered" || got.Call != 7 || got.Part != part || got.Parts < 3 {
			t.Fatalf("part %d should be part %d of at least 3 of call 7, got %+v", part, part, got)
		}
		parts = got.Parts
		if (part < got.Parts) != strings.Contains(got.Next, `"part": `+strconv.Itoa(part+1)) {
			t.Errorf("part %d of %d should say how to read the next one, and only then: %q", part, got.Parts, got.Next)
		}
		read.WriteString(got.Result)
	}
	// The text of the tool's answer, as the tool wrote it: not its JSON, cut.
	if read.String() != s.content {
		t.Errorf("the parts together should be what the tool answered: got %d bytes, want %d", read.Len(), len(s.content))
	}
}

func TestAPartNobodyWasGivenIsRefused(t *testing.T) {
	s := newLongSession(t)
	vars := map[string]string{"SENTINEL_URL": s.URL, "SENTINEL_API_KEY": verifyKey}
	answers, _ := mcpSession(t, vars,
		call(1, "sentinel_session_open", `{"session_id":"S9","model":"claude-opus","part":2}`),
		call(2, "sentinel_session_call", `{"session_id":"S2","token":"tok-123456789012345","call":3,"part":2}`),
		call(3, "sentinel_session_call", `{"session_id":"S2","token":"tok-123456789012345","tool":"read_file","part":2}`),
	)
	for id, want := range map[string]string{"1": "without \"part\" first", "2": "without \"part\" first", "3": "no tool"} {
		text, isError := toolText(t, answers[id])
		if !isError || !strings.Contains(text, want) {
			t.Errorf("answer %s should be refused saying %q, got %q", id, want, text)
		}
	}
	if s.opens != 0 {
		t.Errorf("asking for a part opens nothing: opened %d times", s.opens)
	}
}
