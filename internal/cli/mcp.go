package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"strconv"
	"strings"

	"github.com/Chisu-Technologies/sentinel-dev/internal/mcp"
	"github.com/Chisu-Technologies/sentinel-dev/internal/server"
)

// mcpInstructions tell the agent what the tools are for. The agent writes the
// change; Sentinel runs it in its own sandbox, checks it with a QA and
// reviewers that are not the model that wrote it, and signs the result.
const mcpInstructions = `Sentinel verifies changes in its own sandbox and signs the result.
Use sentinel_verify_pull_request after you open a pull request, and sentinel_run_task to hand Sentinel a task together with this working tree.
Both return a run id at once; follow it with sentinel_run_status, which also gives the pull request, the verdict and the tests.
Sentinel never merges: a person does.`

// runMCP serves the Sentinel tools to a coding agent (Claude Code, Codex,
// Cursor and the like) over MCP's stdio transport. Each tool runs the same
// command a person would type, with --json, so the agent gets exactly what a
// script gets and the server is reached with the same sign-in.
func runMCP(ctx context.Context, args []string, env Env) int {
	fs := flag.NewFlagSet("mcp", flag.ContinueOnError)
	if code := parse(fs, args, env, "mcp"); code >= 0 {
		return code
	}
	if fs.NArg() != 0 {
		fmt.Fprintln(env.Stderr, "sentinel mcp takes no arguments: an agent starts it and talks to it over stdin and stdout")
		return ExitUsage
	}
	in := env.Stdin
	if in == nil {
		in = strings.NewReader("")
	}
	info := mcp.Info{Name: "sentinel", Version: env.Build.Version, Instructions: mcpInstructions}
	if err := mcp.Serve(ctx, in, env.Stdout, info, mcpTools(env)); err != nil {
		fmt.Fprintf(env.Stderr, "sentinel mcp: %v\n", err)
		return ExitFailed
	}
	return ExitOK
}

func mcpTools(env Env) []mcp.Tool {
	str := func(desc string) map[string]any { return map[string]any{"type": "string", "description": desc} }
	object := func(props map[string]any, required ...string) map[string]any {
		schema := map[string]any{"type": "object", "properties": props, "additionalProperties": false}
		if len(required) > 0 {
			schema["required"] = required
		}
		return schema
	}
	base := str("The branch the pull request targets, when it is not the repository's default branch.")
	runID := str("The run id, as sentinel_run_task, sentinel_verify_pull_request or sentinel_list_runs gave it.")
	qaByYou := map[string]any{"type": "boolean", "description": "True only when you will answer the implementer, the QA and the reviewers yourself, " +
		"one subagent per session, with sentinel_session_open and sentinel_session_call: your plan pays for them instead of a key. " +
		"Sentinel waits up to 30 minutes for you, then stops the run."}
	supervisorByYou := map[string]any{"type": "boolean", "description": "With qa_by_you. True only when you will also answer the task's supervisor: " +
		"its sessions come under waiting_for_your_agent with the role supervisor, also while another session of yours is being answered, " +
		"so your subagents must work in the background while you keep checking the run. Left out, Sentinel calls its own model for the supervisor."}
	sessionID := str("The session id, as sentinel_run_status listed it under waiting_for_your_agent.")

	return []mcp.Tool{
		{
			Name:  "sentinel_verify_pull_request",
			Title: "Verify a pull request",
			Description: "Ask Sentinel to verify a pull request of the repository in this folder: it runs the tests in its own sandbox " +
				"and has a QA and reviewers that are not the model that wrote the change check it. Returns the run id at once.",
			InputSchema: object(map[string]any{
				"pull_request": str("The pull request: its number, or its URL."),
				"base":         base,
				"qa_by_you":    qaByYou,
			}, "pull_request"),
			Call: func(ctx context.Context, raw json.RawMessage) mcp.Result {
				var a struct {
					PullRequest string `json:"pull_request"`
					Base        string `json:"base"`
					QAByYou     bool   `json:"qa_by_you"`
				}
				if r, ok := mcpArgs(raw, &a); !ok {
					return r
				}
				argv := []string{"verify", "--json", "--no-wait"}
				if a.Base != "" {
					argv = append(argv, "--base", a.Base)
				}
				if a.QAByYou {
					argv = append(argv, "--qa-by-agent")
				}
				return mcpCommand(ctx, env, append(argv, "--", a.PullRequest))
			},
		},
		{
			Name:  "sentinel_run_task",
			Title: "Run a task with this working tree",
			Description: "Send Sentinel a task together with the work in this folder that is not on GitHub yet. Sentinel finishes it in " +
				"its sandbox, verifies it and opens a pull request. Returns the run id at once.",
			InputSchema: object(map[string]any{
				"task": str("What to do. A task the user gave you goes as they wrote it, its title on the first line and the rest " +
					"whole, with every acceptance criterion, requirement and verification step word for word: Sentinel's supervisor " +
					"and QA check the change against this text, and what it leaves out is checked by nobody. For your own change, " +
					"a sentence or two that says what it does."),
				"base":              base,
				"qa_by_you":         qaByYou,
				"supervisor_by_you": supervisorByYou,
				"frontend": map[string]any{"type": "boolean", "description": "True when the change is to a web frontend, what a person sees in a browser: " +
					"Sentinel's implementer and QA then get a preview of the app and a browser to check it. Left out, they get neither."},
			}, "task"),
			Call: func(ctx context.Context, raw json.RawMessage) mcp.Result {
				var a struct {
					Task            string `json:"task"`
					Base            string `json:"base"`
					QAByYou         bool   `json:"qa_by_you"`
					SupervisorByYou bool   `json:"supervisor_by_you"`
					Frontend        bool   `json:"frontend"`
				}
				if r, ok := mcpArgs(raw, &a); !ok {
					return r
				}
				if a.SupervisorByYou && !a.QAByYou {
					return mcp.Result{Text: "supervisor_by_you needs qa_by_you: you answer the supervisor only with the rest of the run's sessions", IsError: true}
				}
				argv := []string{"run", "--json", "--no-wait"}
				if a.Base != "" {
					argv = append(argv, "--base", a.Base)
				}
				if a.QAByYou {
					argv = append(argv, "--qa-by-agent")
				}
				if a.SupervisorByYou {
					argv = append(argv, "--supervisor-by-agent")
				}
				if a.Frontend {
					argv = append(argv, "--frontend")
				}
				return mcpCommand(ctx, env, append(argv, "--", a.Task))
			},
		},
		{
			Name:  "sentinel_run_status",
			Title: "Status of a run",
			Description: "Where a run is, and once it ends its pull request, verdict, tests and cost. It answers at once. " +
				"With wait true it answers when the run ends or a new session waits for you, and after about 50 seconds otherwise: " +
				"call it again with wait true until the run ends, and do not end your turn before. " +
				"When the run waits for you to answer its supervisor, implementer, QA or reviewers, waiting_for_your_agent lists those sessions. " +
				"A session that is being answered can make the run open another one, so keep asking while your subagents work.",
			InputSchema: object(map[string]any{
				"run_id": runID,
				"wait":   map[string]any{"type": "boolean", "description": "Wait for the run to end or for a new session to wait for you, about 50 seconds at most."},
			}, "run_id"),
			ReadOnly: true,
			Call: func(ctx context.Context, raw json.RawMessage) mcp.Result {
				var a struct {
					RunID string `json:"run_id"`
					Wait  bool   `json:"wait"`
				}
				if r, ok := mcpArgs(raw, &a); !ok {
					return r
				}
				return mcpRunStatus(ctx, env, a.RunID, a.Wait)
			},
			Lane: oneLane,
		},
		{
			Name:        "sentinel_list_runs",
			Title:       "List runs",
			Description: "The most recent runs of the Sentinel server, newest first.",
			InputSchema: object(map[string]any{
				"limit": map[string]any{"type": "integer", "minimum": 1, "maximum": maxRunsLimit, "description": "How many runs to list."},
			}),
			ReadOnly: true,
			Call: func(ctx context.Context, raw json.RawMessage) mcp.Result {
				var a struct {
					Limit int `json:"limit"`
				}
				if r, ok := mcpArgs(raw, &a); !ok {
					return r
				}
				argv := []string{"runs", "--json"}
				if a.Limit != 0 {
					argv = append(argv, "--limit", strconv.Itoa(a.Limit))
				}
				return mcpCommand(ctx, env, argv)
			},
		},
		{
			Name:        "sentinel_list_repos",
			Title:       "List repositories",
			Description: "The repositories connected to Sentinel, and how far its Brain has read each one.",
			InputSchema: object(map[string]any{}),
			ReadOnly:    true,
			Call: func(ctx context.Context, raw json.RawMessage) mcp.Result {
				var a struct{}
				if r, ok := mcpArgs(raw, &a); !ok {
					return r
				}
				return mcpRepos(ctx, env)
			},
		},
		{
			Name:  "sentinel_brain",
			Title: "What the Brain knows of a repository",
			Description: "What Sentinel's Brain knows of one repository: the commit it read, its files with their headings, " +
				"and the digest of what each part does. Read it before changing a repository you do not know well.",
			InputSchema: object(map[string]any{"repo": str("The repository, as owner/name.")}, "repo"),
			ReadOnly:    true,
			Call: func(ctx context.Context, raw json.RawMessage) mcp.Result {
				var a struct {
					Repo string `json:"repo"`
				}
				if r, ok := mcpArgs(raw, &a); !ok {
					return r
				}
				return mcpBrain(ctx, env, a.Repo)
			},
		},
		{
			Name:        "sentinel_stop_run",
			Title:       "Stop a run",
			Description: "Stop one run that has not ended. A run that already ended is left as it is.",
			InputSchema: object(map[string]any{"run_id": runID}, "run_id"),
			Call: func(ctx context.Context, raw json.RawMessage) mcp.Result {
				var a struct {
					RunID string `json:"run_id"`
				}
				if r, ok := mcpArgs(raw, &a); !ok {
					return r
				}
				return mcpCommand(ctx, env, []string{"cancel", "--", a.RunID})
			},
		},
		{
			Name:  "sentinel_resume_run",
			Title: "Continue a run that stopped",
			Description: "Continue a run that ended blocked or paused, from the work it kept: a session nobody answered in time, " +
				"a limit it reached, or a question it asked the user, which reply carries the user's answer to. Returns the id of the run that continues it, at once: " +
				"follow that one with sentinel_run_status. Pass qa_by_you and supervisor_by_you as you did for the run it continues: " +
				"a run that continues another does not keep who answered it.",
			InputSchema: object(map[string]any{
				"run_id":            runID,
				"reply":             str("The user's answer to the question the run was paused with, as they gave it (ask them: never answer it yourself), or what changes in the task."),
				"qa_by_you":         qaByYou,
				"supervisor_by_you": supervisorByYou,
			}, "run_id"),
			Call: func(ctx context.Context, raw json.RawMessage) mcp.Result {
				var a struct {
					RunID           string `json:"run_id"`
					Reply           string `json:"reply"`
					QAByYou         bool   `json:"qa_by_you"`
					SupervisorByYou bool   `json:"supervisor_by_you"`
				}
				if r, ok := mcpArgs(raw, &a); !ok {
					return r
				}
				if a.SupervisorByYou && !a.QAByYou {
					return mcp.Result{Text: "supervisor_by_you needs qa_by_you: you answer the supervisor only with the rest of the run's sessions", IsError: true}
				}
				argv := []string{"resume", "--json", "--no-wait"}
				if a.Reply != "" {
					argv = append(argv, "--reply", a.Reply)
				}
				if a.QAByYou {
					argv = append(argv, "--qa-by-agent")
				}
				if a.SupervisorByYou {
					argv = append(argv, "--supervisor-by-agent")
				}
				return mcpCommand(ctx, env, append(argv, "--", a.RunID))
			},
		},
		{
			Name:  "sentinel_session_open",
			Title: "Open a session of a run",
			Description: "Take one session a run waits for you to answer, as a subagent of your own. Returns your token, " +
				"the instructions to follow and the only tools you may call, with sentinel_session_call. A session has one subagent. " +
				"Long instructions come in parts: when the answer says instructions_parts is more than 1, call again with " +
				"part 2, then 3, to the last one, before you do anything else.",
			InputSchema: object(map[string]any{
				"session_id": sessionID,
				"model":      str("The model you are, as your agent names it. The receipt shows it as declared."),
				"part":       map[string]any{"type": "integer", "minimum": 1, "description": "To read a later part of the instructions of the session you opened: its number."},
			}, "session_id", "model"),
			Call: func(ctx context.Context, raw json.RawMessage) mcp.Result {
				var a struct {
					SessionID string `json:"session_id"`
					Model     string `json:"model"`
					Part      int    `json:"part"`
				}
				if r, ok := mcpArgs(raw, &a); !ok {
					return r
				}
				return mcpSessionOpen(ctx, env, a.SessionID, a.Model, a.Part)
			},
		},
		{
			Name:  "sentinel_session_call",
			Title: "Call a tool of your session",
			Description: "Call one tool of the session you opened: give the tool and its input, and no call number. Sentinel runs " +
				"it in its sandbox, numbers the call and returns what it gave. " +
				"When it says running, call again with the same call number and no tool. A long answer comes in parts: when it " +
				"says result_parts is more than 1, call again with the same call number, no tool, and part 2, then 3, to the " +
				"last one. After submit_verdict the session ends.",
			InputSchema: object(map[string]any{
				"session_id": sessionID,
				"token":      str("Leave it out: this command keeps the token of each session it opened. Only for a session opened elsewhere."),
				"tool":       str("The tool to call, one of the session's tools."),
				"input":      map[string]any{"type": "object", "description": "The tool's arguments, as its schema asks."},
				"call":       map[string]any{"type": "integer", "minimum": 1, "description": "To keep waiting for a call that said running, or to read a later part of its answer: its number. Never with a tool."},
				"part":       map[string]any{"type": "integer", "minimum": 1, "description": "To read a later part of the answer to a call: the part's number, with the call's number and no tool."},
			}, "session_id"),
			Call: func(ctx context.Context, raw json.RawMessage) mcp.Result {
				var a struct {
					SessionID string         `json:"session_id"`
					Token     string         `json:"token"`
					Tool      string         `json:"tool"`
					Input     map[string]any `json:"input"`
					Call      int            `json:"call"`
					Part      int            `json:"part"`
				}
				if r, ok := mcpArgs(raw, &a); !ok {
					return r
				}
				return mcpSessionCall(ctx, env, a.SessionID, a.Token, a.Tool, a.Input, a.Call, a.Part)
			},
			Lane: sessionLane,
		},
		mcpPlanStatusTool(env, object, str),
		mcpPlanRunTool(env, object, str),
		{
			Name:  "sentinel_waiting_sessions",
			Title: "List the sessions that wait for you",
			Description: "Every session on this Sentinel that waits for your agent to answer, whoever started the work, " +
				"the panel included. Each one is taken with sentinel_session_open. It answers at once. With wait true it answers " +
				"when a new session waits, and after about 50 seconds otherwise.",
			InputSchema: object(map[string]any{
				"wait": map[string]any{"type": "boolean", "description": "Wait for a new session to wait for you, about 50 seconds at most."},
			}),
			ReadOnly: true,
			Call: func(ctx context.Context, raw json.RawMessage) mcp.Result {
				var a struct {
					Wait bool `json:"wait"`
				}
				if r, ok := mcpArgs(raw, &a); !ok {
					return r
				}
				return mcpWaitingSessions(ctx, env, a.Wait)
			},
			Lane: oneLane,
		},
		{
			Name:  "sentinel_instructions",
			Title: "Read the instructions of a Sentinel role or skill",
			Description: "The full instructions of one of the plugin's subagents (kind \"role\", name such as sentinel-qa) or " +
				"skills (kind \"skill\", name such as verify), as this version of Sentinel serves them, with its version. " +
				"Needs no server and no sign-in. Long instructions come in parts: when the answer says parts is more than 1, " +
				"call again with part 2, then 3, to the last one, before you do anything else.",
			InputSchema: object(map[string]any{
				"kind": map[string]any{"type": "string", "enum": []string{"role", "skill"}, "description": "\"role\" for a subagent, \"skill\" for a skill."},
				"name": str("The name of the role or skill, as the plugin's file for it says."),
				"part": map[string]any{"type": "integer", "minimum": 1, "description": "To read a later part of long instructions: its number."},
			}, "kind", "name"),
			ReadOnly: true,
			Call: func(ctx context.Context, raw json.RawMessage) mcp.Result {
				var a struct {
					Kind string `json:"kind"`
					Name string `json:"name"`
					Part int    `json:"part"`
				}
				if r, ok := mcpArgs(raw, &a); !ok {
					return r
				}
				return mcpInstructionsFor(env.Build.Version, a.Kind, a.Name, a.Part)
			},
		},
	}
}

// mcpArgs decodes a tool's arguments, refusing a field the tool does not take
// so a misspelt one is said instead of silently ignored.
func mcpArgs(raw json.RawMessage, into any) (mcp.Result, bool) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(into); err != nil {
		return mcp.Result{Text: "the arguments do not fit this tool: " + err.Error(), IsError: true}, false
	}
	return mcp.Result{}, true
}

// mcpCommand runs one sentinel command with its output captured: what it
// prints is the tool's answer, and a failure is returned with what the command
// said about it. Nothing reaches the protocol stream.
func mcpCommand(ctx context.Context, env Env, argv []string) mcp.Result {
	var out, notes bytes.Buffer
	sub := env
	sub.Stdin, sub.Stdout, sub.Stderr = nil, &out, &notes
	code := Run(ctx, argv, sub)
	text, said := strings.TrimSpace(out.String()), strings.TrimSpace(notes.String())
	if code != ExitOK {
		return mcp.Result{Text: strings.TrimSpace(said + "\n" + text), IsError: true}
	}
	if text == "" {
		text = said
	}
	return mcp.Result{Text: text}
}

// storyStatus is one task of a run in sentinel_run_status.
type storyStatus struct {
	Title         string  `json:"title"`
	State         string  `json:"state"`
	Verdict       string  `json:"verdict"`
	PullRequest   *string `json:"pull_request_url"`
	CostUSD       float64 `json:"cost_usd"`
	TestsPassed   *int    `json:"tests_passed,omitempty"`
	TestsTotal    *int    `json:"tests_total,omitempty"`
	BlockedReason *string `json:"blocked_reason,omitempty"`
	BlockedDetail *string `json:"blocked_detail,omitempty"`
}

func mcpRunStatus(ctx context.Context, env Env, id string, wait bool) mcp.Result {
	if !server.ValidRunID(id) {
		return mcp.Result{Text: "that is not a run id", IsError: true}
	}
	var notes bytes.Buffer
	quiet := env
	quiet.Stdout, quiet.Stderr = &notes, &notes
	client, code := newServerClient(quiet, "mcp")
	if code >= 0 {
		return mcp.Result{Text: strings.TrimSpace(notes.String()), IsError: true}
	}
	run, err := client.Run(ctx, id)
	if err != nil {
		return mcp.Result{Text: err.Error(), IsError: true}
	}
	// A wait looks only at what ends it; the rest is read once, at the end.
	for looks := 1; wait && looks < statusWaitPolls && !server.IsTerminal(run.Status); looks++ {
		pending, err := client.AgentSessions(ctx, id)
		if err != nil {
			return mcp.Result{Text: err.Error(), IsError: true}
		}
		if toldSessions.hasNew(pending) {
			break
		}
		if err := statusPause(ctx, env); err != nil {
			return mcp.Result{Text: err.Error(), IsError: true}
		}
		if run, err = client.Run(ctx, id); err != nil {
			return mcp.Result{Text: err.Error(), IsError: true}
		}
	}
	stories, err := client.Stories(ctx, id)
	if err != nil {
		return mcp.Result{Text: err.Error(), IsError: true}
	}
	clean := func(s *string, limit int) *string {
		if s == nil {
			return nil
		}
		c := client.Clean(*s, limit)
		return &c
	}
	count := func(f *float64) *int {
		if f == nil {
			return nil
		}
		n := int(*f)
		return &n
	}
	waiting, err := client.AgentSessions(ctx, id)
	if err != nil {
		return mcp.Result{Text: err.Error(), IsError: true}
	}
	toldSessions.tell(waiting)
	status := struct {
		Run     runSummary            `json:"run"`
		Stories []storyStatus         `json:"stories"`
		Waiting []server.AgentSession `json:"waiting_for_your_agent,omitempty"`
	}{Run: summarize(client, run), Stories: make([]storyStatus, 0, len(stories)), Waiting: waiting}
	for _, s := range stories {
		item := storyStatus{
			Title:         client.Clean(s.Title, server.MaxDetail),
			State:         client.Clean(s.State, 64),
			Verdict:       client.Clean(s.Verdict(), 64),
			PullRequest:   clean(s.PRURL, server.MaxDetail),
			CostUSD:       s.CostUSD,
			BlockedReason: clean(s.BlockedReason, server.MaxDetail),
			BlockedDetail: clean(s.BlockedDetail, detailLimit(s)),
		}
		if s.Evidence != nil {
			item.TestsPassed, item.TestsTotal = count(s.Evidence.TestsPassed), count(s.Evidence.TestsTotal)
		}
		status.Stories = append(status.Stories, item)
	}
	data, err := json.MarshalIndent(status, "", "  ")
	if err != nil {
		return mcp.Result{Text: err.Error(), IsError: true}
	}
	return mcp.Result{Text: string(data)}
}
