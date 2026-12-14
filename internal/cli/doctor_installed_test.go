package cli

import (
	"bytes"
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Chisu-Technologies/sentinel-dev/internal/buildinfo"
	"github.com/Chisu-Technologies/sentinel-dev/internal/execx"
)

const listSentinel = "docker ps --all --filter label=com.docker.compose.project=sentinel --format {{.Names}}\t{{.State}}\t{{.Status}}"

// doctorHere runs `sentinel doctor` on a ready machine where `sentinel up`
// installed Sentinel, whose containers Docker lists as given: name, state and
// status. A nil list is a Docker that does not answer.
func doctorHere(t *testing.T, installed bool, containers []string) result {
	t.Helper()
	home := t.TempDir()
	if installed {
		write(t, filepath.Join(home, ".sentinel", "local", "compose.yaml"), "services: {}\n")
	}
	fake := readyMachine()
	if containers == nil {
		fake.Results[listSentinel] = execx.Result{ExitCode: 1, Stderr: "Cannot connect to the Docker daemon"}
	} else {
		fake.Results[listSentinel] = execx.Result{Stdout: strings.Join(containers, "\n") + "\n"}
	}
	var stdout, stderr bytes.Buffer
	code := Run(context.Background(), []string{"doctor"}, Env{
		Stdout: &stdout, Stderr: &stderr, Runner: fake,
		Build:   buildinfo.Info{Version: "v0.0.0-test"},
		HomeDir: home,
	})
	return result{code, stdout.String(), stderr.String()}
}

// The install guide ends with `sentinel doctor`. On 2026-12-14, on a machine
// where `sentinel up` had just run, it printed four tools and "All checks
// passed", and nothing about the Sentinel it had installed.
func TestDoctorReportsTheSentinelInstalledOnThisMachine(t *testing.T) {
	got := doctorHere(t, true, []string{
		"sentinel-api\trunning\tUp 2 hours (healthy)",
		"sentinel-postgres\trunning\tUp 2 hours (healthy)",
		"sentinel-docker-socket-proxy\trunning\tUp 2 hours",
	})

	if got.code != ExitOK || !strings.Contains(got.stdout, "All checks passed.") {
		t.Fatalf("got %+v", got)
	}
	if !strings.Contains(got.stdout, "Sentinel") || !strings.Contains(got.stdout, "running on this machine, 3 containers") {
		t.Errorf("doctor does not report the installation: %s", got.stdout)
	}
}

func TestDoctorFailsOnASentinelThatIsHalfUpAndNamesWhatIsDown(t *testing.T) {
	got := doctorHere(t, true, []string{
		"sentinel-api\trunning\tUp 2 hours (unhealthy)",
		"sentinel-postgres\trunning\tUp 2 hours (healthy)",
		"sentinel-worker-sandbox\texited\tExited (137) 5 minutes ago",
	})

	if got.code != ExitFailed {
		t.Fatalf("got %+v", got)
	}
	for _, want := range []string{"2 of its 3 containers are not running well", "sentinel-worker-sandbox", "sentinel-api", "fix: Run: sentinel up"} {
		if !strings.Contains(got.stdout, want) {
			t.Errorf("stdout does not say %q: %s", want, got.stdout)
		}
	}
	if strings.Contains(got.stdout, "sentinel-postgres") {
		t.Errorf("a healthy container is named as down: %s", got.stdout)
	}
}

func TestDoctorFailsWhenTheDockerOfAnInstalledSentinelDoesNotAnswer(t *testing.T) {
	got := doctorHere(t, true, nil)

	if got.code != ExitFailed || !strings.Contains(got.stdout, "installed on this machine, but Docker does not answer") {
		t.Errorf("got %+v", got)
	}
}

func TestDoctorWarnsAboutAStoppedSentinelAndDoesNotFail(t *testing.T) {
	for name, containers := range map[string][]string{
		"its containers are stopped": {"sentinel-api\texited\tExited (0) 1 hour ago", "sentinel-postgres\texited\tExited (0) 1 hour ago"},
		"it has no containers":       {},
	} {
		got := doctorHere(t, true, containers)
		if got.code != ExitOK || !strings.Contains(got.stdout, "installed on this machine, and stopped") || !strings.Contains(got.stdout, "fix: Run: sentinel up") {
			t.Errorf("%s: got %+v", name, got)
		}
	}
}

// A machine that only reaches a Sentinel on a server has none of its own:
// doctor is asked nothing about one.
func TestDoctorSaysNothingOfSentinelWhereItWasNeverInstalled(t *testing.T) {
	got := doctorHere(t, false, []string{})

	if got.code != ExitOK || !strings.Contains(got.stdout, "All checks passed.") || strings.Contains(got.stdout, "Sentinel") {
		t.Errorf("got %+v", got)
	}
}
