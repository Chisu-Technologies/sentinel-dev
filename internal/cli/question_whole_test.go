package cli

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Chisu-Technologies/sentinel-dev/internal/checkout/checkouttest"
	"github.com/Chisu-Technologies/sentinel-dev/internal/execx"
	"github.com/Chisu-Technologies/sentinel-dev/internal/server"
)

// A question a run paused with is shown whole.
//
// Measured on 2026-12-08 with v0.15.27: a supervisor stopped a task at its
// preparation and asked its user a question of 1,246 characters, the three
// answers it offered among them. sentinel_run_status gave the user's agent the
// first 300 and "...", which ended before any of the answers, and the agent
// said so: "its status message cuts off at the end". A person who reads the
// question there, or in what `sentinel run` and `sentinel resume` print, has to
// answer something they could not read. The server keeps up to 2,000
// characters of a question.

// questionKept is how much of a question the server keeps. A literal, so that
// these tests compile on the tree they were written against.
const questionKept = 2000

// lastAnswer is how the question of these tests ends: the part a cut loses.
const lastAnswer = "Another option: the team also adds a client path selected by DATABASE_URL."

// questionOf is a question of n characters that ends with lastAnswer.
func questionOf(n int) string {
	q := "Can the suite run on an in-process database instead of a real server in CI? "
	for len(q) < n-len(lastAnswer) {
		q += "Here is what the team can deliver within the rules. "
	}
	return q[:n-len(lastAnswer)] + lastAnswer
}

// pausedWith is the stories of a run whose one story is blocked for reason
// with detail.
func pausedWith(reason, detail string) string {
	story := map[string]any{
		"state": "blocked", "title": "Add the suite", "pr_url": nil, "cost_usd": 0,
		"blocked_reason": reason, "blocked_detail": detail,
		"evidence": nil, "diff_files": 0, "diff_added": 0, "diff_removed": 0,
	}
	data, err := json.Marshal([]any{story})
	if err != nil {
		panic(err)
	}
	return string(data)
}

// statusDetail is the detail sentinel_run_status gives for the one story of a
// run that ended blocked with these stories.
func statusDetail(t *testing.T, stories string) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/runs/run-2":
			io.WriteString(w, `{"id":"run-2","repo":"acme/widgets","status":"blocked","mode":"batch","total_cost_usd":0}`)
		case "/api/runs/run-2/stories":
			io.WriteString(w, stories)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	vars := map[string]string{"SENTINEL_URL": srv.URL, "SENTINEL_API_KEY": verifyKey}

	answers, _ := mcpSession(t, vars, call(1, "sentinel_run_status", `{"run_id":"run-2"}`))

	text, isError := toolText(t, answers["1"])
	if isError {
		t.Fatalf("unexpected tool error: %s", text)
	}
	var status struct {
		Stories []storyStatus `json:"stories"`
	}
	if err := json.Unmarshal([]byte(text), &status); err != nil || len(status.Stories) != 1 || status.Stories[0].BlockedDetail == nil {
		t.Fatalf("status = %q (%v)", text, err)
	}
	return *status.Stories[0].BlockedDetail
}

func TestRunStatusGivesTheWholeQuestionOfAPausedRun(t *testing.T) {
	question := questionOf(1246)

	if got := statusDetail(t, pausedWith(needsInput, question)); got != question {
		t.Errorf("the question has %d characters and the status gave %d, ending %q", len(question), len(got), got[max(0, len(got)-40):])
	}
}

func TestResumeWithoutAnAnswerPrintsTheWholeQuestion(t *testing.T) {
	question := questionOf(1246)
	s := newResumeServer(t, "run-1")
	s.pausedStories = pausedWith(needsInput, question)

	got := command(t, s.vars(), noSleep, "resume", "run-1")

	if got.code != ExitUsage || !strings.Contains(got.stderr, question) {
		t.Errorf("the question should be printed whole, got %+v", got)
	}
}

func TestARunThatPausedWithAQuestionGivesItWhole(t *testing.T) {
	question := questionOf(1246)
	f := checkouttest.New(t)
	srv := newFakeServer(t, pausedWith(needsInput, question), "queued", "blocked")

	got := sendTask(t, execx.OS{}, f.Work, serverVars(srv), "--json", "add the suite")

	var out runResult
	if err := json.Unmarshal([]byte(got.stdout), &out); err != nil || out.Reason != question {
		t.Errorf("reason has %d characters, want the %d of the question (%v)", len(out.Reason), len(question), err)
	}
}

func TestAQuestionLongerThanTheServerKeepsIsCutThere(t *testing.T) {
	got := statusDetail(t, pausedWith(needsInput, questionOf(questionKept+500)))

	if len(got) != questionKept+len("...") || !strings.HasSuffix(got, "...") {
		t.Errorf("the status gave %d characters, want %d and the mark of a cut", len(got), questionKept)
	}
}

// Guard, the same before and after: what is not a question stays a short
// message.
func TestADetailThatIsNotAQuestionStaysShort(t *testing.T) {
	got := statusDetail(t, pausedWith("activity_error", questionOf(1246)))

	if len(got) != server.MaxDetail+len("...") || !strings.HasSuffix(got, "...") {
		t.Errorf("the status gave %d characters, want %d and the mark of a cut", len(got), server.MaxDetail)
	}
}
