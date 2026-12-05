package cli

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// sessionServer plays the mailbox of a run whose QA the user's agent answers:
// the first answer to a call is "running", as when the tests take a while.
type sessionServer struct {
	*httptest.Server
	mu     sync.Mutex
	bodies []string
}

func newSessionServer(t *testing.T) *sessionServer {
	t.Helper()
	s := &sessionServer{}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		s.mu.Lock()
		s.bodies = append(s.bodies, r.Method+" "+r.URL.Path+" "+string(raw))
		s.mu.Unlock()
		switch r.URL.Path {
		case "/api/org/agent-sessions/S1/open":
			io.WriteString(w, `{"token":"tok-123456789012345","role":"reviewer-a","run_id":"R1","instructions":"Review the change.",`+
				`"tools":[{"name":"submit_verdict","description":"Verdict","input_schema":{"type":"object"}}]}`)
		case "/api/org/agent-sessions/S1/call":
			io.WriteString(w, `{"status":"running","call":1}`)
		case "/api/org/agent-sessions/S1/result":
			io.WriteString(w, `{"status":"answered","call":1,"result":{"messages":[{"role":"tool","content":"ok"}]}}`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(s.Close)
	return s
}

func TestASubagentOpensItsSessionAndWaitsOutARunningCall(t *testing.T) {
	s := newSessionServer(t)
	vars := map[string]string{"SENTINEL_URL": s.URL, "SENTINEL_API_KEY": verifyKey}
	answers, _ := mcpSession(t, vars,
		call(1, "sentinel_session_open", `{"session_id":"S1","model":"claude-opus"}`),
		call(2, "sentinel_session_call", `{"session_id":"S1","token":"tok-123456789012345","tool":"submit_verdict","input":{"approved":true}}`),
		call(3, "sentinel_session_call", `{"session_id":"S1","token":"tok-123456789012345"}`),
	)

	opened, isError := toolText(t, answers["1"])
	if isError || !strings.Contains(opened, `"instructions": "Review the change."`) || !strings.Contains(opened, "submit_verdict") {
		t.Fatalf("open should hand over the instructions and the tools, got %q", opened)
	}
	called, isError := toolText(t, answers["2"])
	var answer struct {
		Status string          `json:"status"`
		Result json.RawMessage `json:"result"`
	}
	if isError || json.Unmarshal([]byte(called), &answer) != nil || answer.Status != "answered" {
		t.Fatalf("a call that said running should be waited out, got %q", called)
	}
	text, isError := toolText(t, answers["3"])
	if !isError || !strings.Contains(text, "either the tool") {
		t.Errorf("a call with neither a tool nor a call number should be refused, got %q", text)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	want := []string{
		`POST /api/org/agent-sessions/S1/open {"model":"claude-opus"}`,
		`POST /api/org/agent-sessions/S1/call {"input":{"approved":true},"name":"submit_verdict","token":"tok-123456789012345"}`,
		`POST /api/org/agent-sessions/S1/result {"call":1,"token":"tok-123456789012345"}`,
	}
	if strings.Join(s.bodies, "\n") != strings.Join(want, "\n") {
		t.Errorf("requests =\n%s\nwant\n%s", strings.Join(s.bodies, "\n"), strings.Join(want, "\n"))
	}
}

func TestACallStillRunningAfterTheWaitSaysSo(t *testing.T) {
	old := sessionCallWait
	sessionCallWait = 0
	t.Cleanup(func() { sessionCallWait = old })
	s := newSessionServer(t)
	vars := map[string]string{"SENTINEL_URL": s.URL, "SENTINEL_API_KEY": verifyKey}
	start := time.Now()
	answers, _ := mcpSession(t, vars,
		call(1, "sentinel_session_call", `{"session_id":"S1","token":"tok-123456789012345","tool":"submit_verdict","input":{}}`),
	)
	text, isError := toolText(t, answers["1"])
	if isError || !strings.Contains(text, `"status": "running"`) || !strings.Contains(text, `"call": 1`) {
		t.Fatalf("past the wait the subagent should be told to ask again with call 1, got %q", text)
	}
	if time.Since(start) > 5*time.Second {
		t.Errorf("the wait should be bounded")
	}
}

func TestWaitingSessionsListsEverySessionWhoeverStartedTheWork(t *testing.T) {
	a := newArchitect(t, map[string][]string{
		"GET /api/org/agent-sessions": {`{"sessions":[{"id":"S1","run_id":"R1","story_id":"T1","role":"implementer"},{"id":"S2","run_id":"R7","story_id":"T9","role":"supervisor"}]}`},
	})
	answers, _ := mcpSession(t, planVars(a), call(1, "sentinel_waiting_sessions", `{}`))
	text, isError := toolText(t, answers["1"])
	if isError {
		t.Fatalf("unexpected tool error: %s", text)
	}
	t.Logf("sentinel_waiting_sessions returned:\n%s", text)
	var got struct {
		Waiting []map[string]string `json:"waiting_for_your_agent"`
	}
	if err := json.Unmarshal([]byte(text), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Waiting) != 2 || got.Waiting[0]["id"] != "S1" || got.Waiting[1]["run_id"] != "R7" || got.Waiting[1]["role"] != "supervisor" {
		t.Errorf("waiting = %v, want both sessions with id, run_id and role", got.Waiting)
	}
}

func TestWaitingSessionsSaysEmptyListWhenNothingWaits(t *testing.T) {
	a := newArchitect(t, map[string][]string{"GET /api/org/agent-sessions": {`{"sessions":[]}`}})
	answers, _ := mcpSession(t, planVars(a), call(1, "sentinel_waiting_sessions", `{}`))
	text, isError := toolText(t, answers["1"])
	if isError {
		t.Fatalf("unexpected tool error: %s", text)
	}
	if !strings.Contains(text, `"waiting_for_your_agent": []`) {
		t.Errorf("want an empty list that is present, got %s", text)
	}
}

// Measured on 2026-12-02: an adversarial QA numbered its own calls, sent the
// tool with "call": 1 eight times, and each time read "give either the tool to
// call, or the number of a call that said running". It concluded that its tool
// name was not reaching the server.
func TestACallThatNamesAToolAndACallNumberIsToldWhichToLeaveOut(t *testing.T) {
	s := newSessionServer(t)
	vars := map[string]string{"SENTINEL_URL": s.URL, "SENTINEL_API_KEY": verifyKey}
	answers, _ := mcpSession(t, vars,
		call(1, "sentinel_session_call", `{"session_id":"S1","token":"tok-123456789012345","tool":"submit_verdict","call":1,"input":{"approved":true}}`),
	)

	text, isError := toolText(t, answers["1"])
	if !isError {
		t.Fatalf("a request with a tool and a call number should be refused, got %q", text)
	}
	for _, want := range []string{"This request has both", "send it again without call", "Sentinel numbers each call"} {
		if !strings.Contains(text, want) {
			t.Errorf("the refusal does not say %q: %s", want, text)
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.bodies) != 0 {
		t.Errorf("a refused request reached the server: %v", s.bodies)
	}
}

// Measured on 2026-12-02: an implementer asked its supervisor at 09:30:05. The
// agent's question about waiting sessions, sent at 09:30:43, was answered at
// 09:34:53, when the implementer's call gave up waiting: the server answered one
// call at a time, and the supervisor's answer had to pass through it too.
func TestASessionThatWaitsForAnotherDoesNotKeepItsAnswerBehind(t *testing.T) {
	answered := make(chan struct{})
	var once sync.Once
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/org/agent-sessions/IMPL/call":
			// Sentinel answers the implementer when its supervisor has answered.
			select {
			case <-answered:
				io.WriteString(w, `{"status":"answered","call":1,"result":{"messages":[{"role":"tool","content":"the supervisor answered"}]}}`)
			case <-time.After(2 * time.Second):
				io.WriteString(w, `{"status":"answered","call":1,"result":{"messages":[{"role":"tool","content":"nobody answered"}]}}`)
			}
		case "/api/org/agent-sessions/SUP/call":
			once.Do(func() { close(answered) })
			io.WriteString(w, `{"status":"done","call":1}`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	vars := map[string]string{"SENTINEL_URL": srv.URL, "SENTINEL_API_KEY": verifyKey}

	answers, _ := mcpSession(t, vars,
		call(1, "sentinel_session_call", `{"session_id":"IMPL","token":"tok-123456789012345","tool":"ask_supervisor","input":{"message":"which way?"}}`),
		call(2, "sentinel_session_call", `{"session_id":"SUP","token":"tok-223456789012345","tool":"submit_answer","input":{"text":"that way"}}`),
	)

	asked, isError := toolText(t, answers["1"])
	if isError || !strings.Contains(asked, "the supervisor answered") {
		t.Errorf("the implementer's call ended before its supervisor could answer: %s", asked)
	}
	if answer, isError := toolText(t, answers["2"]); isError || !strings.Contains(answer, `"done"`) {
		t.Errorf("the supervisor's answer: %s", answer)
	}
}

// Measured on 2026-12-02: a QA subagent sent its 43-character token with one
// character missing, Sentinel answered relay_session_not_yours, the QA stopped
// as its role says, and the run waited out the session. The token this process
// got when it opened the session is the one it sends.
func TestACallSendsTheTokenItsSessionWasOpenedWith(t *testing.T) {
	const full = "tok-S7-0123456789abcdefghijklmnopqrstuvw"
	var mu sync.Mutex
	var sent []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Token string `json:"token"`
		}
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &body)
		switch r.URL.Path {
		case "/api/org/agent-sessions/S7/open":
			io.WriteString(w, `{"token":"`+full+`","role":"qa","run_id":"R7","instructions":"Check the change.",`+
				`"tools":[{"name":"get_diff","description":"Diff","input_schema":{"type":"object"}}]}`)
		case "/api/org/agent-sessions/S7/call":
			mu.Lock()
			sent = append(sent, body.Token)
			mu.Unlock()
			if body.Token != full {
				w.WriteHeader(http.StatusForbidden)
				io.WriteString(w, `{"detail":{"code":"relay_session_not_yours"}}`)
				return
			}
			io.WriteString(w, `{"status":"answered","call":1,"result":{"messages":[{"role":"tool","content":"diff"}]}}`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	vars := map[string]string{"SENTINEL_URL": srv.URL, "SENTINEL_API_KEY": verifyKey}

	answers, _ := mcpSession(t, vars,
		call(1, "sentinel_session_open", `{"session_id":"S7","model":"claude-sonnet"}`),
		call(2, "sentinel_session_call", `{"session_id":"S7","token":"`+full[:len(full)-1]+`","tool":"get_diff","input":{}}`),
		call(3, "sentinel_session_call", `{"session_id":"S7","tool":"get_diff","input":{}}`),
	)

	for _, id := range []string{"2", "3"} {
		text, isError := toolText(t, answers[id])
		if isError || !strings.Contains(text, `"status": "answered"`) {
			t.Errorf("call %s should reach the session with the token it was opened with, got %q", id, text)
		}
	}
	mu.Lock()
	defer mu.Unlock()
	if strings.Join(sent, ",") != full+","+full {
		t.Errorf("tokens sent = %d values, want the opened one twice", len(sent))
	}
}

// Measured on 2026-12-02: an implementer's call waited for the supervisor it
// consulted, whose session nobody took: the agent that started the implementer
// had ended its turn, and in `claude -p` it wakes only when a subagent ends. A
// call still running past the wait while another session of its run waits for
// the agent tells its subagent to end and say so.
func TestACallThatWaitsForAnUnansweredSessionTellsItsSubagentToWakeTheAgent(t *testing.T) {
	old := sessionCallWait
	sessionCallWait = 0
	t.Cleanup(func() { sessionCallWait = old })
	const token = "tok-S9-0123456789abcdefghijklmnopqrstuvw"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/api/org/agent-sessions/S9/open":
			io.WriteString(w, `{"token":"`+token+`","role":"implementer","run_id":"R9","instructions":"Make the change.",`+
				`"tools":[{"name":"consult_supervisor","description":"Ask","input_schema":{"type":"object"}}]}`)
		case r.URL.Path == "/api/org/agent-sessions/S9/call":
			io.WriteString(w, `{"status":"running","call":4}`)
		case r.URL.Path == "/api/org/agent-sessions/S9/result":
			io.WriteString(w, `{"status":"running","call":4}`)
		case r.URL.Path == "/api/org/agent-sessions" && r.URL.Query().Get("run_id") == "R9":
			io.WriteString(w, `{"sessions":[{"id":"S9","run_id":"R9","story_id":"","role":"implementer"},`+
				`{"id":"S10","run_id":"R9","story_id":"","role":"supervisor"}]}`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	vars := map[string]string{"SENTINEL_URL": srv.URL, "SENTINEL_API_KEY": verifyKey}

	answers, _ := mcpSession(t, vars,
		call(1, "sentinel_session_open", `{"session_id":"S9","model":"claude-sonnet"}`),
		call(2, "sentinel_session_call", `{"session_id":"S9","tool":"consult_supervisor","input":{}}`),
	)

	text, isError := toolText(t, answers["2"])
	if isError || !strings.Contains(text, `"waiting_for_your_agent"`) || !strings.Contains(text, `"S10"`) ||
		strings.Contains(text, `"id": "S9"`) {
		t.Fatalf("the running call should list the other session of its run that waits, got %q", text)
	}
	if !strings.Contains(text, "End your turn now") || !strings.Contains(text, "SendMessage") {
		t.Errorf("the subagent should be told to end its turn so its agent wakes, got %q", text)
	}
}
