package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"sort"
	"strings"
	"sync"
)

// acpAgent is how one coding agent that speaks the Agent Client Protocol is
// started. The commands are the ones Orca's launch registry uses for each
// (read on 2026-11-29); `attend` adds nothing of its own to them.
type acpAgent struct {
	Name    string
	Label   string
	Command string
	Args    []string
	Env     []string
}

var acpAgents = []acpAgent{
	{Name: "copilot", Label: "GitHub Copilot", Command: "copilot", Args: []string{"--acp"}},
	{Name: "cursor", Label: "Cursor", Command: "cursor-agent", Args: []string{"--disable-auto-update", "acp"}},
	{Name: "opencode", Label: "OpenCode", Command: "opencode", Args: []string{"acp"},
		Env: []string{"OPENCODE_CLIENT=acp", "OPENCODE_ENABLE_QUESTION_TOOL=false"}},
	{Name: "grok", Label: "Grok", Command: "grok", Args: []string{"agent", "stdio"}},
	{Name: "qwen", Label: "Qwen Code", Command: "qwen", Args: []string{"--acp"}},
	{Name: "kimi", Label: "Kimi", Command: "kimi", Args: []string{"acp"}, Env: []string{"KIMI_CODE_NO_AUTO_UPDATE=1"}},
	{Name: "goose", Label: "Goose", Command: "goose", Args: []string{"acp"}},
	{Name: "cline", Label: "Cline", Command: "cline", Args: []string{"--acp"}, Env: []string{"CLINE_SESSION_BACKEND_MODE=local"}},
	{Name: "auggie", Label: "Auggie", Command: "auggie", Args: []string{"--acp"}},
	{Name: "codebuddy", Label: "CodeBuddy", Command: "codebuddy", Args: []string{"--acp"}},
	{Name: "kiro", Label: "Kiro", Command: "kiro-cli", Args: []string{"acp", "--agent-engine", "v3", "--auth-method", "cli"}},
	{Name: "droid", Label: "Droid", Command: "droid", Args: []string{"exec", "--output-format", "acp"},
		Env: []string{"DROID_DISABLE_AUTO_UPDATE=true", "FACTORY_DROID_AUTO_UPDATE_ENABLED=false"}},
	{Name: "devin", Label: "Devin", Command: "devin", Args: []string{"acp", "--process-model", "in-process"}},
	{Name: "hermes", Label: "Hermes", Command: "hermes", Args: []string{"acp"}},
	{Name: "kilo", Label: "Kilo", Command: "kilo", Args: []string{"acp"}, Env: []string{"KILO_ENABLE_QUESTION_TOOL=false"}},
	{Name: "antigravity", Label: "Antigravity", Command: "agy", Args: []string{"acp"}, Env: []string{"AGY_CLI_DISABLE_AUTO_UPDATE=true"}},
}

func acpAgentNamed(name string) (acpAgent, bool) {
	for _, a := range acpAgents {
		if a.Name == name {
			return a, true
		}
	}
	return acpAgent{}, false
}

// attendAgentNames is every agent `attend` can run, for its help and errors.
func attendAgentNames() []string {
	names := []string{"claude", "codex"}
	for _, a := range acpAgents {
		names = append(names, a.Name)
	}
	sort.Strings(names[2:])
	return names
}

// acpProtocolVersion is the version of the Agent Client Protocol spoken.
const acpProtocolVersion = 1

type acpDriver struct {
	agent    acpAgent
	exe      string
	sentinel string
	dir      string
	environ  []string
	version  string
	// prefix goes before the arguments; only a test sets it.
	prefix []string
}

func newACPDriver(env Env, agent acpAgent) (*acpDriver, error) {
	if env.Runner == nil {
		return nil, errors.New("no way to find the agent on this machine")
	}
	exe, err := env.Runner.LookPath(agent.Command)
	if err != nil {
		return nil, fmt.Errorf("%s is not installed on this machine (the command %s is not on the PATH)", agent.Label, agent.Command)
	}
	sentinel := env.Executable
	if sentinel == "" {
		sentinel = "sentinel"
	}
	dir, err := attendWorkDir(env)
	if err != nil {
		return nil, err
	}
	return &acpDriver{agent: agent, exe: exe, sentinel: sentinel, dir: dir, environ: os.Environ(), version: env.Build.Version}, nil
}

func (d *acpDriver) Name() string { return d.agent.Label }

func (d *acpDriver) Answer(ctx context.Context, job attendJob) attendOutcome {
	role, err := attendRole(job.Session.Role)
	if err != nil {
		return attendOutcome{Stop: stopNotStarted, Tail: err.Error()}
	}
	cmd := exec.Command(d.exe, append(append([]string{}, d.prefix...), d.agent.Args...)...)
	cmd.Dir = d.dir
	cmd.Env = append(append([]string{}, d.environ...), d.agent.Env...)
	state := &acpTurn{tools: map[string]string{}}
	out, stderr, silent := runRPCAgent(ctx, cmd, true,
		func(conn *rpcConn) {
			conn.onNotify = state.notify
			conn.onRequest = state.answer
		},
		func(ctx context.Context, conn *rpcConn) attendOutcome {
			return d.converse(ctx, conn, job, role, state)
		})
	if silent && out.Stop == stopExited {
		out.Stop = stopSilent
	}
	if out.Tail == "" {
		out.Tail = stderr
	}
	return out
}

// acpSentinelServer is Sentinel's MCP server as ACP's session/new takes it:
// the agent starts it, so nothing in the agent's own configuration changes.
func (d *acpDriver) acpSentinelServer() map[string]any {
	return map[string]any{"name": mcpServerName, "command": d.sentinel, "args": []string{"mcp"}, "env": []any{}}
}

func (d *acpDriver) converse(ctx context.Context, conn *rpcConn, job attendJob, role string, state *acpTurn) attendOutcome {
	initialized, err := conn.call(ctx, "initialize", map[string]any{
		"protocolVersion": acpProtocolVersion,
		// Nothing of this machine is offered: the work happens in Sentinel's
		// sandbox through the session's tools.
		"clientCapabilities": map[string]any{
			"fs":       map[string]any{"readTextFile": false, "writeTextFile": false},
			"terminal": false,
		},
		"clientInfo": map[string]any{"name": "sentinel-attend", "title": "Sentinel", "version": d.version},
	})
	if err != nil {
		return state.failedAt("initialize", err, false, "")
	}
	var caps struct {
		AgentCapabilities struct {
			LoadSession bool `json:"loadSession"`
		} `json:"agentCapabilities"`
	}
	_ = json.Unmarshal(initialized, &caps)
	session := map[string]any{"cwd": d.dir, "mcpServers": []any{d.acpSentinelServer()}}
	prompt := role + fmt.Sprintf("\n\nYour task: answer the Sentinel session %s (role %s, run %s). "+
		"Begin with sentinel_session_open and that session_id.\n", job.Session.ID, job.Session.Role, job.Session.RunID)
	sessionID := ""
	if job.Resume && job.Conversation != "" && caps.AgentCapabilities.LoadSession {
		session["sessionId"] = job.Conversation
		if _, err := conn.call(ctx, "session/load", session); err != nil {
			return state.failedAt("session/load", err, true, job.Conversation)
		}
		sessionID, prompt = job.Conversation, job.Nudge
	} else {
		created, err := conn.call(ctx, "session/new", session)
		if err != nil {
			return state.failedAt("session/new", err, false, "")
		}
		var made struct {
			SessionID string `json:"sessionId"`
		}
		if json.Unmarshal(created, &made) != nil || made.SessionID == "" {
			return attendOutcome{Stop: stopErrored, Tail: "the agent opened no session"}
		}
		sessionID = made.SessionID
	}
	answered, err := conn.call(ctx, "session/prompt", map[string]any{
		"sessionId": sessionID,
		"prompt":    []map[string]any{{"type": "text", "text": prompt}},
	})
	if err != nil {
		return state.failedAt("session/prompt", err, true, sessionID)
	}
	var result struct {
		StopReason string `json:"stopReason"`
	}
	_ = json.Unmarshal(answered, &result)
	return state.outcome(sessionID, result.StopReason)
}

// acpTurn is what one run of an ACP agent on a session said.
type acpTurn struct {
	mu         sync.Mutex
	tools      map[string]string // tool call id -> its title
	opened     bool
	openFailed bool
	over       attendStop
	tail       tailWriter
}

type acpUpdate struct {
	Update struct {
		Kind       string          `json:"sessionUpdate"`
		ToolCallID string          `json:"toolCallId"`
		Title      string          `json:"title"`
		Status     string          `json:"status"`
		Content    json.RawMessage `json:"content"`
		RawOutput  json.RawMessage `json:"rawOutput"`
	} `json:"update"`
}

// acpToolText is the text a tool call's content holds: ACP wraps it as
// {"type": "content", "content": {"type": "text", "text": ...}}.
func acpToolText(raw json.RawMessage) string {
	var items []struct {
		Type    string      `json:"type"`
		Content claudeBlock `json:"content"`
	}
	if json.Unmarshal(raw, &items) == nil {
		var parts []string
		for _, item := range items {
			if item.Content.Type == "text" {
				parts = append(parts, item.Content.Text)
			}
		}
		return strings.Join(parts, "")
	}
	var single claudeBlock
	if json.Unmarshal(raw, &single) == nil && single.Type == "text" {
		return single.Text
	}
	return ""
}

// acpSessionStatus finds the status a session tool answered in a tool's
// text, whatever the agent wrapped around it.
var acpSessionStatus = regexp.MustCompile(`"status"\s*:\s*"(done|expired|answered|running)"`)

func (t *acpTurn) notify(method string, params json.RawMessage) {
	if method != "session/update" {
		return
	}
	var p acpUpdate
	if json.Unmarshal(params, &p) != nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.tail.max == 0 {
		t.tail.max = claudeTailChars
	}
	u := p.Update
	switch u.Kind {
	case "agent_message_chunk":
		var block claudeBlock
		if json.Unmarshal(u.Content, &block) == nil && block.Type == "text" {
			t.tail.WriteString(block.Text)
		}
	case "tool_call", "tool_call_update":
		if u.Title != "" {
			t.tools[u.ToolCallID] = u.Title
		}
		title := t.tools[u.ToolCallID]
		if u.Status != "completed" && u.Status != "failed" {
			return
		}
		text := acpToolText(u.Content)
		if text == "" && len(u.RawOutput) > 0 {
			text = string(u.RawOutput)
		}
		switch {
		case strings.Contains(title, "sentinel_session_open"):
			if u.Status == "failed" {
				t.openFailed = true
			} else {
				t.opened = true
			}
		case strings.Contains(title, "sentinel_session_call") && u.Status == "completed":
			if m := acpSessionStatus.FindStringSubmatch(text); m != nil {
				switch m[1] {
				case "done":
					t.over = stopAnswered
				case "expired":
					t.over = stopExpired
				}
			}
		}
	}
}

// answer grants the session's own tools and nothing else: the agent asks
// before it runs a tool, and nobody else is there to answer.
func (t *acpTurn) answer(method string, params json.RawMessage) (any, *rpcError) {
	if method != "session/request_permission" {
		return nil, &rpcError{Code: -32601, Message: "sentinel attend does not answer " + method}
	}
	var ask struct {
		ToolCall struct {
			ToolCallID string `json:"toolCallId"`
			Title      string `json:"title"`
		} `json:"toolCall"`
		Options []struct {
			OptionID string `json:"optionId"`
			Kind     string `json:"kind"`
		} `json:"options"`
	}
	if json.Unmarshal(params, &ask) != nil {
		return map[string]any{"outcome": map[string]any{"outcome": "cancelled"}}, nil
	}
	t.mu.Lock()
	title := ask.ToolCall.Title
	if title == "" {
		title = t.tools[ask.ToolCall.ToolCallID]
	}
	t.mu.Unlock()
	want := "reject_once"
	if strings.Contains(title, "sentinel_session_open") || strings.Contains(title, "sentinel_session_call") {
		want = "allow_once"
	}
	for _, option := range ask.Options {
		if option.Kind == want {
			return map[string]any{"outcome": map[string]any{"outcome": "selected", "optionId": option.OptionID}}, nil
		}
	}
	return map[string]any{"outcome": map[string]any{"outcome": "cancelled"}}, nil
}

// Words agents use when the user's plan or quota stops them.
var acpLimitText = regexp.MustCompile(`(?i)(usage limit|rate limit|quota|you(?:'|’)ve hit your (?:[\w-]+ )*limit\b)`)

func (t *acpTurn) failedAt(step string, err error, started bool, sessionID string) attendOutcome {
	text := fmt.Sprintf("the agent refused %s: %v", step, err)
	out := attendOutcome{Started: started, Conversation: sessionID, Tail: text}
	var rpc *rpcError
	lower := strings.ToLower(err.Error())
	switch {
	case errors.Is(err, errRPCClosed):
		out.Stop = stopExited
	case strings.Contains(lower, "auth") || strings.Contains(lower, "login") || (errors.As(err, &rpc) && rpc.Code == -32000):
		out.Stop = stopNotSignedIn
	case acpLimitText.MatchString(err.Error()):
		out.Stop = stopUsageLimit
	default:
		out.Stop = stopErrored
	}
	return out
}

func (t *acpTurn) outcome(sessionID, stopReason string) attendOutcome {
	t.mu.Lock()
	defer t.mu.Unlock()
	out := attendOutcome{Started: true, Conversation: sessionID, Tail: t.tail.String()}
	switch {
	case t.over != "":
		out.Stop = t.over
	case t.openFailed && !t.opened:
		out.Stop = stopUnavailable
	case stopReason == "end_turn":
		out.Stop = stopEarly
	case acpLimitText.MatchString(out.Tail):
		out.Stop = stopUsageLimit
	default:
		out.Stop = stopErrored
	}
	return out
}
