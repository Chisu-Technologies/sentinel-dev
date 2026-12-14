package cli

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Chisu-Technologies/sentinel-dev/internal/buildinfo"
	"github.com/Chisu-Technologies/sentinel-dev/internal/execx"
	"github.com/Chisu-Technologies/sentinel-dev/internal/execx/execxtest"
	"github.com/Chisu-Technologies/sentinel-dev/internal/update"
)

// latestIs makes `sentinel update` see tag as the latest release and fail on
// any download, so a test that should not install cannot.
func latestIs(t *testing.T, tag string) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/repos/"+update.Repo+"/releases/latest" {
			w.Write([]byte(`{"tag_name":"` + tag + `"}`))
			return
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(srv.Close)
	saved := releaseSource
	releaseSource = func(Env) update.Source {
		return update.Source{API: srv.URL, Download: srv.URL + "/download", HTTP: srv.Client()}
	}
	t.Cleanup(func() { releaseSource = saved })
}

func updateCommand(version string, args ...string) result {
	var stdout, stderr bytes.Buffer
	code := Run(context.Background(), append([]string{"update"}, args...), Env{
		Stdout: &stdout,
		Stderr: &stderr,
		Runner: &execxtest.Fake{},
		Build:  buildinfo.Info{Version: version, OS: "linux", Arch: "amd64"},
	})
	return result{code, stdout.String(), stderr.String()}
}

func TestUpdateRefusesADevelopmentBuild(t *testing.T) {
	latestIs(t, "v0.3.3")
	got := updateCommand("dev")
	if got.code != ExitFailed || !strings.Contains(got.stderr, "development build") {
		t.Errorf("got %+v", got)
	}
}

func TestUpdateSaysWhenThisIsTheLatest(t *testing.T) {
	latestIs(t, "v0.3.3")
	got := updateCommand("v0.3.3")
	if got.code != ExitOK || got.stdout != "sentinel v0.3.3 is the latest release.\n" {
		t.Errorf("got %+v", got)
	}
}

func TestUpdateCheckOnlyTells(t *testing.T) {
	latestIs(t, "v0.3.3")
	got := updateCommand("v0.3.2", "--check")
	if got.code != ExitOK || !strings.Contains(got.stdout, "v0.3.3 is available") {
		t.Errorf("got %+v", got)
	}
}

func TestUpdateThatCannotDownloadChangesNothing(t *testing.T) {
	latestIs(t, "v0.3.3")
	saved := executablePath
	executablePath = func() (string, error) { return t.TempDir() + "/sentinel", nil }
	t.Cleanup(func() { executablePath = saved })

	got := updateCommand("v0.3.2")
	if got.code != ExitFailed || !strings.Contains(got.stderr, "SHA256SUMS") {
		t.Errorf("got %+v", got)
	}
}

// pluginRunner is a machine whose Claude Code has the Sentinel plugin. Its
// version is what `claude plugin list --json` says, and `claude plugin update`
// moves it to latest.
type pluginRunner struct {
	version, latest string
	// failing is the command line that exits with an error.
	failing string
	calls   []string
}

func (p *pluginRunner) LookPath(name string) (string, error) { return "/usr/bin/" + name, nil }

func (p *pluginRunner) Run(_ context.Context, cmd execx.Command) (execx.Result, error) {
	line := strings.Join(append([]string{cmd.Name}, cmd.Args...), " ")
	p.calls = append(p.calls, line)
	if line == p.failing {
		return execx.Result{ExitCode: 1, Stderr: "could not reach GitHub"}, nil
	}
	switch line {
	case "claude plugin list --json":
		if p.version == "" {
			return execx.Result{Stdout: "[]"}, nil
		}
		return execx.Result{Stdout: `[{"id":"sentinel@chisu-sentinel","version":"` + p.version + `","scope":"user","enabled":true}]`}, nil
	case "claude plugin update sentinel@chisu-sentinel":
		p.version = p.latest
	}
	return execx.Result{}, nil
}

func updateWith(runner execx.Runner, version string, args ...string) result {
	var stdout, stderr bytes.Buffer
	code := Run(context.Background(), append([]string{"update"}, args...), Env{
		Stdout: &stdout,
		Stderr: &stderr,
		Runner: runner,
		Build:  buildinfo.Info{Version: version, OS: "linux", Arch: "amd64"},
	})
	return result{code, stdout.String(), stderr.String()}
}

// Measured on 2026-12-14: a machine at the latest release of the command had
// the plugin of 2026-12-06, because nothing but the person updates it.
func TestUpdateBringsTheClaudeCodePluginToItsLatestVersion(t *testing.T) {
	latestIs(t, "v0.3.3")
	runner := &pluginRunner{version: "cfbec5287407", latest: "d0ea637ec8f0"}

	got := updateWith(runner, "v0.3.3")

	if got.code != ExitOK {
		t.Fatalf("got %+v", got)
	}
	calls := strings.Join(runner.calls, "\n")
	marketplace := strings.Index(calls, "claude plugin marketplace update chisu-sentinel")
	plugin := strings.Index(calls, "claude plugin update sentinel@chisu-sentinel")
	if marketplace < 0 || plugin < marketplace {
		t.Errorf("the marketplace and then the plugin were not updated; it ran:\n%s", calls)
	}
	if !strings.Contains(got.stdout, "Updated the Claude Code plugin from cfbec5287407 to d0ea637ec8f0") {
		t.Errorf("stdout = %q", got.stdout)
	}
}

func TestUpdateSaysNothingOfAPluginThatDidNotChange(t *testing.T) {
	latestIs(t, "v0.3.3")
	runner := &pluginRunner{version: "d0ea637ec8f0", latest: "d0ea637ec8f0"}

	got := updateWith(runner, "v0.3.3")

	if got.code != ExitOK || got.stdout != "sentinel v0.3.3 is the latest release.\n" {
		t.Errorf("got %+v", got)
	}
	if !strings.Contains(strings.Join(runner.calls, "\n"), "claude plugin update sentinel@chisu-sentinel") {
		t.Errorf("the plugin was not checked; it ran: %v", runner.calls)
	}
}

func TestUpdateThatCannotUpdateThePluginSaysHowAndDoesNotFail(t *testing.T) {
	latestIs(t, "v0.3.3")
	runner := &pluginRunner{version: "cfbec5287407", latest: "d0ea637ec8f0", failing: "claude plugin marketplace update chisu-sentinel"}

	got := updateWith(runner, "v0.3.3")

	if got.code != ExitOK {
		t.Fatalf("got %+v", got)
	}
	for _, want := range []string{"The Claude Code plugin was not updated", "claude plugin marketplace update chisu-sentinel", "claude plugin update sentinel@chisu-sentinel"} {
		if !strings.Contains(got.stdout, want) {
			t.Errorf("stdout does not say %q: %s", want, got.stdout)
		}
	}
}

func TestUpdateLeavesAClaudeCodeWithoutThePluginAlone(t *testing.T) {
	latestIs(t, "v0.3.3")
	runner := &pluginRunner{}

	got := updateWith(runner, "v0.3.3")

	if got.code != ExitOK || got.stdout != "sentinel v0.3.3 is the latest release.\n" {
		t.Errorf("got %+v", got)
	}
	for _, call := range runner.calls {
		if strings.Contains(call, " update ") {
			t.Errorf("it ran %q", call)
		}
	}
}

func TestUpdateCheckDoesNotTouchThePlugin(t *testing.T) {
	latestIs(t, "v0.3.3")
	runner := &pluginRunner{version: "cfbec5287407", latest: "d0ea637ec8f0"}

	got := updateWith(runner, "v0.3.2", "--check")

	if got.code != ExitOK || len(runner.calls) != 0 {
		t.Errorf("got %+v; it ran %v", got, runner.calls)
	}
}
