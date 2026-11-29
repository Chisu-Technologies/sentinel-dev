package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"sync"
	"time"
)

// codexKeyVariables are taken out of Codex's environment, as the keys are out
// of Claude Code's: with one set, Codex would bill it instead of the user's
// ChatGPT plan.
var codexKeyVariables = []string{"OPENAI_API_KEY", "CODEX_API_KEY"}

// codexForwardedVariables are given to Sentinel's MCP server through Codex:
// Codex starts a stdio server with only a fixed list of its own variables
// plus the ones named in env_vars (Codex 0.47.0 and later), and `sentinel
// mcp` needs these to find the sign-in of `sentinel login`.
var codexForwardedVariables = []string{
	"APPDATA", "LOCALAPPDATA", "USERPROFILE", "HOME", "XDG_CONFIG_HOME", "SENTINEL_URL", "SENTINEL_API_KEY",
}

// codexDriver runs Codex, the user's own installation and ChatGPT sign-in,
// through `codex app-server`: the JSON-RPC protocol Codex's own editors use,
// one message per line on its standard streams.
type codexDriver struct {
	exe      string
	sentinel string
	model    string
	dir      string
	environ  []string
	version  string
	// prefix goes before the arguments; only a test sets it.
	prefix []string
}

func newCodexDriver(env Env, model string) (*codexDriver, error) {
	if env.Runner == nil {
		return nil, errors.New("no way to find Codex on this machine")
	}
	exe, err := env.Runner.LookPath("codex")
	if err != nil {
		return nil, errors.New("Codex is not installed on this machine (the command codex is not on the PATH)")
	}
	sentinel := env.Executable
	if sentinel == "" {
		sentinel = "sentinel"
	}
	dir, err := attendWorkDir(env)
	if err != nil {
		return nil, err
	}
	return &codexDriver{
		exe: exe, sentinel: sentinel, model: model, dir: dir, environ: os.Environ(), version: env.Build.Version,
	}, nil
}

func (d *codexDriver) Name() string { return "Codex" }

// tomlLiteral is value as a TOML literal string. Windows shells mangle the
// double quotes of a basic string on their way to Codex, so a value that
// cannot be a literal string ('…') is refused.
func tomlLiteral(value string) (string, error) {
	for _, r := range value {
		if r == '\'' || (r < 0x20 && r != '\t') || r == 0x7f {
			return "", fmt.Errorf("%q cannot be passed to Codex as a TOML literal string", value)
		}
	}
	return "'" + value + "'", nil
}

// codexArgs is the command line: Sentinel's MCP server as `-c` overrides,
// which add to the user's own servers instead of replacing them, then
// app-server. The session's instructions and permissions go on the thread.
func codexArgs(sentinel string) ([]string, error) {
	command, err := tomlLiteral(sentinel)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(codexForwardedVariables))
	for _, name := range codexForwardedVariables {
		names = append(names, "'"+name+"'")
	}
	key := "mcp_servers." + mcpServerName
	return []string{
		"-c", key + ".command=" + command,
		"-c", key + ".args=['mcp']",
		"-c", key + ".env_vars=[" + strings.Join(names, ",") + "]",
		"app-server",
	}, nil
}

func codexEnviron(environ []string) []string {
	out := make([]string, 0, len(environ))
	for _, kv := range environ {
		name, _, _ := strings.Cut(kv, "=")
		drop := false
		for _, key := range codexKeyVariables {
			drop = drop || strings.EqualFold(name, key)
		}
		if !drop {
			out = append(out, kv)
		}
	}
	return out
}

func (d *codexDriver) Answer(ctx context.Context, job attendJob) attendOutcome {
	role, err := attendRole(job.Session.Role)
	if err != nil {
		return attendOutcome{Stop: stopNotStarted, Tail: err.Error()}
	}
	args, err := codexArgs(d.sentinel)
	if err != nil {
		return attendOutcome{Stop: stopNotStarted, Tail: err.Error()}
	}
	cmd := exec.Command(d.exe, append(append([]string{}, d.prefix...), args...)...)
	cmd.Dir = d.dir
	cmd.Env = codexEnviron(d.environ)
	// Codex names its own threads: a new one is known once thread/start answers.
	state := &codexTurn{started: job.Resume}
	if job.Resume {
		state.conversation = job.Conversation
	}
	out, stderr, silent := runRPCAgent(ctx, cmd, false,
		func(conn *rpcConn) {
			conn.onNotify = state.notify
			conn.onRequest = codexAnswerRequest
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

// codexPermissions keep Codex to the session's tools: it reads nothing it
// needs from this machine, so its sandbox is read-only, and nobody is there
// to approve a command.
var codexPermissions = map[string]any{"approvalPolicy": "never", "sandbox": "read-only"}

func (d *codexDriver) converse(ctx context.Context, conn *rpcConn, job attendJob, role string, state *codexTurn) attendOutcome {
	if _, err := conn.call(ctx, "initialize", map[string]any{
		"clientInfo":   map[string]any{"name": "sentinel_attend", "title": "Sentinel", "version": d.version},
		"capabilities": map[string]any{"experimentalApi": true},
	}); err != nil {
		return state.failedAt("initialize", err)
	}
	if err := conn.notify("initialized", nil); err != nil {
		return state.failedAt("initialized", err)
	}
	thread := map[string]any{"cwd": d.dir}
	for k, v := range codexPermissions {
		thread[k] = v
	}
	method := "thread/start"
	prompt := fmt.Sprintf("Answer the Sentinel session %s (role %s, run %s). Begin with sentinel_session_open and that session_id.",
		job.Session.ID, job.Session.Role, job.Session.RunID)
	if job.Resume && job.Conversation != "" {
		method = "thread/resume"
		thread["threadId"] = job.Conversation
		thread["excludeTurns"] = true
		prompt = job.Nudge
	} else {
		thread["threadSource"] = "user"
		thread["developerInstructions"] = role
		if d.model != "" {
			thread["model"] = d.model
		}
	}
	opened, err := conn.call(ctx, method, thread)
	if err != nil {
		return state.failedAt(method, err)
	}
	if id := codexThreadID(opened); id != "" {
		state.setConversation(id)
	}
	if state.conversationID() == "" {
		return attendOutcome{Stop: stopErrored, Tail: "Codex opened no thread"}
	}
	if _, err := conn.call(ctx, "turn/start", map[string]any{
		"threadId":            state.conversationID(),
		"clientUserMessageId": fmt.Sprintf("%s-%x", job.Session.ID, time.Now().UnixNano()),
		"input":               []map[string]any{{"type": "text", "text": prompt}},
	}); err != nil {
		return state.failedAt("turn/start", err)
	}
	select {
	case <-state.doneChan():
	case <-ctx.Done():
	}
	return state.outcome()
}

func codexThreadID(raw json.RawMessage) string {
	var opened struct {
		Thread *struct {
			ID string `json:"id"`
		} `json:"thread"`
		ThreadID string `json:"threadId"`
	}
	if json.Unmarshal(raw, &opened) != nil {
		return ""
	}
	if opened.Thread != nil && opened.Thread.ID != "" {
		return opened.Thread.ID
	}
	return opened.ThreadID
}

// codexAnswerRequest answers what Codex asks of its client. Measured in
// Orca's client: an MCP tool call is approved through an elicitation whose
// _meta names it ("codex_approval_kind": "mcp_tool_call"); only Sentinel's
// own server is approved. Commands and file changes are declined: the work
// happens in Sentinel's sandbox, never on this machine.
func codexAnswerRequest(method string, params json.RawMessage) (any, *rpcError) {
	switch method {
	case "mcpServer/elicitation/request":
		var ask struct {
			ServerName string `json:"serverName"`
			Meta       struct {
				Kind string `json:"codex_approval_kind"`
			} `json:"_meta"`
		}
		_ = json.Unmarshal(params, &ask)
		if ask.Meta.Kind == "mcp_tool_call" && ask.ServerName == mcpServerName {
			return map[string]any{"action": "accept", "content": nil, "_meta": map[string]any{"persist": "session"}}, nil
		}
		return map[string]any{"action": "decline", "content": nil, "_meta": nil}, nil
	case "item/commandExecution/requestApproval", "item/fileChange/requestApproval":
		return map[string]any{"decision": "decline"}, nil
	}
	return nil, &rpcError{Code: -32000, Message: "sentinel attend does not answer " + method}
}

// codexTurn is what one run of Codex on a session said, from its
// notifications.
type codexTurn struct {
	mu           sync.Mutex
	conversation string
	started      bool
	opened       bool
	openFailed   bool
	over         attendStop
	status       string
	errorInfo    string
	httpStatus   int
	errorText    string
	done         chan struct{}
	finished     bool
	tail         tailWriter
}

func (t *codexTurn) doneChan() chan struct{} {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.done == nil {
		t.done = make(chan struct{})
	}
	return t.done
}

func (t *codexTurn) setConversation(id string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.conversation, t.started = id, true
}

func (t *codexTurn) conversationID() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.conversation
}

type codexError struct {
	Message        string          `json:"message"`
	CodexErrorInfo json.RawMessage `json:"codexErrorInfo"`
}

// codexErrorKind reads codexErrorInfo, which Codex versions write as a string
// or as an object of one member.
func codexErrorKind(raw json.RawMessage) (string, int) {
	var bare string
	if json.Unmarshal(raw, &bare) == nil {
		return bare, 0
	}
	var variants map[string]struct {
		HTTPStatusCode int `json:"httpStatusCode"`
	}
	if json.Unmarshal(raw, &variants) != nil {
		return "", 0
	}
	for name, fields := range variants {
		return name, fields.HTTPStatusCode
	}
	return "", 0
}

func (t *codexTurn) notify(method string, params json.RawMessage) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.tail.max == 0 {
		t.tail.max = claudeTailChars
	}
	switch method {
	case "item/completed":
		var p struct {
			Item struct {
				Type   string `json:"type"`
				Server string `json:"server"`
				Tool   string `json:"tool"`
				Text   string `json:"text"`
				Result *struct {
					Content []claudeBlock `json:"content"`
				} `json:"result"`
				Error *struct {
					Message string `json:"message"`
				} `json:"error"`
			} `json:"item"`
		}
		if json.Unmarshal(params, &p) != nil {
			return
		}
		item := p.Item
		if item.Type == "agentMessage" && item.Text != "" {
			t.tail.WriteString(item.Text + "\n")
		}
		if item.Type != "mcpToolCall" || item.Server != mcpServerName {
			return
		}
		text := ""
		if item.Result != nil {
			for _, b := range item.Result.Content {
				if b.Type == "text" {
					text += b.Text
				}
			}
		}
		failed := item.Error != nil
		switch item.Tool {
		case "sentinel_session_open":
			if failed {
				t.openFailed = true
			} else {
				t.opened = true
			}
		case "sentinel_session_call":
			var answer struct {
				Status string `json:"status"`
			}
			if !failed && json.Unmarshal([]byte(text), &answer) == nil {
				switch answer.Status {
				case "done":
					t.over = stopAnswered
				case "expired":
					t.over = stopExpired
				}
			}
		}
	case "error":
		var p struct {
			Error     codexError `json:"error"`
			WillRetry bool       `json:"willRetry"`
		}
		if json.Unmarshal(params, &p) == nil && !p.WillRetry {
			t.noteError(p.Error)
		}
	case "turn/completed":
		var p struct {
			Turn struct {
				Status string      `json:"status"`
				Error  *codexError `json:"error"`
			} `json:"turn"`
		}
		if json.Unmarshal(params, &p) != nil {
			return
		}
		t.status = p.Turn.Status
		if p.Turn.Error != nil {
			t.noteError(*p.Turn.Error)
		}
		if !t.finished {
			t.finished = true
			if t.done == nil {
				t.done = make(chan struct{})
			}
			close(t.done)
		}
	}
}

func (t *codexTurn) noteError(e codexError) {
	kind, status := codexErrorKind(e.CodexErrorInfo)
	if kind != "" {
		t.errorInfo, t.httpStatus = kind, status
	}
	if e.Message != "" {
		t.errorText = e.Message
		t.tail.WriteString(e.Message + "\n")
	}
}

// Codex's text when the plan's limit is reached: "try again at 3:05 PM.", in
// this machine's time, to the minute (as Orca reads it).
var codexTryAgainAt = regexp.MustCompile(`(?i)\btry again at (\d{1,2}):(\d{2}) ([ap]m)\.`)

func codexResetFromText(text string, now time.Time) time.Time {
	m := codexTryAgainAt.FindStringSubmatch(text)
	if m == nil {
		return time.Time{}
	}
	var hour, minute int
	fmt.Sscanf(m[1], "%d", &hour)
	fmt.Sscanf(m[2], "%d", &minute)
	if hour < 1 || hour > 12 || minute > 59 {
		return time.Time{}
	}
	hour %= 12
	if strings.EqualFold(m[3], "pm") {
		hour += 12
	}
	at := time.Date(now.Year(), now.Month(), now.Day(), hour, minute, 0, 0, now.Location()).Add(time.Minute)
	if !at.After(now) {
		return time.Time{}
	}
	return at
}

func (t *codexTurn) failedAt(step string, err error) attendOutcome {
	t.mu.Lock()
	started := t.started
	t.mu.Unlock()
	text := fmt.Sprintf("Codex refused %s: %v", step, err)
	if strings.Contains(strings.ToLower(err.Error()), "login") || strings.Contains(strings.ToLower(err.Error()), "unauthorized") {
		return attendOutcome{Stop: stopNotSignedIn, Started: started, Tail: text}
	}
	if errors.Is(err, errRPCClosed) {
		return attendOutcome{Stop: stopExited, Started: started, Tail: text}
	}
	return attendOutcome{Stop: stopErrored, Started: started, Tail: text}
}

func (t *codexTurn) outcome() attendOutcome {
	t.mu.Lock()
	defer t.mu.Unlock()
	out := attendOutcome{Started: t.started, Conversation: t.conversation, Tail: t.tail.String()}
	switch {
	case t.over != "":
		out.Stop = t.over
	case t.openFailed && !t.opened:
		out.Stop = stopUnavailable
	case t.errorInfo == "usageLimitExceeded":
		out.Stop, out.ResetsAt = stopUsageLimit, codexResetFromText(t.errorText, time.Now())
	case t.errorInfo == "unauthorized" || t.httpStatus == 401:
		out.Stop = stopNotSignedIn
	case !t.finished:
		out.Stop = stopExited
	case t.status == "completed":
		out.Stop = stopEarly
	default:
		out.Stop = stopErrored
	}
	return out
}
