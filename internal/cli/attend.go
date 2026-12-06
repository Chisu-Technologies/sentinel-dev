package cli

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/Chisu-Technologies/sentinel-dev/internal/server"
)

// The plugin's five subagents, in full. The plugin's own files for them are
// stubs that ask sentinel_instructions for this text, so a session answered by
// `attend` and one answered by a subagent in the user's own chat get the same
// instructions.
//
//go:embed roles/*.md
var attendRoles embed.FS

// How `attend` paces itself. Variables so tests can shorten them.
var (
	// attendPoll is how often the waiting sessions are listed.
	attendPoll = 10 * time.Second
	// attendFailures is how many times one session may stop for a reason other
	// than its end before `attend` leaves it: past that, starting the agent
	// again only spends the user's plan on the same failure.
	attendFailures = 3
	// attendLimitContinues is how many times one session is continued after
	// the user's plan reached its limit, before it is left to the person.
	attendLimitContinues = 5
	// attendUnknownReset is how long `attend` waits when the plan's limit was
	// reached and the agent did not say when it resets.
	attendUnknownReset = 30 * time.Minute
)

// attendStop is why one run of the agent on a session ended. The list is
// closed: each stop is handled by name below, and anything the agent's
// output does not explain is "exited".
type attendStop string

const (
	// A session tool answered "done": Sentinel took the session's result.
	stopAnswered attendStop = "answered"
	// A session tool answered "expired": Sentinel stopped waiting for it.
	stopExpired attendStop = "expired"
	// The session could not be opened: another agent took it, or it is gone.
	stopUnavailable attendStop = "unavailable"
	// The agent ended its turn while its session was still open.
	stopEarly attendStop = "stopped_early"
	// The user's plan reached its usage limit.
	stopUsageLimit attendStop = "usage_limit"
	// The agent is not signed in.
	stopNotSignedIn attendStop = "not_signed_in"
	// The agent ended its turn with an error.
	stopErrored attendStop = "errored"
	// The agent's process ended without a result.
	stopExited attendStop = "exited"
	// The agent wrote nothing for too long and was stopped.
	stopSilent attendStop = "silent"
	// The agent could not be started.
	stopNotStarted attendStop = "not_started"
)

// attendJob is one session handed to the user's coding agent.
type attendJob struct {
	Session server.AgentSession
	// Conversation is the agent's own id for its conversation on this
	// session, so a stopped agent is continued instead of started again: the
	// session's token lives only in that conversation.
	Conversation string
	// Resume continues Conversation with Nudge instead of starting it.
	Resume bool
	Nudge  string
}

// attendOutcome is how one run of the agent on a session ended.
type attendOutcome struct {
	Stop attendStop
	// ResetsAt is when the plan's limit resets, for stopUsageLimit; zero when
	// the agent did not say.
	ResetsAt time.Time
	// Started is true when the agent's conversation exists and can be
	// continued.
	Started bool
	// Tail is the end of what the agent wrote, for the person.
	Tail string
	// Conversation is the agent's own id for the conversation, when the agent
	// names it (Codex's thread, an ACP session); empty keeps the job's.
	Conversation string
}

// agentDriver runs the user's coding agent on one session.
type agentDriver interface {
	// Name is how the agent is called to the person.
	Name() string
	Answer(ctx context.Context, job attendJob) attendOutcome
}

// sessionLister lists the sessions that wait for the user's agent.
type sessionLister interface {
	AgentSessions(ctx context.Context, runID string) ([]server.AgentSession, error)
}

func runAttend(ctx context.Context, args []string, env Env) int {
	fs := flag.NewFlagSet("attend", flag.ContinueOnError)
	parallel := fs.Int("parallel", 3, "how many sessions the agent answers at once")
	model := fs.String("model", "", "the model your agent runs on (claude and codex); empty means "+claudeAgentModel+" for claude and its own default for codex")
	agent := fs.String("agent", "claude", "the coding agent that answers: "+strings.Join(attendAgentNames(), ", "))
	if code := parse(fs, args, env, "attend [--agent <name>] [--parallel <n>] [--model <name>]"); code >= 0 {
		return code
	}
	if fs.NArg() != 0 {
		fmt.Fprintln(env.Stderr, "sentinel attend takes no arguments")
		return ExitUsage
	}
	if *parallel < 1 || *parallel > 8 {
		fmt.Fprintln(env.Stderr, "sentinel attend: --parallel must be between 1 and 8")
		return ExitUsage
	}
	client, code := newServerClient(env, "attend")
	if code >= 0 {
		return code
	}
	driver, err := newAttendDriver(env, *agent, *model)
	if err != nil {
		fmt.Fprintf(env.Stderr, "sentinel attend: %v\n", err)
		return ExitFailed
	}
	loop := newAttendLoop(env, client, driver, *parallel)
	fmt.Fprintf(env.Stdout, "Attending Sentinel with %s, up to %d sessions at once. Stop with Ctrl+C.\n", driver.Name(), *parallel)
	fmt.Fprintln(env.Stdout, "Work started from the panel waits for this agent when \"Your coding agent\" is on in Settings, under Model access.")
	return loop.run(ctx)
}

// newAttendDriver is the driver of the agent named: Claude Code through its
// stream-json output, Codex through its app-server, and every other agent
// through the Agent Client Protocol, as Orca drives each.
func newAttendDriver(env Env, agent, model string) (agentDriver, error) {
	switch agent {
	case "claude":
		return newClaudeDriver(env, attendModel(agent, model))
	case "codex":
		return newCodexDriver(env, model)
	}
	spec, ok := acpAgentNamed(agent)
	if !ok {
		return nil, fmt.Errorf("unknown agent %q: use one of %s", agent, strings.Join(attendAgentNames(), ", "))
	}
	if model != "" {
		return nil, fmt.Errorf("--model is for claude and codex; %s runs on the model it is set to", spec.Label)
	}
	return newACPDriver(env, spec)
}

// claudeAgentModel is the model a session of a Sentinel run is answered on when
// Claude Code answers it and nobody chose another: the same for the supervisor,
// the implementer, the QA and the adversarial QA, in the plugin's subagents and
// in `sentinel attend`. Measured from 2026-12-02 to 2026-12-06: with the model
// left to an alias or to the session that sent the task, an installation of
// Claude Code from June answered every session of four days of runs on a model
// two generations old, and nothing said so. A full name is answered by that
// model or refused with the version of Claude Code it needs.
const claudeAgentModel = "claude-opus-5-5"

// attendModel is the model `sentinel attend` starts its agent on.
func attendModel(agent, model string) string {
	if model == "" && agent == "claude" {
		return claudeAgentModel
	}
	return model
}

// attendLoop lists the waiting sessions and hands each one, once, to the agent.
type attendLoop struct {
	lister   sessionLister
	driver   agentDriver
	parallel int
	nonce    string
	now      func() time.Time
	sleep    func(ctx context.Context, d time.Duration) error

	mu         sync.Mutex
	out        io.Writer
	pauseUntil time.Time
	answered   int
	fatal      string
}

func newAttendLoop(env Env, lister sessionLister, driver agentDriver, parallel int) *attendLoop {
	sleep := env.Sleep
	if sleep == nil {
		sleep = realSleep
	}
	var nonce [8]byte
	_, _ = rand.Read(nonce[:])
	return &attendLoop{
		lister: lister, driver: driver, parallel: parallel, nonce: hex.EncodeToString(nonce[:]),
		now: time.Now, sleep: sleep, out: env.Stdout,
	}
}

func realSleep(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func (l *attendLoop) say(format string, args ...any) {
	l.mu.Lock()
	defer l.mu.Unlock()
	fmt.Fprintf(l.out, format+"\n", args...)
}

func (l *attendLoop) run(ctx context.Context) int {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	slots := make(chan struct{}, l.parallel)
	taken := map[string]bool{}
	var workers sync.WaitGroup
	unreachable := false
	for {
		if reason := l.fatalReason(); reason != "" {
			cancel()
			workers.Wait()
			l.say("Stopped attending: %s", reason)
			return ExitFailed
		}
		if ctx.Err() == nil && !l.paused() {
			sessions, err := l.lister.AgentSessions(ctx, "")
			switch {
			case err != nil && ctx.Err() == nil && !unreachable:
				unreachable = true
				l.say("Cannot list the waiting sessions, trying again: %v", err)
			case err == nil:
				unreachable = false
			}
		start:
			for _, s := range sessions {
				if taken[s.ID] {
					continue
				}
				select {
				case slots <- struct{}{}:
				default:
					break start
				}
				taken[s.ID] = true
				workers.Add(1)
				go func(s server.AgentSession) {
					defer workers.Done()
					defer func() { <-slots }()
					l.attend(ctx, s)
				}(s)
			}
		}
		if l.sleep(ctx, attendPoll) != nil {
			workers.Wait()
			l.mu.Lock()
			answered := l.answered
			l.mu.Unlock()
			l.say("Stopped attending. Sessions answered: %d.", answered)
			return ExitOK
		}
	}
}

func (l *attendLoop) paused() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.now().Before(l.pauseUntil)
}

func (l *attendLoop) fatalReason() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.fatal
}

// conversationID is the agent's conversation id for one session. It is new
// for each `attend` process, so a conversation an earlier one left behind is
// never reused, and the same within it, so a stopped agent is continued.
func (l *attendLoop) conversationID(sessionID string) string {
	sum := sha256.Sum256([]byte("sentinel-attend:" + l.nonce + ":" + sessionID))
	sum[6] = (sum[6] & 0x0f) | 0x40
	sum[8] = (sum[8] & 0x3f) | 0x80
	h := hex.EncodeToString(sum[:16])
	return h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:32]
}

// attend runs the agent on one session until the session ends, or until it
// is clear that starting the agent again will not end it.
func (l *attendLoop) attend(ctx context.Context, s server.AgentSession) {
	name := fmt.Sprintf("%s %s of run %s", s.Role, s.ID, s.RunID)
	l.say("Answering the %s.", name)
	job := attendJob{Session: s, Conversation: l.conversationID(s.ID)}
	failures, continues := 0, 0
	for {
		out := l.driver.Answer(ctx, job)
		if ctx.Err() != nil {
			return
		}
		if out.Conversation != "" {
			job.Conversation = out.Conversation
		}
		switch out.Stop {
		case stopAnswered:
			l.mu.Lock()
			l.answered++
			l.mu.Unlock()
			l.say("Answered the %s.", name)
			return
		case stopExpired:
			l.say("Sentinel stopped waiting for the %s.", name)
			return
		case stopUnavailable:
			l.say("The %s was taken by another agent, or is gone.", name)
			return
		case stopNotSignedIn:
			l.setFatal(fmt.Sprintf("%s is not signed in. Open it once, sign in, and run sentinel attend again.", l.driver.Name()))
			return
		case stopNotStarted:
			l.setFatal(fmt.Sprintf("%s could not be started: %s", l.driver.Name(), attendLine(out.Tail)))
			return
		case stopUsageLimit:
			continues++
			if continues > attendLimitContinues {
				l.say("Left the %s: your plan's limit stopped it %d times. %s", name, continues, attendLine(out.Tail))
				return
			}
			until := out.ResetsAt
			if until.IsZero() || !until.After(l.now()) {
				until = l.now().Add(attendUnknownReset)
			}
			l.pauseFor(until)
			l.say("Your plan reached its limit; the %s continues after %s.", name, until.Local().Format("15:04"))
			if l.sleep(ctx, until.Sub(l.now())) != nil {
				return
			}
			job.Resume, job.Nudge = out.Started, "Continue where you left off."
		default:
			failures++
			if failures >= attendFailures {
				l.say("Left the %s after %d stops (%s): %s", name, failures, out.Stop, attendLine(out.Tail))
				return
			}
			l.say("The %s stopped (%s); continuing it (%d of %d).", name, out.Stop, failures, attendFailures-1)
			job.Resume, job.Nudge = out.Started, attendNudge(out.Stop)
		}
	}
}

func (l *attendLoop) setFatal(reason string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.fatal == "" {
		l.fatal = reason
	}
}

func (l *attendLoop) pauseFor(until time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if until.After(l.pauseUntil) {
		l.pauseUntil = until
	}
}

// attendNudge is what a continued agent is told, by why it stopped.
func attendNudge(stop attendStop) string {
	if stop == stopEarly {
		return "Your Sentinel session is not over: no session tool has answered done. " +
			"Go on with it, as your instructions say, until you call submit_result or report_blocked."
	}
	return "Continue where you left off."
}

// attendLine is the first line of what the agent wrote, short enough for one
// line of the terminal.
func attendLine(text string) string {
	line := []rune(firstLine(text))
	if len(line) > 300 {
		return string(line[:300]) + "…"
	}
	return string(line)
}

// attendRole is the instructions of the plugin's subagent for a role, without
// the plugin's own header.
func attendRole(role string) (string, error) {
	name := map[string]string{
		"supervisor":  "sentinel-supervisor",
		"implementer": "sentinel-implementer",
		"qa":          "sentinel-qa",
		"reviewer-a":  "sentinel-reviewer-a",
		"reviewer-b":  "sentinel-reviewer-b",
	}[role]
	if name == "" {
		return "", fmt.Errorf("sentinel attend does not know the role %q: update sentinel", role)
	}
	data, err := attendRoles.ReadFile("roles/" + name + ".md")
	if err != nil {
		return "", err
	}
	return stripFrontmatter(string(data)), nil
}

// attendPrompt is the first message of the agent on a session.
func attendPrompt(s server.AgentSession) (string, error) {
	role, err := attendRole(s.Role)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%s\n\nYour task: answer the Sentinel session %s (role %s, run %s). "+
		"Begin with sentinel_session_open and that session_id.\n", role, s.ID, s.Role, s.RunID), nil
}

// attendWorkDir is the empty folder the agent runs in, so no repository's
// own settings or instructions reach it.
func attendWorkDir(env Env) (string, error) {
	base := env.ConfigDir
	if base == "" {
		base = os.TempDir()
	}
	dir := filepath.Join(base, "attend")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	return dir, nil
}
