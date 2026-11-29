package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/Chisu-Technologies/sentinel-dev/internal/mcp"
	"github.com/Chisu-Technologies/sentinel-dev/internal/server"
)

// Who a task is assigned to, as the server names it. A worker task is Sentinel's
// to run; a human task is approved by a person in the panel.
const (
	assigneeWorker = "worker"
	assigneeHuman  = "human"
)

// planTaskStatus is one task of a plan in sentinel_plan_status.
type planTaskStatus struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	State       string `json:"state"`
	Assignee    string `json:"assignee"`
	Ready       bool   `json:"ready"`
	RunID       string `json:"run_id,omitempty"`
	PullRequest string `json:"pull_request_url,omitempty"`
	Error       string `json:"error,omitempty"`
}

// planStatus is what both plan tools answer.
type planStatus struct {
	PlanID     string                `json:"plan_id"`
	Repository string                `json:"repository"`
	State      string                `json:"state"`
	Blocker    string                `json:"blocker,omitempty"`
	Tasks      []planTaskStatus      `json:"tasks"`
	Waiting    []server.AgentSession `json:"waiting_for_your_agent,omitempty"`
}

// readyTasks marks the tasks Sentinel can start now: a pending worker task whose
// dependencies are all done. A dependency the plan does not list is not done, so
// the task is not ready instead of starting out of order.
func readyTasks(tasks []server.Task) []bool {
	done := map[string]bool{}
	for _, t := range tasks {
		done[t.ID] = t.State == server.TaskDone
	}
	ready := make([]bool, len(tasks))
	for i, t := range tasks {
		ready[i] = t.State == server.TaskPending && t.Assignee == assigneeWorker
		for _, dep := range t.DependsOn {
			if !done[dep] {
				ready[i] = false
			}
		}
	}
	return ready
}

func buildPlanStatus(ctx context.Context, client *server.Client, plan server.Plan) (planStatus, error) {
	clean := func(s string) string { return client.Clean(s, server.MaxDetail) }
	tasks := plan.Tasks()
	ready := readyTasks(tasks)
	status := planStatus{
		PlanID:     plan.ID,
		Repository: clean(plan.Repo),
		State:      clean(plan.State),
		Tasks:      make([]planTaskStatus, 0, len(tasks)),
	}
	if plan.Blocker != nil {
		status.Blocker = clean(plan.Blocker.Message)
	}
	for i, t := range tasks {
		status.Tasks = append(status.Tasks, planTaskStatus{
			ID: t.ID, Title: clean(t.Title), State: clean(t.State), Assignee: clean(t.Assignee), Ready: ready[i],
			RunID: t.RunID, PullRequest: clean(t.PRURL), Error: clean(t.Error),
		})
		// A task that ended, or waits for a person, has nothing left to answer.
		if t.RunID == "" || server.TaskSettled(t.State) {
			continue
		}
		sessions, err := client.AgentSessions(ctx, t.RunID)
		if err != nil {
			return planStatus{}, err
		}
		status.Waiting = append(status.Waiting, sessions...)
	}
	return status, nil
}

func planResult(status planStatus) mcp.Result {
	data, err := json.MarshalIndent(status, "", "  ")
	if err != nil {
		return mcp.Result{Text: err.Error(), IsError: true}
	}
	return mcp.Result{Text: string(data)}
}

func mcpPlanClient(env Env) (*server.Client, mcp.Result, bool) {
	var notes bytes.Buffer
	quiet := env
	quiet.Stdout, quiet.Stderr = &notes, &notes
	client, code := newServerClient(quiet, "mcp")
	if code >= 0 {
		return nil, mcp.Result{Text: strings.TrimSpace(notes.String()), IsError: true}, false
	}
	return client, mcp.Result{}, true
}

func mcpPlanStatus(ctx context.Context, env Env, planID string) mcp.Result {
	client, failed, ok := mcpPlanClient(env)
	if !ok {
		return failed
	}
	plan, err := client.GetPlan(ctx, planID)
	if err != nil {
		return mcp.Result{Text: err.Error(), IsError: true}
	}
	status, err := buildPlanStatus(ctx, client, plan)
	if err != nil {
		return mcp.Result{Text: err.Error(), IsError: true}
	}
	return planResult(status)
}

func mcpPlanRun(ctx context.Context, env Env, planID string, taskIDs []string, by server.ExecuteBy) mcp.Result {
	if by.SupervisorByAgent && !by.QAByAgent {
		return mcp.Result{Text: "supervisor_by_you needs qa_by_you: you answer the supervisor only with the rest of the task's sessions", IsError: true}
	}
	client, failed, ok := mcpPlanClient(env)
	if !ok {
		return failed
	}
	plan, err := client.GetPlan(ctx, planID)
	if err != nil {
		return mcp.Result{Text: err.Error(), IsError: true}
	}
	if len(taskIDs) == 0 {
		tasks := plan.Tasks()
		ready := readyTasks(tasks)
		for i, t := range tasks {
			if ready[i] {
				taskIDs = []string{t.ID}
				break
			}
		}
		if len(taskIDs) == 0 {
			return mcp.Result{Text: noReadyTask(client, tasks), IsError: true}
		}
	}
	if _, err := client.Execute(ctx, plan, server.ExecuteManual, taskIDs, by); err != nil {
		return mcp.Result{Text: err.Error(), IsError: true}
	}
	// The server may answer before it applies the change, so the plan is read
	// again instead of reporting the answer to the call.
	after, err := client.GetPlan(ctx, planID)
	if err != nil {
		return mcp.Result{Text: err.Error(), IsError: true}
	}
	status, err := buildPlanStatus(ctx, client, after)
	if err != nil {
		return mcp.Result{Text: err.Error(), IsError: true}
	}
	return planResult(status)
}

// noReadyTask says why nothing starts, and which tasks wait for a person, so the
// agent can tell the user: it never approves them.
func noReadyTask(client *server.Client, tasks []server.Task) string {
	var waiting []string
	for _, t := range tasks {
		if t.Assignee == assigneeHuman && t.State != server.TaskDone {
			waiting = append(waiting, fmt.Sprintf("%s (%s)", t.ID, client.Clean(t.Title, server.MaxDetail)))
		}
	}
	text := "no ready task: no pending task assigned to the worker has all its dependencies done."
	if len(waiting) > 0 {
		text += " These wait for a person, who approves them in the panel: " + strings.Join(waiting, "; ") + "."
	}
	return text
}

func mcpPlanStatusTool(env Env, object func(map[string]any, ...string) map[string]any, str func(string) map[string]any) mcp.Tool {
	return mcp.Tool{
		Name:  "sentinel_plan_status",
		Title: "Status of a plan",
		Description: "Where a plan of Sentinel's Architect is: its tasks with their state, which ones are ready to run, " +
			"the run and pull request of each, and what stopped it. It does not wait. " +
			"When a task's run waits for you to answer its sessions, waiting_for_your_agent lists them, as sentinel_run_status does.",
		InputSchema: object(map[string]any{
			"plan_id": str("The plan id: the panel shows it in the address of the plan, after /work/."),
		}, "plan_id"),
		ReadOnly: true,
		Call: func(ctx context.Context, raw json.RawMessage) mcp.Result {
			var a struct {
				PlanID string `json:"plan_id"`
			}
			if r, ok := mcpArgs(raw, &a); !ok {
				return r
			}
			return mcpPlanStatus(ctx, env, a.PlanID)
		},
	}
}

func mcpPlanRunTool(env Env, object func(map[string]any, ...string) map[string]any, str func(string) map[string]any) mcp.Tool {
	qa := map[string]any{"type": "boolean", "description": "True only when you will answer the sessions of the task yourself, with your own subagents. It works as in sentinel_run_task."}
	supervisor := map[string]any{"type": "boolean", "description": "With qa_by_you: you also answer the supervisor of the task. It works as in sentinel_run_task."}
	return mcp.Tool{
		Name:  "sentinel_plan_run",
		Title: "Run tasks of a plan",
		Description: "Start tasks of an approved plan of Sentinel's Architect: the task_ids you give, or, when you give none, " +
			"the first task that is ready. Tasks assigned to a person are approved by the person in the panel; this tool never approves them. " +
			"Returns the plan as sentinel_plan_status does, after the call.",
		InputSchema: object(map[string]any{
			"plan_id": str("The plan id: the panel shows it in the address of the plan, after /work/."),
			"task_ids": map[string]any{
				"type": "array", "items": map[string]any{"type": "string"},
				"description": "The tasks to start, as sentinel_plan_status lists them. Left out, the first ready task.",
			},
			"qa_by_you":         qa,
			"supervisor_by_you": supervisor,
		}, "plan_id"),
		Call: func(ctx context.Context, raw json.RawMessage) mcp.Result {
			var a struct {
				PlanID          string   `json:"plan_id"`
				TaskIDs         []string `json:"task_ids"`
				QAByYou         bool     `json:"qa_by_you"`
				SupervisorByYou bool     `json:"supervisor_by_you"`
			}
			if r, ok := mcpArgs(raw, &a); !ok {
				return r
			}
			return mcpPlanRun(ctx, env, a.PlanID, a.TaskIDs, server.ExecuteBy{QAByAgent: a.QAByYou, SupervisorByAgent: a.SupervisorByYou})
		},
	}
}
