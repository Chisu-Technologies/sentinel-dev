package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Chisu-Technologies/sentinel-dev/internal/buildinfo"
	"github.com/Chisu-Technologies/sentinel-dev/internal/execx/execxtest"
)

// A desktop app from the Microsoft Store gives the processes it starts a
// private copy of %AppData%. An agent of that app ran `sentinel login`, the key
// went to that copy, and the person's own terminal answered that it needed a
// sign-in. The home folder is the same for both.

// signInCommand runs the command as it runs on the named system, with the
// configuration folder and the home folder a real run would have there.
func signInCommand(goos, configDir, home string, args ...string) result {
	var stdout, stderr bytes.Buffer
	code := Run(context.Background(), args, Env{
		Stdout:    &stdout,
		Stderr:    &stderr,
		Runner:    &execxtest.Fake{},
		Build:     buildinfo.Info{Version: "v0.15.8", OS: goos, Arch: "amd64"},
		Getenv:    func(string) string { return "" },
		Sleep:     func(ctx context.Context, _ time.Duration) error { return ctx.Err() },
		ConfigDir: configDir,
		HomeDir:   home,
	})
	return result{code, stdout.String(), stderr.String()}
}

func writeSignIn(t *testing.T, path, address string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal(map[string]string{"url": address, "api_key": loginKey})
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func TestOnWindowsLoginKeepsTheSignInInTheHomeFolder(t *testing.T) {
	l := newLoginServer(t, 0, "")
	appData, home := t.TempDir(), t.TempDir()

	got := signInCommand("windows", appData, home, "login", "--url", l.URL)

	if got.code != ExitOK {
		t.Fatalf("got %+v", got)
	}
	inHome := filepath.Join(home, ".sentinel", "credentials.json")
	data, err := os.ReadFile(inHome)
	var saved map[string]string
	if err != nil || json.Unmarshal(data, &saved) != nil || saved["url"] != l.URL || saved["api_key"] != loginKey {
		t.Errorf("the home folder has no sign-in: %s (%v)", data, err)
	}
	if exists(filepath.Join(appData, "sentinel", "credentials.json")) {
		t.Error("the sign-in went to the configuration folder, which a Store app keeps to itself")
	}
	if !strings.Contains(got.stdout, "The key is saved in "+inHome) {
		t.Errorf("stdout does not say where the key is: %s", got.stdout)
	}
}

func TestOnWindowsLogoutRemovesTheSignInOfBothPlaces(t *testing.T) {
	appData, home := t.TempDir(), t.TempDir()
	inHome := filepath.Join(home, ".sentinel", "credentials.json")
	before := filepath.Join(appData, "sentinel", "credentials.json")
	writeSignIn(t, inHome, "https://sentinel.example.com")
	writeSignIn(t, before, "https://sentinel.example.com")

	got := signInCommand("windows", appData, home, "logout")

	if got.code != ExitOK {
		t.Fatalf("got %+v", got)
	}
	if exists(inHome) || exists(before) {
		t.Errorf("a sign-in is left: home %v, configuration folder %v", exists(inHome), exists(before))
	}
	if !strings.Contains(got.stdout, "Removed "+inHome) {
		t.Errorf("stdout = %s", got.stdout)
	}
}

// Measured on 2026-12-02: the only sign-in was the one written before, in the
// configuration folder, and logout said it had removed the file of the home
// folder, which did not exist.
func TestOnWindowsLogoutNamesTheFileItRemoved(t *testing.T) {
	appData, home := t.TempDir(), t.TempDir()
	before := filepath.Join(appData, "sentinel", "credentials.json")
	writeSignIn(t, before, "https://sentinel.example.com")

	got := signInCommand("windows", appData, home, "logout")

	if got.code != ExitOK || exists(before) {
		t.Fatalf("got %+v, the sign-in is left: %v", got, exists(before))
	}
	if !strings.Contains(got.stdout, "Removed "+before) {
		t.Errorf("stdout names another file: %s", got.stdout)
	}
}

func TestOnWindowsTheChatGPTRecordIsWrittenInTheHomeFolder(t *testing.T) {
	appData, home := t.TempDir(), t.TempDir()
	before := filepath.Join(appData, "sentinel", "chatgpt.json")
	if err := os.MkdirAll(filepath.Dir(before), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(before, []byte(`{"ext_agent_host_id":"host-1"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	env := Env{Build: buildinfo.Info{OS: "windows"}, ConfigDir: appData, HomeDir: home}

	host, path, err := loadChatGPTHost(env)

	if err != nil || host.HostID != "host-1" {
		t.Errorf("the record written before is not read: %+v (%v)", host, err)
	}
	if want := filepath.Join(home, ".sentinel", "chatgpt.json"); path != want {
		t.Errorf("it would be written to %s, want %s", path, want)
	}
}

// Guards: these hold before and after.

func TestOnWindowsASignInWrittenBeforeIsStillRead(t *testing.T) {
	l := newLoginServer(t, 0, "")
	appData, home := t.TempDir(), t.TempDir()
	writeSignIn(t, filepath.Join(appData, "sentinel", "credentials.json"), l.URL)

	got := signInCommand("windows", appData, home, "runs")

	if got.code != ExitOK || !strings.Contains(got.stdout, "No runs yet.") {
		t.Errorf("got %+v", got)
	}
}

func TestOffWindowsTheSignInStaysInTheConfigurationFolder(t *testing.T) {
	for _, goos := range []string{"linux", "darwin"} {
		l := newLoginServer(t, 0, "")
		config, home := t.TempDir(), t.TempDir()

		got := signInCommand(goos, config, home, "login", "--url", l.URL)

		if got.code != ExitOK {
			t.Fatalf("%s: got %+v", goos, got)
		}
		if !exists(filepath.Join(config, "sentinel", "credentials.json")) || exists(filepath.Join(home, ".sentinel")) {
			t.Errorf("%s: the sign-in is not in the configuration folder", goos)
		}
	}
}
