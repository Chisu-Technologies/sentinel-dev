package cli

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// How long Claude Code may write nothing before `attend` stops it. A session
// tool waits up to sessionCallWait for a running tool, so this is well past
// that. A variable so tests can shorten it.
var claudeSilence = 20 * time.Minute

// claudeTailChars is how much of what the agent wrote is kept to tell the
// person why it stopped.
const claudeTailChars = 2000

// claudeKeyVariables are taken out of the agent's environment: with one of
// them set, Claude Code would bill that key instead of the user's plan, which
// is what `attend` is for.
var claudeKeyVariables = []string{
	"ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN", "CLAUDE_CODE_OAUTH_TOKEN", "AWS_BEARER_TOKEN_BEDROCK",
}

// The session tools, as Claude Code names them when the MCP server is called
// "sentinel".
var claudeSessionTools = []string{
	"mcp__" + mcpServerName + "__sentinel_session_open",
	"mcp__" + mcpServerName + "__sentinel_session_call",
}

// claudeDriver runs Claude Code, the user's own installation and sign-in,
// without a terminal, on one session at a time.
type claudeDriver struct {
	exe      string
	sentinel string
	model    string
	dir      string
	environ  []string
}

func newClaudeDriver(env Env, model string) (*claudeDriver, error) {
	runner := env.Runner
	if runner == nil {
		return nil, errors.New("no way to find Claude Code on this machine")
	}
	exe, err := runner.LookPath("claude")
	if err != nil {
		return nil, errors.New("Claude Code is not installed on this machine (the command claude is not on the PATH)")
	}
	sentinel := env.Executable
	if sentinel == "" {
		sentinel = "sentinel"
	}
	dir, err := attendWorkDir(env)
	if err != nil {
		return nil, err
	}
	return &claudeDriver{exe: exe, sentinel: sentinel, model: model, dir: dir, environ: os.Environ()}, nil
}

func (d *claudeDriver) Name() string { return "Claude Code" }

// claudeArgs is the command line of one run on a session. Measured on Claude
// Code 2.1.159: with tool search off the session tools are loaded before the
// first turn, so the agent needs no tool of its own; "dontAsk" refuses any
// other tool instead of asking a person who is not there; and only the
// folder's own settings are read, of which an empty folder has none, so the
// user's plugins and hooks stay out of it.
func claudeArgs(job attendJob, model, mcpConfig string) []string {
	args := []string{
		"-p", "--output-format", "stream-json", "--verbose",
		"--tools", "ToolSearch",
		"--setting-sources", "local",
		"--strict-mcp-config", "--mcp-config", mcpConfig,
		"--permission-mode", "dontAsk",
		"--allowedTools", strings.Join(claudeSessionTools, ","),
	}
	if job.Resume {
		args = append(args, "--resume", job.Conversation)
	} else {
		args = append(args, "--session-id", job.Conversation)
	}
	if model != "" {
		args = append(args, "--model", model)
	}
	return args
}

// claudeEnviron is the agent's environment: the user's own, without the keys
// that would replace their plan, and with tool search off (see claudeArgs).
func claudeEnviron(environ []string) []string {
	out := make([]string, 0, len(environ)+1)
	for _, kv := range environ {
		name, _, _ := strings.Cut(kv, "=")
		drop := strings.EqualFold(name, "ENABLE_TOOL_SEARCH")
		for _, key := range claudeKeyVariables {
			drop = drop || strings.EqualFold(name, key)
		}
		if !drop {
			out = append(out, kv)
		}
	}
	return append(out, "ENABLE_TOOL_SEARCH=false")
}

func (d *claudeDriver) Answer(ctx context.Context, job attendJob) attendOutcome {
	prompt := job.Nudge
	if !job.Resume {
		first, err := attendPrompt(job.Session)
		if err != nil {
			return attendOutcome{Stop: stopNotStarted, Tail: err.Error()}
		}
		prompt = first
	}
	config, err := d.mcpConfig(job.Conversation)
	if err != nil {
		return attendOutcome{Stop: stopNotStarted, Tail: err.Error()}
	}
	defer os.Remove(config)
	cmd := exec.Command(d.exe, claudeArgs(job, d.model, config)...)
	cmd.Dir = d.dir
	cmd.Env = claudeEnviron(d.environ)
	return runClaude(ctx, cmd, prompt, job.Resume)
}

// mcpConfig writes the one MCP server the agent gets, this command's own, to
// a file only the user can read.
func (d *claudeDriver) mcpConfig(conversation string) (string, error) {
	data, err := json.Marshal(map[string]any{
		"mcpServers": map[string]any{
			mcpServerName: map[string]any{"command": d.sentinel, "args": []string{"mcp"}},
		},
	})
	if err != nil {
		return "", err
	}
	path := filepath.Join(d.dir, "mcp-"+conversation+".json")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return "", err
	}
	return path, nil
}

// runClaude runs one prepared command to its end and says how it ended.
// resumed is true when the conversation already existed before this run.
func runClaude(ctx context.Context, cmd *exec.Cmd, prompt string, resumed bool) attendOutcome {
	cmd.Stdin = strings.NewReader(prompt)
	stderr := &tailWriter{max: claudeTailChars}
	cmd.Stderr = stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return attendOutcome{Stop: stopNotStarted, Tail: err.Error()}
	}
	prepareProcessTree(cmd)
	if err := cmd.Start(); err != nil {
		return attendOutcome{Stop: stopNotStarted, Tail: err.Error()}
	}
	stream := &claudeStream{started: resumed}
	lines := make(chan []byte)
	readDone := make(chan struct{})
	go func() {
		defer close(readDone)
		reader := bufio.NewReaderSize(stdout, 64*1024)
		for {
			line, err := reader.ReadBytes('\n')
			if len(bytes.TrimSpace(line)) > 0 {
				lines <- line
			}
			if err != nil {
				return
			}
		}
	}()
	silence := time.NewTimer(claudeSilence)
	defer silence.Stop()
	silent := false
read:
	for {
		select {
		case line := <-lines:
			stream.feed(line)
			if !silence.Stop() {
				<-silence.C
			}
			silence.Reset(claudeSilence)
		case <-readDone:
			break read
		case <-silence.C:
			silent = true
			killProcessTree(cmd)
			break read
		case <-ctx.Done():
			killProcessTree(cmd)
			break read
		}
	}
	// Whatever is still in the pipe after a stop is drained, so the reader
	// ends; the process is waited for only after that.
	go func() {
		for range lines {
		}
	}()
	<-readDone
	close(lines)
	_ = cmd.Wait()
	out := stream.outcome(silent)
	if out.Tail == "" {
		out.Tail = stderr.String()
	}
	return out
}

// claudeStream reads Claude Code's stream-json output, one message per line,
// and keeps only what decides how the run ended.
type claudeStream struct {
	started    bool
	opened     bool
	openFailed bool
	over       attendStop
	limited    bool
	resetsAt   time.Time
	result     *claudeResult
	toolNames  map[string]string
	tail       tailWriter
}

type claudeResult struct {
	IsError        bool   `json:"is_error"`
	Subtype        string `json:"subtype"`
	Result         string `json:"result"`
	APIErrorStatus *int   `json:"api_error_status"`
}

type claudeBlock struct {
	Type      string          `json:"type"`
	Text      string          `json:"text"`
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	ToolUseID string          `json:"tool_use_id"`
	IsError   bool            `json:"is_error"`
	Content   json.RawMessage `json:"content"`
}

type claudeMessage struct {
	Type    string `json:"type"`
	Subtype string `json:"subtype"`
	Message struct {
		Content []claudeBlock `json:"content"`
	} `json:"message"`
	RateLimitInfo *struct {
		Status   string `json:"status"`
		ResetsAt int64  `json:"resetsAt"`
	} `json:"rate_limit_info"`
	claudeResult
}

// Claude Code's own words when a plan's limit is reached, for the times it
// says so only in text.
var claudeLimitText = regexp.MustCompile(`(?i)(usage limit reached|you(?:'|’)ve hit your (?:[\w-]+ )*limit\b)`)

func (s *claudeStream) feed(line []byte) {
	if s.tail.max == 0 {
		s.tail.max = claudeTailChars
	}
	var m claudeMessage
	if json.Unmarshal(line, &m) != nil {
		return
	}
	switch m.Type {
	case "system":
		if m.Subtype == "init" {
			s.started = true
		}
	case "rate_limit_event":
		// Measured statuses are "allowed" and "allowed_warning"; any other one
		// means the plan refuses for now.
		if info := m.RateLimitInfo; info != nil && info.Status != "allowed" && info.Status != "allowed_warning" {
			s.limited = true
			if info.ResetsAt > 0 {
				s.resetsAt = time.Unix(info.ResetsAt, 0)
			}
		}
	case "assistant":
		for _, b := range m.Message.Content {
			switch b.Type {
			case "text":
				s.tail.WriteString(b.Text + "\n")
			case "tool_use":
				if s.toolNames == nil {
					s.toolNames = map[string]string{}
				}
				s.toolNames[b.ID] = b.Name
			}
		}
	case "user":
		for _, b := range m.Message.Content {
			if b.Type == "tool_result" {
				s.toolResult(s.toolNames[b.ToolUseID], b)
			}
		}
	case "result":
		r := m.claudeResult
		s.result = &r
		if r.Result != "" {
			s.tail.WriteString(r.Result + "\n")
		}
	}
}

// toolResult notes what a session tool answered: the session's end, or that
// it could not be opened.
func (s *claudeStream) toolResult(name string, b claudeBlock) {
	switch {
	case strings.HasSuffix(name, "__sentinel_session_open"):
		if b.IsError {
			s.openFailed = true
		} else {
			s.opened = true
		}
	case strings.HasSuffix(name, "__sentinel_session_call"):
		var answer struct {
			Status string `json:"status"`
		}
		if !b.IsError && json.Unmarshal([]byte(blockText(b.Content)), &answer) == nil {
			switch answer.Status {
			case "done":
				s.over = stopAnswered
			case "expired":
				s.over = stopExpired
			}
		}
	}
}

// blockText is the text of a tool result, given as a string or as text blocks.
func blockText(raw json.RawMessage) string {
	var text string
	if json.Unmarshal(raw, &text) == nil {
		return text
	}
	var blocks []claudeBlock
	if json.Unmarshal(raw, &blocks) != nil {
		return ""
	}
	parts := make([]string, 0, len(blocks))
	for _, b := range blocks {
		if b.Type == "text" {
			parts = append(parts, b.Text)
		}
	}
	return strings.Join(parts, "")
}

func (s *claudeStream) outcome(silent bool) attendOutcome {
	out := attendOutcome{Started: s.started, Tail: s.tail.String()}
	r := s.result
	switch {
	case s.over != "":
		out.Stop = s.over
	case s.openFailed && !s.opened:
		out.Stop = stopUnavailable
	case s.limited:
		out.Stop, out.ResetsAt = stopUsageLimit, s.resetsAt
	case r != nil && r.IsError && r.APIErrorStatus != nil && *r.APIErrorStatus == 401:
		out.Stop = stopNotSignedIn
	case r != nil && r.IsError && ((r.APIErrorStatus != nil && *r.APIErrorStatus == 429) || claudeLimitText.MatchString(r.Result)):
		out.Stop = stopUsageLimit
	case r != nil && r.IsError && strings.Contains(r.Result, "/login"):
		out.Stop = stopNotSignedIn
	case r != nil && r.IsError:
		out.Stop = stopErrored
	case r != nil:
		out.Stop = stopEarly
	case silent:
		out.Stop = stopSilent
	default:
		out.Stop = stopExited
	}
	return out
}

// tailWriter keeps the last max characters written to it.
type tailWriter struct {
	mu  sync.Mutex
	max int
	buf []byte
}

func (t *tailWriter) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.buf = append(t.buf, p...)
	if over := len(t.buf) - 4*t.max; over > 0 {
		t.buf = t.buf[over:]
	}
	return len(p), nil
}

func (t *tailWriter) WriteString(s string) { _, _ = io.WriteString(t, s) }

func (t *tailWriter) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	text := string(t.buf)
	for !utf8.ValidString(text) && len(text) > 0 {
		text = text[1:]
	}
	if n := utf8.RuneCountInString(text); n > t.max {
		runes := []rune(text)
		text = string(runes[n-t.max:])
	}
	return strings.TrimSpace(text)
}
