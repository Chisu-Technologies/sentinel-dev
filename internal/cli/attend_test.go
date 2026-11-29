package cli

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Chisu-Technologies/sentinel-dev/internal/server"
)

// The lines below keep the shape Claude Code 2.1.159 wrote in a measured
// run (`claude -p --output-format stream-json --verbose`), with the content
// replaced by neutral text.
const (
	lineInit    = `{"type":"system","subtype":"init","session_id":"78c0edc3-7cb5-490c-bdb2-4eaa0b77983d","model":"claude-opus-4-8[1m]","permissionMode":"dontAsk","apiKeySource":"none","tools":["mcp__sentinel__sentinel_session_open","mcp__sentinel__sentinel_session_call"],"mcp_servers":[{"name":"sentinel","status":"connected"}]}`
	lineWarning = `{"type":"rate_limit_event","rate_limit_info":{"status":"allowed_warning","resetsAt":1796432400,"rateLimitType":"seven_day","utilization":0.83,"isUsingOverage":false,"surpassedThreshold":0.75},"session_id":"78c0edc3-7cb5-490c-bdb2-4eaa0b77983d","uuid":"u1"}`
	lineOpen    = `{"type":"assistant","message":{"content":[{"type":"tool_use","id":"toolu_open","name":"mcp__sentinel__sentinel_session_open","input":{"session_id":"S1","model":"claude-opus-4-8"},"caller":{"type":"direct"}}]},"session_id":"78c0"}`
	lineOpened  = `{"type":"user","message":{"role":"user","content":[{"tool_use_id":"toolu_open","type":"tool_result","content":[{"type":"text","text":"{\n  \"token\": \"t\",\n  \"instructions\": \"do it\"\n}"}]}]},"session_id":"78c0"}`
	lineCall    = `{"type":"assistant","message":{"content":[{"type":"tool_use","id":"toolu_call","name":"mcp__sentinel__sentinel_session_call","input":{"tool":"submit_result"},"caller":{"type":"direct"}}]},"session_id":"78c0"}`
	lineSuccess = `{"type":"result","subtype":"success","is_error":false,"api_error_status":null,"num_turns":2,"result":"Submitted the result.","stop_reason":"end_turn","session_id":"78c0","terminal_reason":"completed"}`
)

func callAnswered(status string) string {
	return `{"type":"user","message":{"role":"user","content":[{"tool_use_id":"toolu_call","type":"tool_result","content":[{"type":"text","text":"{\n  \"status\": \"` + status + `\",\n  \"call\": 3\n}"}]}]},"session_id":"78c0"}`
}

func streamOf(lines ...string) *claudeStream {
	s := &claudeStream{}
	for _, line := range lines {
		s.feed([]byte(line + "\n"))
	}
	return s
}

func TestClaudeStreamSaysHowTheRunEnded(t *testing.T) {
	limitAt := int64(1796432400)
	cases := []struct {
		name   string
		lines  []string
		silent bool
		want   attendStop
	}{
		{"a session tool answered done", []string{lineInit, lineOpen, lineOpened, lineCall, callAnswered("done"), lineSuccess}, false, stopAnswered},
		{"a session tool answered expired", []string{lineInit, lineOpen, lineOpened, lineCall, callAnswered("expired"), lineSuccess}, false, stopExpired},
		{"the turn ended with the session open", []string{lineInit, lineWarning, lineOpen, lineOpened, lineCall, callAnswered("answered"), lineSuccess}, false, stopEarly},
		{"the session could not be opened", []string{lineInit, lineOpen,
			`{"type":"user","message":{"content":[{"tool_use_id":"toolu_open","type":"tool_result","is_error":true,"content":"relay_session_taken"}]}}`,
			lineSuccess}, false, stopUnavailable},
		{"the plan refused", []string{lineInit,
			fmt.Sprintf(`{"type":"rate_limit_event","rate_limit_info":{"status":"rejected","resetsAt":%d,"rateLimitType":"five_hour"}}`, limitAt),
			`{"type":"result","subtype":"success","is_error":true,"result":"limit"}`}, false, stopUsageLimit},
		{"the plan's limit said only in words", []string{lineInit,
			`{"type":"result","subtype":"success","is_error":true,"result":"You've hit your limit · resets 3pm (Europe/Madrid)"}`}, false, stopUsageLimit},
		{"not signed in", []string{lineInit,
			`{"type":"result","subtype":"success","is_error":true,"api_error_status":401,"result":"Invalid API key · Please run /login"}`}, false, stopNotSignedIn},
		{"an error of its own", []string{lineInit,
			`{"type":"result","subtype":"error_during_execution","is_error":true,"api_error_status":500,"result":"Overloaded"}`}, false, stopErrored},
		{"the process ended with no result", []string{lineInit, lineOpen, lineOpened}, false, stopExited},
		{"nothing written for too long", nil, true, stopSilent},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			out := streamOf(c.lines...).outcome(c.silent)
			if out.Stop != c.want {
				t.Fatalf("stop = %s, want %s (tail %q)", out.Stop, c.want, out.Tail)
			}
			if out.Started != (len(c.lines) > 0) {
				t.Fatalf("started = %v with %d lines", out.Started, len(c.lines))
			}
		})
	}
	out := streamOf(lineInit, fmt.Sprintf(`{"type":"rate_limit_event","rate_limit_info":{"status":"rejected","resetsAt":%d}}`, limitAt)).outcome(false)
	if !out.ResetsAt.Equal(time.Unix(limitAt, 0)) {
		t.Fatalf("resets at %v", out.ResetsAt)
	}
}

func TestClaudeIsStartedWithOnlySentinelsSessionTools(t *testing.T) {
	job := attendJob{Conversation: "c0ffee00-0000-4000-8000-000000000000"}
	args := strings.Join(claudeArgs(job, "", "mcp.json"), " ")
	for _, want := range []string{
		"-p --output-format stream-json --verbose",
		"--tools ToolSearch",
		"--setting-sources local",
		"--strict-mcp-config --mcp-config mcp.json",
		"--permission-mode dontAsk",
		"--allowedTools mcp__sentinel__sentinel_session_open,mcp__sentinel__sentinel_session_call",
		"--session-id " + job.Conversation,
	} {
		if !strings.Contains(args, want) {
			t.Errorf("%q is missing from %q", want, args)
		}
	}
	if strings.Contains(args, "--model") || strings.Contains(args, "--resume") {
		t.Errorf("unexpected flag in %q", args)
	}
	job.Resume = true
	args = strings.Join(claudeArgs(job, "claude-sonnet-5", "mcp.json"), " ")
	if !strings.Contains(args, "--resume "+job.Conversation) || strings.Contains(args, "--session-id") ||
		!strings.Contains(args, "--model claude-sonnet-5") {
		t.Errorf("a continued run: %q", args)
	}
}

func TestClaudeRunsOnThePlanNotOnAKey(t *testing.T) {
	got := claudeEnviron([]string{
		"PATH=/bin", "ANTHROPIC_API_KEY=k", "anthropic_auth_token=k", "CLAUDE_CODE_OAUTH_TOKEN=k",
		"AWS_BEARER_TOKEN_BEDROCK=k", "ENABLE_TOOL_SEARCH=true", "HOME=/home/u",
	})
	want := []string{"PATH=/bin", "HOME=/home/u", "ENABLE_TOOL_SEARCH=false"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("environment = %q", got)
	}
}

func TestAttendGivesEachRoleThePluginsOwnInstructions(t *testing.T) {
	plugin, err := filepath.Glob(filepath.Join("..", "..", "plugin", "agents", "*.md"))
	if err != nil || len(plugin) != 5 {
		t.Fatalf("plugin agents: %v %v", plugin, err)
	}
	for _, path := range plugin {
		want, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		got, err := attendRoles.ReadFile("roles/" + filepath.Base(path))
		if err != nil {
			t.Fatalf("%s is not built into the command: %v", filepath.Base(path), err)
		}
		normal := func(b []byte) string { return strings.ReplaceAll(string(b), "\r\n", "\n") }
		if normal(got) != normal(want) {
			t.Errorf("internal/cli/roles/%s differs from plugin/agents: copy it again", filepath.Base(path))
		}
	}
	prompt, err := attendPrompt(server.AgentSession{ID: "S1", RunID: "R1", Role: "qa"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.HasPrefix(prompt, "---") || !strings.Contains(prompt, "sentinel_session_open") ||
		!strings.Contains(prompt, "answer the Sentinel session S1 (role qa, run R1)") {
		t.Fatalf("prompt: %q", prompt)
	}
	if _, err := attendPrompt(server.AgentSession{ID: "S1", Role: "astronaut"}); err == nil {
		t.Fatal("an unknown role was given instructions")
	}
}

// TestHelperClaude stands in for Claude Code in the tests that run a process.
func TestHelperClaude(t *testing.T) {
	mode := os.Getenv("SENTINEL_ATTEND_HELPER")
	if mode == "" {
		return
	}
	switch mode {
	case "answer":
		for _, line := range []string{lineInit, lineOpen, lineOpened, lineCall, callAnswered("done"), lineSuccess} {
			fmt.Println(line)
		}
	case "silent":
		fmt.Println(lineInit)
		time.Sleep(time.Minute)
	}
	os.Exit(0)
}

func helperClaude(t *testing.T, mode string) *exec.Cmd {
	cmd := exec.Command(os.Args[0], "-test.run=^TestHelperClaude$")
	cmd.Env = append(os.Environ(), "SENTINEL_ATTEND_HELPER="+mode)
	return cmd
}

func TestAttendReadsTheAgentAsItRuns(t *testing.T) {
	out := runClaude(context.Background(), helperClaude(t, "answer"), "go", false)
	if out.Stop != stopAnswered {
		t.Fatalf("stop = %s, tail %q", out.Stop, out.Tail)
	}
}

func TestAttendStopsAnAgentThatWritesNothing(t *testing.T) {
	defer func(d time.Duration) { claudeSilence = d }(claudeSilence)
	claudeSilence = 300 * time.Millisecond
	start := time.Now()
	out := runClaude(context.Background(), helperClaude(t, "silent"), "go", false)
	if out.Stop != stopSilent || !out.Started {
		t.Fatalf("stop = %s, started %v", out.Stop, out.Started)
	}
	if took := time.Since(start); took > 30*time.Second {
		t.Fatalf("the silent agent was not stopped: %v", took)
	}
}

// fakeSessions lists the same sessions every time.
type fakeSessions struct{ sessions []server.AgentSession }

func (f fakeSessions) AgentSessions(context.Context, string) ([]server.AgentSession, error) {
	return f.sessions, nil
}

// fakeDriver answers each session with the outcomes given for it, in order,
// then with "answered".
type fakeDriver struct {
	mu       sync.Mutex
	outcomes map[string][]attendOutcome
	jobs     []attendJob
	running  int
	most     int
	hold     time.Duration
}

func (f *fakeDriver) Name() string { return "Claude Code" }

func (f *fakeDriver) Answer(ctx context.Context, job attendJob) attendOutcome {
	f.mu.Lock()
	f.jobs = append(f.jobs, job)
	f.running++
	if f.running > f.most {
		f.most = f.running
	}
	var out attendOutcome
	if queue := f.outcomes[job.Session.ID]; len(queue) > 0 {
		out, f.outcomes[job.Session.ID] = queue[0], queue[1:]
	} else {
		out = attendOutcome{Stop: stopAnswered, Started: true}
	}
	f.mu.Unlock()
	time.Sleep(f.hold)
	f.mu.Lock()
	f.running--
	f.mu.Unlock()
	return out
}

func (f *fakeDriver) jobsOf(id string) []attendJob {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []attendJob
	for _, j := range f.jobs {
		if j.Session.ID == id {
			out = append(out, j)
		}
	}
	return out
}

func sessions(ids ...string) []server.AgentSession {
	out := make([]server.AgentSession, 0, len(ids))
	for _, id := range ids {
		out = append(out, server.AgentSession{ID: id, RunID: "R", Role: "qa"})
	}
	return out
}

// attendFor runs the loop until done reports true, or fails the test.
func attendFor(t *testing.T, lister sessionLister, driver agentDriver, parallel int, done func() bool) (int, string) {
	t.Helper()
	defer func(p time.Duration) { attendPoll = p }(attendPoll)
	attendPoll = 5 * time.Millisecond
	var out bytes.Buffer
	loop := newAttendLoop(Env{Stdout: &out}, lister, driver, parallel)
	var mu sync.Mutex
	loop.out = writerFunc(func(p []byte) (int, error) { mu.Lock(); defer mu.Unlock(); return out.Write(p) })
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	go func() {
		for ctx.Err() == nil && !done() {
			time.Sleep(5 * time.Millisecond)
		}
		time.Sleep(50 * time.Millisecond)
		cancel()
	}()
	code := loop.run(ctx)
	mu.Lock()
	defer mu.Unlock()
	return code, out.String()
}

type writerFunc func([]byte) (int, error)

func (w writerFunc) Write(p []byte) (int, error) { return w(p) }

func TestAttendAnswersEachSessionOnceAndNoMoreAtOnceThanAsked(t *testing.T) {
	driver := &fakeDriver{hold: 30 * time.Millisecond}
	ids := []string{"S1", "S2", "S3", "S4", "S5"}
	code, out := attendFor(t, fakeSessions{sessions(ids...)}, driver, 2, func() bool {
		driver.mu.Lock()
		defer driver.mu.Unlock()
		return len(driver.jobs) == len(ids) && driver.running == 0
	})
	if code != ExitOK || !strings.Contains(out, "Sessions answered: 5.") {
		t.Fatalf("code %d, out:\n%s", code, out)
	}
	for _, id := range ids {
		if n := len(driver.jobsOf(id)); n != 1 {
			t.Errorf("%s was handed to the agent %d times", id, n)
		}
	}
	if driver.most > 2 {
		t.Errorf("%d sessions ran at once with --parallel 2", driver.most)
	}
}

func TestAttendContinuesAStoppedAgentAndLeavesItAfterThreeStops(t *testing.T) {
	driver := &fakeDriver{outcomes: map[string][]attendOutcome{
		"S1": {{Stop: stopEarly, Started: true}, {Stop: stopExited, Started: true}},
		"S2": {{Stop: stopErrored, Started: true, Tail: "Overloaded"}, {Stop: stopErrored, Started: true}, {Stop: stopErrored, Started: true, Tail: "Overloaded again"}},
	}}
	_, out := attendFor(t, fakeSessions{sessions("S1", "S2")}, driver, 2, func() bool {
		return len(driver.jobsOf("S1")) == 3 && len(driver.jobsOf("S2")) == 3
	})
	s1 := driver.jobsOf("S1")
	if s1[0].Resume || !s1[1].Resume || !strings.Contains(s1[1].Nudge, "not over") || s1[2].Nudge != "Continue where you left off." {
		t.Fatalf("S1 jobs: %+v", s1)
	}
	if s1[0].Conversation == "" || s1[1].Conversation != s1[0].Conversation {
		t.Fatalf("S1 was not continued in its own conversation: %+v", s1)
	}
	if !strings.Contains(out, "Answered the qa S1 of run R.") {
		t.Errorf("out:\n%s", out)
	}
	if !strings.Contains(out, "Left the qa S2 of run R after 3 stops (errored): Overloaded again") {
		t.Errorf("out:\n%s", out)
	}
	if n := len(driver.jobsOf("S2")); n != 3 {
		t.Errorf("S2 ran %d times", n)
	}
}

func TestAttendWaitsForThePlanToResetThenContinues(t *testing.T) {
	resets := time.Now().Add(150 * time.Millisecond)
	driver := &fakeDriver{outcomes: map[string][]attendOutcome{
		"S1": {{Stop: stopUsageLimit, Started: true, ResetsAt: resets}},
	}}
	_, out := attendFor(t, fakeSessions{sessions("S1")}, driver, 1, func() bool { return len(driver.jobsOf("S1")) == 2 })
	jobs := driver.jobsOf("S1")
	if len(jobs) != 2 || !jobs[1].Resume || jobs[1].Nudge != "Continue where you left off." {
		t.Fatalf("jobs: %+v", jobs)
	}
	if !strings.Contains(out, "Your plan reached its limit") {
		t.Errorf("out:\n%s", out)
	}
}

func TestAttendStopsWhenTheAgentIsNotSignedIn(t *testing.T) {
	driver := &fakeDriver{outcomes: map[string][]attendOutcome{"S1": {{Stop: stopNotSignedIn}}}}
	code, out := attendFor(t, fakeSessions{sessions("S1", "S2")}, driver, 1, func() bool { return false })
	if code != ExitFailed || !strings.Contains(out, "Claude Code is not signed in") {
		t.Fatalf("code %d, out:\n%s", code, out)
	}
	if n := len(driver.jobsOf("S2")); n > 1 {
		t.Errorf("S2 ran %d times after the agent was found signed out", n)
	}
}

func TestAttendConversationIDsAreNewForEachAttend(t *testing.T) {
	a := newAttendLoop(Env{}, nil, nil, 1)
	b := newAttendLoop(Env{}, nil, nil, 1)
	if a.conversationID("S1") != a.conversationID("S1") || a.conversationID("S1") == b.conversationID("S1") {
		t.Fatal("conversation ids must be stable within one attend and new across them")
	}
	if id := a.conversationID("S1"); len(id) != 36 || id[14] != '4' {
		t.Fatalf("not a UUID v4 layout: %s", id)
	}
}
