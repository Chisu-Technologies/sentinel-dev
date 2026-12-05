package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/Chisu-Technologies/sentinel-dev/internal/mcp"
	"github.com/Chisu-Technologies/sentinel-dev/internal/server"
)

// sessionCallWait bounds how long one sentinel_session_call waits for a tool
// that is still running (a test suite can take minutes) before it answers
// "running" and lets the subagent ask again. Each request to the server waits
// on its own; this only adds them up. A variable so tests can shorten it.
var sessionCallWait = 4 * time.Minute

// sessionPartBytes bounds the text one answer of a session tool carries.
//
// A coding agent keeps a tool's answer in view only up to a size. Past it the
// agent's program saves the answer to a file and shows the first lines:
// Claude Code answered "Output too large (58.9KB). Full output saved to: ...
// Preview (first 2KB)" to the implementer of a real task, whose instructions
// were 46 KB. A subagent that has only the two session tools cannot read that
// file: it saw 2 KB of its instructions and reported itself blocked. So a long
// answer is handed over in parts, each asked for with "part". A variable so
// tests can shorten it.
var sessionPartBytes = 16000

// partStoreKeep is how many long answers this process remembers the parts of.
const partStoreKeep = 64

// partStore holds the parts of the long answers already handed over in part,
// for the life of this process. An opened session cannot be opened again, so
// its later parts can only come from here.
type partStore struct {
	mu    sync.Mutex
	order []string
	parts map[string][]string
}

var sessionParts = &partStore{parts: map[string][]string{}}

// sessionTokens keeps the token of each session this process opened, and a
// call sends that one. A model that copies a 43-character token by hand can
// drop a character: measured on 2026-12-02, a QA subagent did, Sentinel
// answered relay_session_not_yours, the QA stopped as its role says, and its
// run waited out the session. A token given by hand is used only for a session
// opened elsewhere.
var sessionTokens = &partStore{parts: map[string][]string{}}

// sessionRuns keeps the run of each session this process opened, to find the
// other sessions of that run that wait for the agent.
var sessionRuns = &partStore{parts: map[string][]string{}}

func (s *partStore) put(key string, parts []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, known := s.parts[key]; !known {
		s.order = append(s.order, key)
	}
	s.parts[key] = parts
	for len(s.order) > partStoreKeep {
		delete(s.parts, s.order[0])
		s.order = s.order[1:]
	}
}

func (s *partStore) get(key string, part int) (text string, of int, ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	parts := s.parts[key]
	if part < 1 || part > len(parts) {
		return "", len(parts), false
	}
	return parts[part-1], len(parts), true
}

// splitParts cuts text into parts of at most max bytes: at the end of a line
// where one is near, and never inside a character.
func splitParts(text string, max int) []string {
	var parts []string
	for len(text) > max {
		cut := max
		for cut > 0 && !utf8.RuneStart(text[cut]) {
			cut--
		}
		if line := strings.LastIndexByte(text[:cut], '\n'); line >= max/2 {
			cut = line + 1
		}
		parts = append(parts, text[:cut])
		text = text[cut:]
	}
	return append(parts, text)
}

func noSuchPart(what string, part, of int) mcp.Result {
	if of == 0 {
		return mcp.Result{Text: "there are no parts of " + what + " here: ask for it without \"part\" first", IsError: true}
	}
	return mcp.Result{Text: fmt.Sprintf("%s has %d parts; part %d is not one of them", what, of, part), IsError: true}
}

// openedPart is one part of a session's instructions. The token and the tools
// go with the first part only.
type openedPart struct {
	Token        string            `json:"token,omitempty"`
	Role         string            `json:"role,omitempty"`
	RunID        string            `json:"run_id,omitempty"`
	Instructions string            `json:"instructions"`
	Part         int               `json:"instructions_part"`
	Parts        int               `json:"instructions_parts"`
	Next         string            `json:"next,omitempty"`
	Tools        []json.RawMessage `json:"tools,omitempty"`
}

func nextInstructions(part, of int) string {
	if part >= of {
		return ""
	}
	return fmt.Sprintf("This is part %d of %d of your instructions. Before you do anything else, call "+
		"sentinel_session_open again with the same session_id and model and \"part\": %d, and go on to part %d: "+
		"you need all of them.", part, of, part+1, of)
}

func mcpSessionOpen(ctx context.Context, env Env, id, model string, part int) mcp.Result {
	key := "open:" + id
	if part > 1 {
		text, of, ok := sessionParts.get(key, part)
		if !ok {
			return noSuchPart("these instructions", part, of)
		}
		return mcpJSON(openedPart{Instructions: text, Part: part, Parts: of, Next: nextInstructions(part, of)})
	}
	client, failed := mcpClient(env)
	if failed != nil {
		return *failed
	}
	opened, err := client.OpenAgentSession(ctx, id, model)
	if err != nil {
		return mcp.Result{Text: err.Error(), IsError: true}
	}
	sessionTokens.put(id, []string{opened.Token})
	sessionRuns.put(id, []string{opened.RunID})
	parts := splitParts(opened.Instructions, sessionPartBytes)
	if len(parts) == 1 {
		return mcpJSON(opened)
	}
	sessionParts.put(key, parts)
	return mcpJSON(openedPart{
		Token: opened.Token, Role: opened.Role, RunID: opened.RunID,
		Instructions: parts[0], Part: 1, Parts: len(parts), Next: nextInstructions(1, len(parts)),
		Tools: opened.Tools,
	})
}

// calledPart is one part of a tool's long answer, as text.
type calledPart struct {
	Status string `json:"status"`
	Call   int    `json:"call"`
	Result string `json:"result"`
	Part   int    `json:"result_part"`
	Parts  int    `json:"result_parts"`
	Next   string `json:"next,omitempty"`
}

func nextResult(call, part, of int) string {
	if part >= of {
		return ""
	}
	return fmt.Sprintf("This is part %d of %d of the answer. Call sentinel_session_call again with the same "+
		"session_id, no tool, \"call\": %d and \"part\": %d, and go on to part %d.", part, of, call, part+1, of)
}

// resultText is what a tool answered, as the text to read: the content of its
// messages when that is what the answer holds, the answer as it came otherwise.
func resultText(raw json.RawMessage) string {
	var shaped struct {
		Messages []struct {
			Content json.RawMessage `json:"content"`
		} `json:"messages"`
	}
	if json.Unmarshal(raw, &shaped) != nil || len(shaped.Messages) == 0 {
		return string(raw)
	}
	texts := make([]string, 0, len(shaped.Messages))
	for _, message := range shaped.Messages {
		var text string
		if json.Unmarshal(message.Content, &text) != nil {
			return string(raw)
		}
		texts = append(texts, text)
	}
	return strings.Join(texts, "\n\n")
}

func mcpSessionCall(ctx context.Context, env Env, id, token, tool string, input map[string]any, call, part int) mcp.Result {
	if part > 1 {
		if tool != "" || call == 0 {
			return mcp.Result{Text: "a part is asked for with the number of its call and no tool", IsError: true}
		}
		text, of, ok := sessionParts.get(fmt.Sprintf("call:%s:%d", id, call), part)
		if !ok {
			return noSuchPart("the answer to that call", part, of)
		}
		return mcpJSON(calledPart{Status: "answered", Call: call, Result: text, Part: part, Parts: of, Next: nextResult(call, part, of)})
	}
	// An agent that numbers its own calls sends both, and "give either" did not
	// tell it which to leave out: one adversarial QA sent the same request eight
	// times. Each refusal says what this request had.
	switch {
	case tool != "" && call != 0:
		return mcp.Result{Text: "a new call takes the tool and its input, and no call number: Sentinel numbers each call and " +
			"answers with its number. A call number, with no tool, asks again for the answer of a call that said running. " +
			"This request has both: send it again without call", IsError: true}
	case tool == "" && call == 0:
		return mcp.Result{Text: "give either the tool to call, with its input, or the number of a call that said running: " +
			"this request has neither", IsError: true}
	}
	if kept, _, ok := sessionTokens.get(id, 1); ok {
		token = kept
	}
	if token == "" {
		return mcp.Result{Text: "this session was not opened here: open it with sentinel_session_open first", IsError: true}
	}
	client, failed := mcpClient(env)
	if failed != nil {
		return *failed
	}
	var answer server.CallResult
	var err error
	if tool != "" {
		answer, err = client.CallAgentSession(ctx, id, token, tool, input)
	} else {
		answer, err = client.AgentSessionResult(ctx, id, token, call)
	}
	deadline := time.Now().Add(sessionCallWait)
	for err == nil && answer.Status == "running" && time.Now().Before(deadline) {
		answer, err = client.AgentSessionResult(ctx, id, token, answer.Call)
	}
	if err != nil {
		return mcp.Result{Text: err.Error(), IsError: true}
	}
	if answer.Status == "running" {
		if waits := othersWaiting(ctx, client, id); len(waits) > 0 {
			return mcpJSON(waitingCall{Status: answer.Status, Call: answer.Call, WaitingForYourAgent: waits,
				Next: endToWake(id, answer.Call, waits)})
		}
	}
	if len(answer.Result) <= sessionPartBytes {
		return mcpJSON(answer)
	}
	parts := splitParts(resultText(answer.Result), sessionPartBytes)
	if len(parts) == 1 {
		return mcpJSON(answer)
	}
	sessionParts.put(fmt.Sprintf("call:%s:%d", id, answer.Call), parts)
	return mcpJSON(calledPart{
		Status: answer.Status, Call: answer.Call, Result: parts[0],
		Part: 1, Parts: len(parts), Next: nextResult(answer.Call, 1, len(parts)),
	})
}

// waitingCall is a call still running past the wait while another session of
// its run waits for the agent.
type waitingCall struct {
	Status              string                `json:"status"`
	Call                int                   `json:"call"`
	WaitingForYourAgent []server.AgentSession `json:"waiting_for_your_agent"`
	Next                string                `json:"next"`
}

// othersWaiting lists the sessions of this session's run that wait for the agent,
// past the wait of a call. Measured on 2026-12-02: an implementer consulted the
// task's supervisor, the agent that started the implementer had ended its turn,
// and in `claude -p` such an agent wakes only when one of its subagents ends. The
// supervisor's session waited 30 minutes, the implementer's call with it.
func othersWaiting(ctx context.Context, client *server.Client, id string) []server.AgentSession {
	run, _, ok := sessionRuns.get(id, 1)
	if !ok || run == "" {
		return nil
	}
	sessions, err := client.AgentSessions(ctx, run)
	if err != nil {
		return nil
	}
	var others []server.AgentSession
	for _, s := range sessions {
		if s.ID != id {
			others = append(others, s)
		}
	}
	return others
}

func endToWake(id string, call int, waits []server.AgentSession) string {
	names := make([]string, 0, len(waits))
	for _, s := range waits {
		names = append(names, fmt.Sprintf("session %s (%s)", s.ID, s.Role))
	}
	which := strings.Join(names, ", ")
	return fmt.Sprintf("Call %d waits for %s, which waits for your agent with nobody answering it. End your turn now "+
		"and reply with this line: \"Call %d of session %s waits for %s. Answer it, then continue me with SendMessage.\" "+
		"When you are continued, call sentinel_session_call again with this session_id, \"call\": %d and no tool.",
		call, which, call, id, which, call)
}

// mcpWaitingSessions lists every session that waits for the agent, not only those
// of a run it started: what the panel starts has no run id the agent knows. The list
// is always present, so that "nothing waits" is an answer and not a missing field.
func mcpWaitingSessions(ctx context.Context, env Env, wait bool) mcp.Result {
	client, failed := mcpClient(env)
	if failed != nil {
		return *failed
	}
	sessions, err := client.AgentSessions(ctx, "")
	if err != nil {
		return mcp.Result{Text: err.Error(), IsError: true}
	}
	for looks := 1; wait && looks < statusWaitPolls && !toldSessions.hasNew(sessions); looks++ {
		if err := statusPause(ctx, env); err != nil {
			return mcp.Result{Text: err.Error(), IsError: true}
		}
		if sessions, err = client.AgentSessions(ctx, ""); err != nil {
			return mcp.Result{Text: err.Error(), IsError: true}
		}
	}
	toldSessions.tell(sessions)
	type waiting struct {
		ID    string `json:"id"`
		RunID string `json:"run_id"`
		Role  string `json:"role"`
	}
	out := struct {
		Waiting []waiting `json:"waiting_for_your_agent"`
	}{Waiting: make([]waiting, 0, len(sessions))}
	for _, s := range sessions {
		out.Waiting = append(out.Waiting, waiting{
			ID:    client.Clean(s.ID, 128),
			RunID: client.Clean(s.RunID, 128),
			Role:  client.Clean(s.Role, 64),
		})
	}
	return mcpJSON(out)
}
