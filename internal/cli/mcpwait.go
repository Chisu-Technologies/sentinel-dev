package cli

import (
	"context"
	"encoding/json"
	"sync"
	"time"

	"github.com/Chisu-Technologies/sentinel-dev/internal/server"
)

// A status tool asked to wait answers when there is something for the agent to
// do, and after statusWaitPolls looks otherwise, statusWaitEvery apart.
//
// The skills said "about once a minute", and an agent has no clock. Measured on
// 2026-12-02 with Claude Code: it asked 70 times in the 11 minutes of one run,
// its own "sleep 30" was refused by its program, and three agents of five ended
// their turn ("Checking back in ~1 minute") while their run was going. The wait
// is here, in the one program that can wait.
const statusWaitPolls = 16

// statusWaitEvery is a variable so a test can shorten it.
var statusWaitEvery = 3 * time.Second

// toldSessionSet remembers the waiting sessions this process already listed to
// its agent. The agent starts a subagent for each, and a session goes on
// waiting for the seconds the subagent takes to open it: without this a wait
// would end at once, again and again, for a session that is already answered.
type toldSessionSet struct {
	mu   sync.Mutex
	seen map[string]bool
}

var toldSessions = &toldSessionSet{seen: map[string]bool{}}

// tell records the sessions as listed to the agent.
func (t *toldSessionSet) tell(sessions []server.AgentSession) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, s := range sessions {
		t.seen[s.ID] = true
	}
}

// hasNew reports whether one of the sessions was never listed.
func (t *toldSessionSet) hasNew(sessions []server.AgentSession) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, s := range sessions {
		if !t.seen[s.ID] {
			return true
		}
	}
	return false
}

// statusPause waits between two looks of a status tool.
func statusPause(ctx context.Context, env Env) error {
	sleep := env.Sleep
	if sleep == nil {
		sleep = sleepContext
	}
	return sleep(ctx, statusWaitEvery)
}

// oneLane is the lane of a status tool: its calls keep their order, beside the
// calls of every session.
func oneLane(json.RawMessage) string { return "" }

// sessionLane is the lane of a session call: the session it calls. A session's
// calls are made one at a time and keep their order; two sessions never wait
// for each other.
func sessionLane(args json.RawMessage) string {
	var a struct {
		SessionID string `json:"session_id"`
	}
	_ = json.Unmarshal(args, &a)
	return a.SessionID
}
