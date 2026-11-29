package server

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestExecuteAsksForTheAgentOnlyAsSpecified(t *testing.T) {
	var bodies []map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var body map[string]any
		_ = json.Unmarshal(raw, &body)
		bodies = append(bodies, body)
		io.WriteString(w, `{"id":"plan_1","state":"executing"}`)
	}))
	defer srv.Close()
	client := newClient(t, srv.URL)
	plan := Plan{ID: "plan_1", StateRevision: 4}

	for _, by := range []ExecuteBy{
		{QAByAgent: true, SupervisorByAgent: true},
		{QAByAgent: true},
		// The callers refuse this before; the client must not send half of it.
		{SupervisorByAgent: true},
		{},
	} {
		if _, err := client.Execute(context.Background(), plan, ExecuteManual, []string{"task-1"}, by); err != nil {
			t.Fatal(err)
		}
	}

	if bodies[0]["qa_runner"] != "agent" || bodies[0]["supervisor_runner"] != "agent" {
		t.Errorf("both: body = %v", bodies[0])
	}
	if bodies[1]["qa_runner"] != "agent" {
		t.Errorf("QA alone: qa_runner = %v", bodies[1]["qa_runner"])
	}
	if _, sent := bodies[1]["supervisor_runner"]; sent {
		t.Errorf("QA alone: supervisor_runner was sent: %v", bodies[1])
	}
	for _, i := range []int{2, 3} {
		if len(bodies[i]) != 3 {
			t.Errorf("request %d: body = %v, want only mode, task_ids and expected_state_revision", i, bodies[i])
		}
	}
}
