package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Chisu-Technologies/sentinel-dev/internal/buildinfo"
	"github.com/Chisu-Technologies/sentinel-dev/internal/execx/execxtest"
)

// Measured on 2026-12-02 with Claude Code and the plugin: the agent asked for
// the status 70 times in the 11 minutes of one run, its own "sleep 30" was
// refused by its program, and three agents of five ended their turn while
// their run was going. A status tool asked to wait is what lets it stay.

// waitServer plays one run, R1. It ends at the look endAt of its status, and
// sessions says which sessions wait at each look of the sessions list.
type waitServer struct {
	*httptest.Server
	mu           sync.Mutex
	endAt        int
	sessions     func(look int) string
	runLooks     int
	sessionLooks int
}

func newWaitServer(t *testing.T, endAt int, sessions func(look int) string) *waitServer {
	t.Helper()
	w := &waitServer{endAt: endAt, sessions: sessions}
	w.Server = httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		w.mu.Lock()
		defer w.mu.Unlock()
		switch r.URL.Path {
		case "/api/runs/R1":
			w.runLooks++
			status := "running"
			if w.endAt > 0 && w.runLooks >= w.endAt {
				status = "completed"
			}
			io.WriteString(rw, `{"id":"R1","repo":"acme/widgets","status":"`+status+`","mode":"review"}`)
		case "/api/runs/R1/stories":
			io.WriteString(rw, `[]`)
		case "/api/org/agent-sessions":
			w.sessionLooks++
			io.WriteString(rw, `{"sessions":`+w.sessions(w.sessionLooks)+`}`)
		default:
			http.NotFound(rw, r)
		}
	}))
	t.Cleanup(w.Close)
	return w
}

func nobodyWaits(int) string { return `[]` }

var sessionsMade atomic.Int64

// newSessionID names a session no test has used: the command remembers, for
// the life of the process, the sessions it has listed.
func newSessionID() string {
	return "S-wait-" + strconv.FormatInt(sessionsMade.Add(1), 10)
}

// wholeWait is the pauses of a wait that nothing ends: 16 looks, 3 seconds
// apart, so that a call stays under a minute.
const wholeWait = 15

// waitCall makes one tool call to a `sentinel mcp` whose pauses return at once,
// and says how many pauses the call took.
func waitCall(t *testing.T, w *waitServer, tool, args string) (text string, isError bool, pauses int) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := Run(context.Background(), []string{"mcp"}, Env{
		Stdin:  strings.NewReader(call(1, tool, args) + "\n"),
		Stdout: &stdout,
		Stderr: &stderr,
		Runner: &execxtest.Fake{},
		Build:  buildinfo.Info{Version: "v0.0.0-test"},
		Getenv: func(name string) string {
			return map[string]string{"SENTINEL_URL": w.URL, "SENTINEL_API_KEY": verifyKey}[name]
		},
		Sleep: func(ctx context.Context, d time.Duration) error {
			if d != 3*time.Second {
				t.Errorf("paused %v between two looks, want 3s", d)
			}
			pauses++
			return ctx.Err()
		},
	})
	if code != ExitOK {
		t.Fatalf("sentinel mcp exited %d: %s", code, stderr.String())
	}
	var answer map[string]any
	if err := json.Unmarshal(bytes.TrimSpace(stdout.Bytes()), &answer); err != nil {
		t.Fatalf("not one JSON answer (%v): %s", err, stdout.String())
	}
	text, isError = toolText(t, answer)
	return text, isError, pauses
}

func runStatusOf(t *testing.T, text string) (status string, waiting []string) {
	t.Helper()
	var got struct {
		Run struct {
			Status string `json:"status"`
		} `json:"run"`
		Waiting []struct {
			ID string `json:"id"`
		} `json:"waiting_for_your_agent"`
	}
	if err := json.Unmarshal([]byte(text), &got); err != nil {
		t.Fatalf("not a status: %s", text)
	}
	for _, s := range got.Waiting {
		waiting = append(waiting, s.ID)
	}
	return got.Run.Status, waiting
}

func TestRunStatusAskedToWaitAnswersWhenTheRunEnds(t *testing.T) {
	w := newWaitServer(t, 4, nobodyWaits)

	text, isError, pauses := waitCall(t, w, "sentinel_run_status", `{"run_id":"R1","wait":true}`)

	if isError {
		t.Fatalf("the tool refused to wait: %s", text)
	}
	if status, _ := runStatusOf(t, text); status != "completed" || pauses != 3 {
		t.Errorf("answered %q after %d pauses, want completed after 3", status, pauses)
	}
}

func TestRunStatusAskedToWaitAnswersWhenANewSessionWaitsAndNotAgainForIt(t *testing.T) {
	session := newSessionID()
	w := newWaitServer(t, 0, func(look int) string {
		if look <= 2 {
			return `[]`
		}
		return `[{"id":"` + session + `","run_id":"R1","story_id":"T1","role":"qa"}]`
	})

	text, isError, pauses := waitCall(t, w, "sentinel_run_status", `{"run_id":"R1","wait":true}`)

	if isError {
		t.Fatalf("the tool refused to wait: %s", text)
	}
	status, waiting := runStatusOf(t, text)
	if status != "running" || len(waiting) != 1 || waiting[0] != session || pauses != 2 {
		t.Errorf("answered %q with %v after %d pauses, want the session after 2", status, waiting, pauses)
	}

	// The subagent is starting and the session still waits: the next wait must
	// not end at once for the session the agent was already told of.
	text, _, pauses = waitCall(t, w, "sentinel_run_status", `{"run_id":"R1","wait":true}`)
	if _, waiting := runStatusOf(t, text); pauses != wholeWait || len(waiting) != 1 {
		t.Errorf("the second wait took %d pauses and listed %v, want %d and the session", pauses, waiting, wholeWait)
	}
}

func TestWaitingSessionsAskedToWaitAnswersWhenANewSessionWaits(t *testing.T) {
	session := newSessionID()
	w := newWaitServer(t, 0, func(look int) string {
		if look <= 3 {
			return `[]`
		}
		return `[{"id":"` + session + `","run_id":"R9","story_id":"T1","role":"implementer"}]`
	})

	text, isError, pauses := waitCall(t, w, "sentinel_waiting_sessions", `{"wait":true}`)

	if isError {
		t.Fatalf("the tool refused to wait: %s", text)
	}
	if !strings.Contains(text, `"`+session+`"`) || pauses != 3 {
		t.Errorf("answered after %d pauses, want the session after 3: %s", pauses, text)
	}
}

func TestRunStatusAskedToWaitAnswersAfterItsLooksWhenNothingChanges(t *testing.T) {
	w := newWaitServer(t, 0, nobodyWaits)

	text, isError, pauses := waitCall(t, w, "sentinel_run_status", `{"run_id":"R1","wait":true}`)

	if isError {
		t.Fatalf("the tool refused to wait: %s", text)
	}
	if status, _ := runStatusOf(t, text); status != "running" || pauses != wholeWait {
		t.Errorf("answered %q after %d pauses, want running after %d", status, pauses, wholeWait)
	}
}

// Guard: this holds before and after.

func TestRunStatusNotAskedToWaitAnswersAtOnce(t *testing.T) {
	w := newWaitServer(t, 0, nobodyWaits)

	text, isError, pauses := waitCall(t, w, "sentinel_run_status", `{"run_id":"R1"}`)

	if status, _ := runStatusOf(t, text); isError || status != "running" || pauses != 0 {
		t.Errorf("answered %q (error %v) after %d pauses, want running at once", status, isError, pauses)
	}
}
