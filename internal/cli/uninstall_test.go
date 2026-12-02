package cli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Chisu-Technologies/sentinel-dev/internal/buildinfo"
	"github.com/Chisu-Technologies/sentinel-dev/internal/execx"
)

// removalDocker answers like Docker holding one installation: what compose
// made carries the project's label, and Live View's network, container and
// package cache carry the runtime's.
type removalDocker struct {
	fakeDocker
}

func (d *removalDocker) Run(ctx context.Context, cmd execx.Command) (execx.Result, error) {
	line := strings.Join(append([]string{cmd.Name}, cmd.Args...), " ")
	listed := map[string]string{
		"docker ps --all --quiet --filter label=com.docker.compose.project=sentinel":   "c-api\nc-postgres\n",
		"docker ps --all --quiet --filter label=sentinel.owner=sentinel":               "c-live\n",
		"docker volume ls --quiet --filter label=com.docker.compose.project=sentinel":  "sentinel_pgdata\nsentinel_workdirs\n",
		"docker volume ls --quiet --filter label=sentinel.owner=sentinel":              "sentinel-live-pkgcache-1\n",
		"docker network ls --quiet --filter label=com.docker.compose.project=sentinel": "n-internal\n",
		"docker network ls --quiet --filter label=sentinel.owner=sentinel":             "n-live\n",
	}
	if out, ok := listed[line]; ok {
		d.calls = append(d.calls, line)
		return execx.Result{Stdout: out}, nil
	}
	return d.fakeDocker.Run(ctx, cmd)
}

func uninstallCommand(t *testing.T, docker execx.Runner, home, config string, args ...string) result {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := Run(context.Background(), args, Env{
		Stdout: &stdout,
		Stderr: &stderr,
		Runner: docker,
		Build:  buildinfo.Info{Version: "v0.0.0-test", OS: "linux"},
		Getenv: func(name string) string {
			if name == "SENTINEL_HOME" {
				return home
			}
			return ""
		},
		Bundle:    fstest.MapFS{"compose.yaml": {Data: []byte("services: {}\n")}},
		Rand:      bytes.NewReader(bytes.Repeat([]byte{5}, 1024)),
		ConfigDir: config,
	})
	return result{code, stdout.String(), stderr.String()}
}

func TestUninstallRemovesTheInstallationItsDataAndTheSignIn(t *testing.T) {
	home := filepath.Join(t.TempDir(), "local")
	config := t.TempDir()
	if got := upCommand(t, &fakeDocker{}, home, "up", "--email", "you@example.com"); got.code != ExitOK {
		t.Fatalf("up: %+v", got)
	}
	writeSignIn(t, filepath.Join(config, "sentinel", "credentials.json"), "http://localhost:8080")
	docker := &removalDocker{}

	got := uninstallCommand(t, docker, home, config, "uninstall", "--yes")

	if got.code != ExitOK {
		t.Fatalf("got %+v", got)
	}
	calls := strings.Join(docker.calls, "\n")
	for _, want := range []string{
		"docker rm --force --volumes c-api c-postgres c-live",
		"docker volume rm --force sentinel_pgdata sentinel_workdirs sentinel-live-pkgcache-1",
		"docker network rm n-internal n-live",
	} {
		if !strings.Contains(calls, want) {
			t.Errorf("uninstall did not run %q; it ran:\n%s", want, calls)
		}
	}
	if _, err := os.Stat(home); !os.IsNotExist(err) {
		t.Errorf("the installation folder is still there (%v)", err)
	}
	if _, err := os.Stat(filepath.Join(config, "sentinel", "credentials.json")); !os.IsNotExist(err) {
		t.Errorf("the sign-in is still there (%v)", err)
	}
	for _, want := range []string{"3 containers, 3 volumes and 2 networks", "claude plugin uninstall sentinel@chisu-sentinel"} {
		if !strings.Contains(got.stdout, want) {
			t.Errorf("stdout does not say %q: %s", want, got.stdout)
		}
	}
}

func TestUninstallWithoutYesRemovesNothingAndSaysHowToKeepACopy(t *testing.T) {
	home := filepath.Join(t.TempDir(), "local")
	if got := upCommand(t, &fakeDocker{}, home, "up", "--email", "you@example.com"); got.code != ExitOK {
		t.Fatalf("up: %+v", got)
	}
	docker := &removalDocker{}

	got := uninstallCommand(t, docker, home, t.TempDir(), "uninstall")

	if got.code != ExitUsage || !strings.Contains(got.stderr, "sentinel backup") || !strings.Contains(got.stderr, "sentinel uninstall --yes") {
		t.Errorf("got %+v", got)
	}
	if len(docker.calls) != 0 {
		t.Errorf("it ran: %v", docker.calls)
	}
	if _, err := os.Stat(filepath.Join(home, "compose.yaml")); err != nil {
		t.Errorf("the installation is gone: %v", err)
	}
}

func TestUninstallSaysWhenDockerIsMissing(t *testing.T) {
	home := filepath.Join(t.TempDir(), "local")
	got := uninstallCommand(t, &fakeDocker{missing: true}, home, t.TempDir(), "uninstall", "--yes")
	if got.code != ExitFailed || !strings.Contains(got.stderr, "Docker is not installed") {
		t.Errorf("got %+v", got)
	}
}
