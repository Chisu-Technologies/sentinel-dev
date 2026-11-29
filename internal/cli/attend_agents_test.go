package cli

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Chisu-Technologies/sentinel-dev/internal/server"
)

// The fake agents below answer with the message shapes Orca's clients read
// from Codex's app-server and from ACP agents (stablyai/orca, read on
// 2026-11-29): thread/start answers {"thread": {"id": ...}}, an MCP tool call
// is an item of type "mcpToolCall" whose result holds text content, a turn
// ends with turn/completed, a plan's limit is codexErrorInfo
// "usageLimitExceeded"; ACP's session/new takes mcpServers, its tool results
// come in session/update, and a missing sign-in is error -32000
// "Authentication required" (Orca's recording of grok 1.0.70).

type fakeLine = map[string]any

// fakeAgent is a scripted peer on this process's standard streams.
type fakeAgent struct {
	in   *bufio.Scanner
	seen []fakeLine
}

func newFakeAgent() *fakeAgent {
	in := bufio.NewScanner(os.Stdin)
	in.Buffer(make([]byte, 1024*1024), 16*1024*1024)
	return &fakeAgent{in: in}
}

func (f *fakeAgent) send(m fakeLine) {
	data, _ := json.Marshal(m)
	fmt.Println(string(data))
}

// next reads the next message from attend; it exits when attend is gone.
func (f *fakeAgent) next() fakeLine {
	if !f.in.Scan() {
		os.Exit(0)
	}
	var m fakeLine
	_ = json.Unmarshal(f.in.Bytes(), &m)
	f.seen = append(f.seen, m)
	return m
}

// expect reads until a request named method, which it returns.
func (f *fakeAgent) expect(method string) fakeLine {
	for {
		m := f.next()
		if m["method"] == method {
			return m
		}
	}
}

func (f *fakeAgent) reply(req fakeLine, result any) {
	f.send(fakeLine{"id": req["id"], "result": result})
}

func (f *fakeAgent) fail(req fakeLine, code int, message string) {
	f.send(fakeLine{"id": req["id"], "error": fakeLine{"code": code, "message": message}})
}

// ask sends a request to attend and returns its answer.
func (f *fakeAgent) ask(method string, params any) fakeLine {
	f.send(fakeLine{"id": "srv-1", "method": method, "params": params})
	for {
		m := f.next()
		if m["id"] == "srv-1" && m["method"] == nil {
			return m
		}
	}
}

func mcpCall(tool, text string) fakeLine {
	return fakeLine{"method": "item/completed", "params": fakeLine{"item": fakeLine{
		"type": "mcpToolCall", "server": "sentinel", "tool": tool,
		"result": fakeLine{"content": []fakeLine{{"type": "text", "text": text}}},
	}}}
}

func TestHelperAgent(t *testing.T) {
	mode := os.Getenv("SENTINEL_ATTEND_AGENT")
	if mode == "" {
		return
	}
	f := newFakeAgent()
	switch mode {
	case "codex-answers", "codex-limit", "codex-resume":
		init := f.expect("initialize")
		f.reply(init, fakeLine{})
		if mode == "codex-resume" {
			resume := f.expect("thread/resume")
			params, _ := resume["params"].(map[string]any)
			if params["threadId"] != "thr-1" {
				f.fail(resume, -32600, "no such thread")
				os.Exit(0)
			}
			f.reply(resume, fakeLine{"thread": fakeLine{"id": "thr-1"}})
		} else {
			start := f.expect("thread/start")
			params, _ := start["params"].(map[string]any)
			if params["approvalPolicy"] != "never" || params["sandbox"] != "read-only" ||
				!strings.Contains(fmt.Sprint(params["developerInstructions"]), "sentinel_session_open") {
				f.fail(start, -32600, fmt.Sprintf("unexpected thread settings %v", params))
				os.Exit(0)
			}
			f.reply(start, fakeLine{"thread": fakeLine{"id": "thr-1"}})
		}
		turn := f.expect("turn/start")
		f.reply(turn, fakeLine{"turn": fakeLine{"id": "turn-1"}})
		if mode == "codex-limit" {
			f.send(fakeLine{"method": "turn/completed", "params": fakeLine{"threadId": "thr-1", "turn": fakeLine{
				"id": "turn-1", "status": "failed",
				"error": fakeLine{"message": "You've hit your usage limit. Try again later.", "codexErrorInfo": "usageLimitExceeded"},
			}}})
			break
		}
		approval := f.ask("mcpServer/elicitation/request", fakeLine{
			"serverName": "sentinel", "_meta": fakeLine{"codex_approval_kind": "mcp_tool_call"},
		})
		result, _ := approval["result"].(map[string]any)
		if result["action"] != "accept" {
			f.send(fakeLine{"method": "turn/completed", "params": fakeLine{"turn": fakeLine{"status": "failed"}}})
			break
		}
		f.send(mcpCall("sentinel_session_open", `{"token": "t", "instructions": "do it"}`))
		f.send(mcpCall("sentinel_session_call", `{"status": "done", "call": 3}`))
		f.send(fakeLine{"method": "turn/completed", "params": fakeLine{"turn": fakeLine{"id": "turn-1", "status": "completed"}}})
	case "acp-answers", "acp-auth":
		init := f.expect("initialize")
		f.reply(init, fakeLine{"protocolVersion": 1, "agentCapabilities": fakeLine{"loadSession": true}})
		created := f.expect("session/new")
		if mode == "acp-auth" {
			f.fail(created, -32000, "Authentication required")
			break
		}
		params, _ := created["params"].(map[string]any)
		servers, _ := params["mcpServers"].([]any)
		if len(servers) != 1 || servers[0].(map[string]any)["name"] != "sentinel" {
			f.fail(created, -32600, "Sentinel's MCP server is missing")
			break
		}
		f.reply(created, fakeLine{"sessionId": "acp-1"})
		prompt := f.expect("session/prompt")
		update := func(u fakeLine) {
			f.send(fakeLine{"method": "session/update", "params": fakeLine{"sessionId": "acp-1", "update": u}})
		}
		// A tool of the agent's own is refused; the session's tools are allowed.
		update(fakeLine{"sessionUpdate": "tool_call", "toolCallId": "tc0", "title": "Bash", "status": "pending"})
		denied := f.ask("session/request_permission", fakeLine{"toolCall": fakeLine{"toolCallId": "tc0"}, "options": []fakeLine{
			{"optionId": "yes", "kind": "allow_once"}, {"optionId": "no", "kind": "reject_once"},
		}})
		if fmt.Sprint(denied["result"]) != "map[outcome:map[optionId:no outcome:selected]]" {
			f.reply(prompt, fakeLine{"stopReason": "refusal"})
			break
		}
		update(fakeLine{"sessionUpdate": "tool_call", "toolCallId": "tc1", "title": "mcp__sentinel__sentinel_session_open", "status": "pending"})
		allowed := f.ask("session/request_permission", fakeLine{"toolCall": fakeLine{"toolCallId": "tc1"}, "options": []fakeLine{
			{"optionId": "yes", "kind": "allow_once"}, {"optionId": "no", "kind": "reject_once"},
		}})
		if fmt.Sprint(allowed["result"]) != "map[outcome:map[optionId:yes outcome:selected]]" {
			f.reply(prompt, fakeLine{"stopReason": "refusal"})
			break
		}
		update(fakeLine{"sessionUpdate": "tool_call_update", "toolCallId": "tc1", "status": "completed"})
		update(fakeLine{"sessionUpdate": "tool_call", "toolCallId": "tc2", "title": "sentinel_session_call (sentinel MCP server)", "status": "pending"})
		update(fakeLine{"sessionUpdate": "tool_call_update", "toolCallId": "tc2", "status": "completed", "content": []fakeLine{
			{"type": "content", "content": fakeLine{"type": "text", "text": `{"status": "done", "call": 4}`}},
		}})
		f.reply(prompt, fakeLine{"stopReason": "end_turn"})
	}
	// Wait for attend to close the connection.
	for f.in.Scan() {
	}
	os.Exit(0)
}

func helperAgentPrefix(t *testing.T, mode string) []string {
	t.Setenv("SENTINEL_ATTEND_AGENT", mode)
	return []string{"-test.run=^TestHelperAgent$", "--"}
}

func codexJob(resume bool) attendJob {
	job := attendJob{Session: server.AgentSession{ID: "S1", RunID: "R1", Role: "qa"}}
	if resume {
		job.Resume, job.Conversation, job.Nudge = true, "thr-1", "Continue where you left off."
	}
	return job
}

func testCodexDriver(t *testing.T, mode string) *codexDriver {
	return &codexDriver{exe: os.Args[0], prefix: helperAgentPrefix(t, mode), sentinel: "sentinel", dir: t.TempDir(), environ: os.Environ()}
}

func answerWithin(t *testing.T, d agentDriver, job attendJob) attendOutcome {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return d.Answer(ctx, job)
}

func TestCodexAnswersASessionThroughItsAppServer(t *testing.T) {
	out := answerWithin(t, testCodexDriver(t, "codex-answers"), codexJob(false))
	if out.Stop != stopAnswered || out.Conversation != "thr-1" || !out.Started {
		t.Fatalf("outcome %+v", out)
	}
}

func TestCodexAtThePlansLimitSaysSo(t *testing.T) {
	out := answerWithin(t, testCodexDriver(t, "codex-limit"), codexJob(false))
	if out.Stop != stopUsageLimit || out.Conversation != "thr-1" {
		t.Fatalf("outcome %+v", out)
	}
}

func TestCodexContinuesItsOwnThread(t *testing.T) {
	out := answerWithin(t, testCodexDriver(t, "codex-resume"), codexJob(true))
	if out.Stop != stopAnswered {
		t.Fatalf("outcome %+v", out)
	}
}

func TestCodexGetsSentinelsServerWithoutTouchingItsConfiguration(t *testing.T) {
	args, err := codexArgs(`C:\Users\someone\AppData\Local\Programs\sentinel\sentinel.exe`)
	if err != nil {
		t.Fatal(err)
	}
	line := strings.Join(args, " ")
	for _, want := range []string{
		`-c mcp_servers.sentinel.command='C:\Users\someone\AppData\Local\Programs\sentinel\sentinel.exe'`,
		"-c mcp_servers.sentinel.args=['mcp']",
		"'APPDATA'", "'SENTINEL_URL'",
	} {
		if !strings.Contains(line, want) {
			t.Errorf("%q is missing from %q", want, line)
		}
	}
	if args[len(args)-1] != "app-server" {
		t.Errorf("app-server must come last: %q", line)
	}
	if _, err := codexArgs(`C:\it's\sentinel.exe`); err == nil {
		t.Error("a path with a quote cannot be a TOML literal string and must be refused")
	}
	env := strings.Join(codexEnviron([]string{"PATH=/bin", "OPENAI_API_KEY=k", "codex_api_key=k"}), "|")
	if env != "PATH=/bin" {
		t.Errorf("environment %q", env)
	}
}

func testACPDriver(t *testing.T, mode string) *acpDriver {
	agent, _ := acpAgentNamed("copilot")
	return &acpDriver{agent: agent, exe: os.Args[0], prefix: helperAgentPrefix(t, mode), sentinel: "sentinel", dir: t.TempDir(), environ: os.Environ()}
}

func TestAnACPAgentAnswersASessionWithOnlyTheSessionsTools(t *testing.T) {
	out := answerWithin(t, testACPDriver(t, "acp-answers"), codexJob(false))
	if out.Stop != stopAnswered || out.Conversation != "acp-1" {
		t.Fatalf("outcome %+v", out)
	}
}

func TestAnACPAgentThatIsNotSignedInStopsAttend(t *testing.T) {
	out := answerWithin(t, testACPDriver(t, "acp-auth"), codexJob(false))
	if out.Stop != stopNotSignedIn {
		t.Fatalf("outcome %+v", out)
	}
}

func TestAttendKnowsTheAgentsOrcaDrives(t *testing.T) {
	names := strings.Join(attendAgentNames(), " ")
	for _, want := range []string{"claude", "codex", "copilot", "cursor", "opencode", "grok", "qwen", "goose", "kiro", "droid"} {
		if !strings.Contains(names, want) {
			t.Errorf("%s is missing from %s", want, names)
		}
	}
	if _, err := newAttendDriver(Env{}, "astronaut", ""); err == nil || !strings.Contains(err.Error(), "use one of") {
		t.Errorf("an unknown agent: %v", err)
	}
	if _, err := newAttendDriver(Env{}, "copilot", "some-model"); err == nil || !strings.Contains(err.Error(), "--model") {
		t.Errorf("a model for an ACP agent: %v", err)
	}
}
