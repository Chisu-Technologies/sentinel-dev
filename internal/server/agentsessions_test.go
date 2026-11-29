package server

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestOnlyARunThatAsksForItSendsTheQAToTheAgent(t *testing.T) {
	var bodies []map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var body map[string]any
		_ = json.Unmarshal(raw, &body)
		bodies = append(bodies, body)
		w.WriteHeader(http.StatusCreated)
		io.WriteString(w, `{"id":"R1","status":"running"}`)
	}))
	defer srv.Close()
	client := newClient(t, srv.URL)
	ctx := context.Background()

	for _, byAgent := range []bool{true, false} {
		if _, err := client.StartVerify(ctx, StartRequest{Repository: "acme/demo", PullNumber: 3, QAByAgent: byAgent}); err != nil {
			t.Fatal(err)
		}
		if _, err := client.StartTask(ctx, TaskRequest{Repository: "acme/demo", Task: "fix it", BaseCommit: "abc", QAByAgent: byAgent}); err != nil {
			t.Fatal(err)
		}
	}

	for i, body := range bodies {
		runner, sent := body["qa_runner"]
		if want := i < 2; sent != want || (sent && runner != "agent") {
			t.Errorf("request %d: qa_runner = %v (sent %v), want sent %v", i, runner, sent, want)
		}
	}
}

func TestARunSaysTheAgentAnswersItsSupervisorOnlyWhenAskedAndOnlyWithTheRest(t *testing.T) {
	var bodies []map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var body map[string]any
		_ = json.Unmarshal(raw, &body)
		bodies = append(bodies, body)
		w.WriteHeader(http.StatusCreated)
		io.WriteString(w, `{"id":"R1","status":"running"}`)
	}))
	defer srv.Close()
	client := newClient(t, srv.URL)

	for _, req := range []TaskRequest{
		{QAByAgent: true, SupervisorByAgent: true},
		// What a plugin from before the supervisor was handed over asks for.
		{QAByAgent: true},
		{SupervisorByAgent: true},
	} {
		req.Repository, req.Task, req.BaseCommit = "acme/demo", "fix it", "abc"
		if _, err := client.StartTask(context.Background(), req); err != nil {
			t.Fatal(err)
		}
	}

	if got := bodies[0]["supervisor_runner"]; got != "agent" || bodies[0]["qa_runner"] != "agent" {
		t.Errorf("asked for both: supervisor_runner = %v, qa_runner = %v", got, bodies[0]["qa_runner"])
	}
	for i, body := range bodies[1:] {
		if got, sent := body["supervisor_runner"]; sent {
			t.Errorf("request %d: supervisor_runner = %v, want it left out", i+1, got)
		}
	}
}

func TestAServerWithoutAgentSessionsListsNone(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		io.WriteString(w, `{"detail":"Not Found"}`)
	}))
	defer srv.Close()

	sessions, err := newClient(t, srv.URL).AgentSessions(context.Background(), "R1")

	if err != nil || len(sessions) != 0 {
		t.Errorf("a hosted or older server has no mailbox: want no sessions and no error, got %v, %v", sessions, err)
	}
}

func TestAllWaitingSessionsAreListedWithoutARunIDAndOneRunWithIt(t *testing.T) {
	var queries []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		queries = append(queries, r.URL.RawQuery)
		io.WriteString(w, `{"sessions":[{"id":"S1","run_id":"R1","story_id":"T1","role":"qa"},{"id":"S2","run_id":"R2","story_id":"T2","role":"implementer"}]}`)
	}))
	defer srv.Close()
	client := newClient(t, srv.URL)

	all, err := client.AgentSessions(context.Background(), "")
	if err != nil || len(all) != 2 || all[1].RunID != "R2" {
		t.Fatalf("the empty run id lists every waiting session: got %v, %v", all, err)
	}
	if _, err := client.AgentSessions(context.Background(), "R1"); err != nil {
		t.Fatal(err)
	}
	if _, err := client.AgentSessions(context.Background(), "not a run id!"); err == nil {
		t.Error("an id that is not a run id is still refused")
	}

	if len(queries) != 2 || queries[0] != "" || queries[1] != "run_id=R1" {
		t.Errorf("queries = %q, want no run_id for the empty id and run_id=R1 for a run", queries)
	}
}
