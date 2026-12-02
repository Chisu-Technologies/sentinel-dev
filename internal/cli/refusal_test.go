package cli

import (
	"strings"
	"testing"

	"github.com/Chisu-Technologies/sentinel-dev/internal/checkout/checkouttest"
	"github.com/Chisu-Technologies/sentinel-dev/internal/execx"
	"github.com/Chisu-Technologies/sentinel-dev/internal/execx/execxtest"
)

// The first task sent to a new installation, on 2026-12-02, came back as "the
// server answered 422 Unprocessable Entity: repo no autorizado para esta org".
// Nothing said that a repository is added in the panel, or where.

const notAdded = `{"detail":"repo no autorizado para esta org"}`

func TestRunSaysWhereToAddARepositoryTheServerDoesNotHave(t *testing.T) {
	f := checkouttest.New(t)
	srv := newFakeServer(t, taskStory, "queued")
	srv.startStatus, srv.startBody = 422, notAdded

	got := sendTask(t, execx.OS{}, f.Work, serverVars(srv), "add a health check")

	if got.code != ExitFailed || got.stdout != "" {
		t.Fatalf("got %+v", got)
	}
	for _, want := range []string{"acme/widgets is not added to this Sentinel", "Settings > Repositories", srv.URL + "/config?tab=repos"} {
		if !strings.Contains(got.stderr, want) {
			t.Errorf("stderr does not say %q: %s", want, got.stderr)
		}
	}
}

func TestVerifySaysWhereToAddARepositoryTheServerDoesNotHave(t *testing.T) {
	srv := newFakeServer(t, approvedStory, "queued")
	srv.startStatus, srv.startBody = 403, notAdded

	got, _ := verifyRun(t, &execxtest.Fake{}, "", serverVars(srv), prURL)

	if got.code != ExitFailed || got.stdout != "" {
		t.Fatalf("got %+v", got)
	}
	for _, want := range []string{"acme/widgets is not added to this Sentinel", srv.URL + "/config?tab=repos"} {
		if !strings.Contains(got.stderr, want) {
			t.Errorf("stderr does not say %q: %s", want, got.stderr)
		}
	}
}

// Guard: any other refusal is passed on as the server gave it.
func TestRunPassesOnAnyOtherRefusalAsItIs(t *testing.T) {
	f := checkouttest.New(t)
	srv := newFakeServer(t, taskStory, "queued")
	srv.startStatus, srv.startBody = 422, `{"detail":"base branch not allowed"}`

	got := sendTask(t, execx.OS{}, f.Work, serverVars(srv), "add a health check")

	if got.code != ExitFailed || !strings.Contains(got.stderr, "the server answered 422 Unprocessable Entity: base branch not allowed") {
		t.Errorf("got %+v", got)
	}
}
