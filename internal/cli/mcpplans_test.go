package cli

import (
	"encoding/json"
	"strings"
	"testing"
)

// agentPlanJSON is a plan with four tasks: task-1 is done, task-2 depends on
// it and is in task2State, task-3 waits for a person and task-4 depends on
// task-3, so it is never ready. run2 is task-2 run, when it has one.
func agentPlanJSON(state, task2State, run2 string) string {
	task := func(id, title, st, assignee string, deps []string, extra map[string]any) map[string]any {
		m := map[string]any{"id": id, "title": title, "_state": st, "assignee": assignee, "depends_on": deps}
		for k, v := range extra {
			m[k] = v
		}
		return m
	}
	extra2 := map[string]any{}
	if run2 != "" {
		extra2["_run_id"] = run2
	}
	plan := map[string]any{
		"id": "plan_1", "repo": "acme/widgets", "state": state, "state_revision": 7, "revision": 3,
		"plan": map[string]any{"stages": []any{map[string]any{"sprints": []any{map[string]any{"tasks": []any{
			task("task-1", "Add the limiter", "done", "worker", nil, map[string]any{"_pr_url": "https://github.com/acme/widgets/pull/5"}),
			task("task-2", "Document it", task2State, "worker", []string{"task-1"}, extra2),
			task("task-3", "Approve the rollout", "pending", "human", []string{"task-1"}, nil),
			task("task-4", "Roll it out", "pending", "worker", []string{"task-3"}, nil),
		}}}}}},
	}
	data, _ := json.Marshal(plan)
	return string(data)
}

type planStatusJSON struct {
	PlanID     string `json:"plan_id"`
	Repository string `json:"repository"`
	State      string `json:"state"`
	Tasks      []struct {
		ID       string `json:"id"`
		State    string `json:"state"`
		Assignee string `json:"assignee"`
		Ready    bool   `json:"ready"`
		RunID    string `json:"run_id"`
		PR       string `json:"pull_request_url"`
	} `json:"tasks"`
	Waiting []struct {
		ID   string `json:"id"`
		Role string `json:"role"`
	} `json:"waiting_for_your_agent"`
}

func planVars(a *architect) map[string]string {
	return map[string]string{"SENTINEL_URL": a.URL, "SENTINEL_API_KEY": verifyKey}
}

func TestPlanStatusListsTheSessionsOfRunningTasks(t *testing.T) {
	a := newArchitect(t, map[string][]string{
		"GET /api/org/architect/plans/plan_1": {agentPlanJSON("executing", "running", "R2")},
		"GET /api/org/agent-sessions":         {`{"sessions":[{"id":"S9","role":"qa","run_id":"R2"}]}`},
	})
	answers, _ := mcpSession(t, planVars(a), call(1, "sentinel_plan_status", `{"plan_id":"plan_1"}`))
	text, isError := toolText(t, answers["1"])
	if isError {
		t.Fatalf("unexpected tool error: %s", text)
	}
	t.Logf("sentinel_plan_status returned:\n%s", text)
	var st planStatusJSON
	if err := json.Unmarshal([]byte(text), &st); err != nil {
		t.Fatal(err)
	}
	if st.PlanID != "plan_1" || st.Repository != "acme/widgets" || st.State != "executing" || len(st.Tasks) != 4 {
		t.Fatalf("status = %+v", st)
	}
	// task-2 is running, task-3 is a person own and task-4 waits for it.
	for _, task := range st.Tasks {
		if task.Ready {
			t.Errorf("%s is ready, want none", task.ID)
		}
	}
	if st.Tasks[1].RunID != "R2" || st.Tasks[0].PR == "" || st.Tasks[2].Assignee != "human" {
		t.Errorf("tasks = %+v", st.Tasks)
	}
	if len(st.Waiting) != 1 || st.Waiting[0].ID != "S9" {
		t.Errorf("waiting_for_your_agent = %+v", st.Waiting)
	}
}

func TestPlanStatusMarksAPendingWorkerTaskWhoseDependenciesAreDoneAsReady(t *testing.T) {
	a := newArchitect(t, map[string][]string{
		"GET /api/org/architect/plans/plan_1": {agentPlanJSON("approved", "pending", "")},
	})
	answers, _ := mcpSession(t, planVars(a), call(1, "sentinel_plan_status", `{"plan_id":"plan_1"}`))
	text, isError := toolText(t, answers["1"])
	if isError {
		t.Fatalf("unexpected tool error: %s", text)
	}
	var st planStatusJSON
	if err := json.Unmarshal([]byte(text), &st); err != nil {
		t.Fatal(err)
	}
	if len(st.Tasks) != 4 {
		t.Fatalf("status = %+v", st)
	}
	for i, ready := range []bool{false, true, false, false} {
		if st.Tasks[i].Ready != ready {
			t.Errorf("%s ready = %v, want %v", st.Tasks[i].ID, st.Tasks[i].Ready, ready)
		}
	}
	if strings.Contains(text, "waiting_for_your_agent") {
		t.Errorf("no session waits, the key should be left out: %s", text)
	}
}

func TestPlanRunExecutesTheFirstReadyTaskWithTheAgentAnswering(t *testing.T) {
	a := newArchitect(t, map[string][]string{
		"GET /api/org/architect/plans/plan_1":          {agentPlanJSON("approved", "pending", ""), agentPlanJSON("executing", "running", "R2")},
		"POST /api/org/architect/plans/plan_1/execute": {agentPlanJSON("executing", "queued", "")},
	})
	answers, _ := mcpSession(t, planVars(a), call(1, "sentinel_plan_run", `{"plan_id":"plan_1","qa_by_you":true,"supervisor_by_you":true}`))
	text, isError := toolText(t, answers["1"])
	if isError {
		t.Fatalf("unexpected tool error: %s", text)
	}
	t.Logf("sentinel_plan_run returned:\n%s", text)
	sent := a.sent("POST /api/org/architect/plans/plan_1/execute")
	if len(sent) != 1 {
		t.Fatalf("execute requests = %v", sent)
	}
	body := sent[0]
	if body["mode"] != "manual" || body["qa_runner"] != "agent" || body["supervisor_runner"] != "agent" {
		t.Errorf("body = %v", body)
	}
	ids, _ := body["task_ids"].([]any)
	if len(ids) != 1 || ids[0] != "task-2" {
		t.Errorf("task_ids = %v, want [task-2]", body["task_ids"])
	}
	if !strings.Contains(text, `"plan_id": "plan_1"`) || !strings.Contains(text, `"run_id": "R2"`) {
		t.Errorf("the answer should be the plan as it is after the call: %s", text)
	}
}

func TestPlanRunRefusesTheSupervisorWithoutTheQAAndSendsNothing(t *testing.T) {
	a := newArchitect(t, map[string][]string{
		"GET /api/org/architect/plans/plan_1": {agentPlanJSON("approved", "pending", "")},
	})
	answers, _ := mcpSession(t, planVars(a), call(1, "sentinel_plan_run", `{"plan_id":"plan_1","supervisor_by_you":true}`))
	text, isError := toolText(t, answers["1"])
	if !isError || !strings.Contains(text, "supervisor_by_you needs qa_by_you") {
		t.Errorf("text = %q, isError = %v", text, isError)
	}
	if n := len(a.sent("POST /api/org/architect/plans/plan_1/execute")); n != 0 {
		t.Errorf("%d execute requests reached the server", n)
	}
}

func TestPlanRunWithNothingReadyNamesTheTasksThatWaitForAPerson(t *testing.T) {
	// task-1 and task-2 are done; task-3 is for a person and task-4 waits for it.
	a := newArchitect(t, map[string][]string{
		"GET /api/org/architect/plans/plan_1": {agentPlanJSON("executing", "done", "")},
	})
	answers, _ := mcpSession(t, planVars(a), call(1, "sentinel_plan_run", `{"plan_id":"plan_1","qa_by_you":true}`))
	text, isError := toolText(t, answers["1"])
	if !isError || !strings.Contains(text, "no ready task") || !strings.Contains(text, "task-3") || !strings.Contains(text, "Approve the rollout") {
		t.Errorf("text = %q, isError = %v", text, isError)
	}
	if n := len(a.sent("POST /api/org/architect/plans/plan_1/execute")); n != 0 {
		t.Errorf("%d execute requests reached the server", n)
	}
}
