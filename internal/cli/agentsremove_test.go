package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Chisu-Technologies/sentinel-dev/internal/buildinfo"
	"github.com/Chisu-Technologies/sentinel-dev/internal/execx"
	"github.com/Chisu-Technologies/sentinel-dev/internal/execx/execxtest"
)

// agentsCommand runs `sentinel agents` with a home folder and says how it
// ended, so a command line this build does not know fails as that and not as
// output that is not JSON.
func agentsCommand(t *testing.T, runner execx.Runner, home string, vars map[string]string, args ...string) result {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := Run(context.Background(), append([]string{"agents"}, args...), Env{
		Stdout: &stdout, Stderr: &stderr, Runner: runner,
		Build:   buildinfo.Info{Version: "v0.0.0-test"},
		HomeDir: home, Executable: testExe,
		Getenv: func(name string) string { return vars[name] },
	})
	return result{code, stdout.String(), stderr.String()}
}

func removedStatuses(t *testing.T, got result) map[string]agentResult {
	t.Helper()
	if got.code != ExitOK {
		t.Fatalf("agents --remove: exit %d: %s%s", got.code, got.stdout, got.stderr)
	}
	var out []agentResult
	if err := json.Unmarshal([]byte(got.stdout), &out); err != nil {
		t.Fatalf("not JSON (%v): %s", err, got.stdout)
	}
	byAgent := map[string]agentResult{}
	for _, r := range out {
		byAgent[r.Agent] = r
	}
	return byAgent
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func sameJSON(t *testing.T, got, want string) bool {
	t.Helper()
	var a, b any
	if err := json.Unmarshal([]byte(got), &a); err != nil {
		t.Fatalf("not JSON (%v): %s", err, got)
	}
	if err := json.Unmarshal([]byte(want), &b); err != nil {
		t.Fatal(err)
	}
	return reflect.DeepEqual(a, b)
}

// What a person had before `sentinel agents`, in every agent it writes a file
// for, with settings of their own in each.
const (
	codexBefore  = "model = \"gpt-x\"\n\n[projects.'c:\\work']\ntrust_level = \"trusted\"\n"
	geminiBefore = `{"theme":"dark","mcpServers":{"other":{"command":"x"}}}`
	cursorBefore = `{"mcpServers":{"other":{"command":"y"}}}`
	claudeBefore = `{"model":"opus","hooks":{"Stop":[{"hooks":[{"type":"command","command":"say done"}]}]}}`
	appBefore    = `{"preferences":{"sidebarMode":"chat"}}`
)

func homeWithAgents(t *testing.T) (home string, vars map[string]string, files map[string]string) {
	t.Helper()
	home = t.TempDir()
	local := filepath.Join(home, "AppData", "Local")
	files = map[string]string{
		"codex":  filepath.Join(home, ".codex", "config.toml"),
		"gemini": filepath.Join(home, ".gemini", "settings.json"),
		"cursor": filepath.Join(home, ".cursor", "mcp.json"),
		"claude": filepath.Join(home, ".claude", "settings.json"),
		"app":    filepath.Join(local, "Claude-Data", "claude_pkg", "claude_desktop_config.json"),
	}
	write(t, files["codex"], codexBefore)
	write(t, files["gemini"], geminiBefore)
	write(t, files["cursor"], cursorBefore)
	write(t, files["claude"], claudeBefore)
	write(t, files["app"], appBefore)
	return home, map[string]string{"LOCALAPPDATA": local}, files
}

// The round trip a person makes: `agents`, then `agents --remove`. Every file
// must hold what it held before, and the copies `agents` kept must be gone.
func TestAgentsRemoveGivesBackWhatEachAgentHadBefore(t *testing.T) {
	home, vars, files := homeWithAgents(t)
	// No codex and no gemini command: `agents` writes their files itself, as
	// it does for the desktop apps. Claude Code has no Sentinel yet.
	adding := &execxtest.Fake{Missing: map[string]bool{"codex": true, "gemini": true},
		Results: map[string]execx.Result{"claude mcp get sentinel": {ExitCode: 1}}}
	if got := agentsCommand(t, adding, home, vars, "--json"); got.code != ExitOK {
		t.Fatalf("agents: %+v", got)
	}
	// Gemini has no command here, so `agents` left it alone; a Gemini that got
	// Sentinel from its own command holds it in the same file.
	write(t, files["gemini"], `{"theme":"dark","mcpServers":{"other":{"command":"x"},"sentinel":{"command":"`+testExe+`","args":["mcp"]}}}`)
	for _, name := range []string{"codex", "cursor", "claude", "app"} {
		if !strings.Contains(readFile(t, files[name]), "sentinel") {
			t.Fatalf("agents did not add Sentinel to %s: %s", name, readFile(t, files[name]))
		}
	}
	removing := &execxtest.Fake{Missing: map[string]bool{"codex": true, "gemini": true},
		Results: map[string]execx.Result{"claude mcp get sentinel": {ExitCode: 0}}}

	got := removedStatuses(t, agentsCommand(t, removing, home, vars, "--remove", "--json"))

	for _, agent := range []string{"Claude Code", "Codex", "Gemini CLI", "Cursor", "Claude app", "Claude Code limit warning"} {
		if got[agent].Status != "removed" {
			t.Errorf("%s = %+v, want removed", agent, got[agent])
		}
	}
	if calls := strings.Join(lines(removing.Calls), "\n"); !strings.Contains(calls, "claude mcp remove --scope user sentinel") {
		t.Errorf("Claude Code's own command did not remove the server; it ran:\n%s", calls)
	}
	if after := readFile(t, files["codex"]); after != codexBefore {
		t.Errorf("Codex's file is not what it was:\n%q\nwant\n%q", after, codexBefore)
	}
	for name, before := range map[string]string{"gemini": geminiBefore, "cursor": cursorBefore, "claude": claudeBefore, "app": appBefore} {
		if after := readFile(t, files[name]); !sameJSON(t, after, before) {
			t.Errorf("%s does not hold what it held before:\n%s\nwant\n%s", name, after, before)
		}
	}
	for name, path := range files {
		if exists(path + ".before-sentinel") {
			t.Errorf("the copy agents kept of %s is still there", name)
		}
	}
}

func TestAgentsRemoveTakesATableInTheMiddleAndLeavesItsNeighboursApart(t *testing.T) {
	home := t.TempDir()
	path := filepath.Join(home, ".codex", "config.toml")
	write(t, path, "model = \"gpt-x\"\r\n\r\n[mcp_servers.sentinel]\r\ncommand = 'C:\\bin\\sentinel.exe'\r\nargs = [\"mcp\"]\r\n\r\n[mcp_servers.sentinel.env]\r\nSENTINEL_URL = \"http://localhost:8080\"\r\n\r\n[mcp_servers.other]\r\ncommand = \"other\"\r\n")
	runner := &execxtest.Fake{Missing: map[string]bool{"claude": true}}

	got := removedStatuses(t, agentsCommand(t, runner, home, nil, "--remove", "--json"))

	if got["Codex"].Status != "removed" {
		t.Fatalf("Codex = %+v", got["Codex"])
	}
	want := "model = \"gpt-x\"\r\n\r\n[mcp_servers.other]\r\ncommand = \"other\"\r\n"
	if after := readFile(t, path); after != want {
		t.Errorf("config.toml =\n%q\nwant\n%q", after, want)
	}
}

func TestAgentsRemoveDryRunChangesNothing(t *testing.T) {
	home := t.TempDir()
	codex := filepath.Join(home, ".codex", "config.toml")
	cursor := filepath.Join(home, ".cursor", "mcp.json")
	withTable := codexBefore + "\n[mcp_servers.sentinel]\ncommand = 'sentinel'\nargs = [\"mcp\"]\n"
	withServer := `{"mcpServers":{"sentinel":{"command":"sentinel"}}}`
	write(t, codex, withTable)
	write(t, cursor, withServer)
	runner := &execxtest.Fake{Results: map[string]execx.Result{"claude mcp get sentinel": {ExitCode: 0}}}

	got := removedStatuses(t, agentsCommand(t, runner, home, nil, "--remove", "--dry-run", "--json"))

	for _, agent := range []string{"Claude Code", "Codex", "Cursor"} {
		if got[agent].Status != "would_remove" {
			t.Errorf("%s = %+v, want would_remove", agent, got[agent])
		}
	}
	if readFile(t, codex) != withTable || readFile(t, cursor) != withServer {
		t.Error("a dry run changed a file")
	}
	for _, call := range lines(runner.Calls) {
		if strings.Contains(call, " remove ") {
			t.Errorf("a dry run ran %q", call)
		}
	}
}

// `agents` does not install the plugin, so it does not uninstall it: it says
// the command that does.
func TestAgentsRemoveLeavesTheClaudeCodePluginAndNamesItsCommand(t *testing.T) {
	runner := &execxtest.Fake{Results: map[string]execx.Result{
		"claude mcp get sentinel":   {ExitCode: 1},
		"claude plugin list --json": {Stdout: `[{"id":"sentinel@chisu-sentinel","version":"abc","enabled":true}]`},
	}}

	got := removedStatuses(t, agentsCommand(t, runner, t.TempDir(), nil, "--remove", "--json"))

	if got["Claude Code"].Status != "absent" || !strings.Contains(got["Claude Code"].Detail, "claude plugin uninstall sentinel@chisu-sentinel") {
		t.Errorf("Claude Code = %+v", got["Claude Code"])
	}
	for _, call := range lines(runner.Calls) {
		if strings.Contains(call, "remove") || strings.Contains(call, "uninstall") {
			t.Errorf("it ran %q", call)
		}
	}
}

func TestAgentsRemoveKeepsTheOtherHooksOfClaudeCode(t *testing.T) {
	home := t.TempDir()
	path := filepath.Join(home, ".claude", "settings.json")
	write(t, path, `{"hooks":{"StopFailure":[{"matcher":"rate_limit","hooks":[{"type":"command","command":"notify-me"},{"type":"command","command":"\"C:\\Program Files\\sentinel.exe\" claude-code-limit"}]},{"matcher":"overloaded","hooks":[{"type":"command","command":"notify-me"}]}]}}`)
	runner := &execxtest.Fake{Results: map[string]execx.Result{"claude mcp get sentinel": {ExitCode: 1}}}

	got := removedStatuses(t, agentsCommand(t, runner, home, nil, "--remove", "--json"))

	if got["Claude Code limit warning"].Status != "removed" {
		t.Fatalf("limit warning = %+v", got["Claude Code limit warning"])
	}
	want := `{"hooks":{"StopFailure":[{"matcher":"rate_limit","hooks":[{"type":"command","command":"notify-me"}]},{"matcher":"overloaded","hooks":[{"type":"command","command":"notify-me"}]}]}}`
	if after := readFile(t, path); !sameJSON(t, after, want) {
		t.Errorf("settings.json = %s\nwant %s", after, want)
	}
}

func TestAgentsRemoveNeverRewritesAFileThatIsNotJSON(t *testing.T) {
	home := t.TempDir()
	path := filepath.Join(home, ".cursor", "mcp.json")
	const broken = `{"mcpServers": {"sentinel": {"command": "sentinel"},} // mine`
	write(t, path, broken)
	runner := &execxtest.Fake{Missing: map[string]bool{"claude": true}}

	got := agentsCommand(t, runner, home, nil, "--remove", "--json")

	if got.code != ExitFailed || !strings.Contains(got.stdout, "by hand") {
		t.Errorf("got %+v", got)
	}
	if readFile(t, path) != broken {
		t.Error("the file was rewritten")
	}
}

func uninstallWithHome(t *testing.T, runner execx.Runner, installation, userHome, exe string) result {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := Run(context.Background(), []string{"uninstall", "--yes"}, Env{
		Stdout: &stdout, Stderr: &stderr, Runner: runner,
		Build: buildinfo.Info{Version: "v0.0.0-test", OS: "linux"},
		Getenv: func(name string) string {
			if name == "SENTINEL_HOME" {
				return installation
			}
			return ""
		},
		Bundle:    fstest.MapFS{"compose.yaml": {Data: []byte("services: {}\n")}},
		Rand:      bytes.NewReader(bytes.Repeat([]byte{5}, 1024)),
		ConfigDir: t.TempDir(),
		HomeDir:   userHome, Executable: exe,
	})
	return result{code, stdout.String(), stderr.String()}
}

// An agent left with Sentinel after the uninstall goes on starting a command
// that reaches nothing: on 2026-12-14 that was Codex, Claude Code's hook and
// the Claude app, until each file was edited by hand.
func TestUninstallTakesSentinelOutOfTheCodingAgents(t *testing.T) {
	installation := filepath.Join(t.TempDir(), "local")
	userHome := t.TempDir()
	codex := filepath.Join(userHome, ".codex", "config.toml")
	write(t, codex, codexBefore+"\n[mcp_servers.sentinel]\ncommand = 'sentinel'\nargs = [\"mcp\"]\n")
	settings := filepath.Join(userHome, ".claude", "settings.json")
	write(t, settings, `{"hooks":{"StopFailure":[{"matcher":"rate_limit","hooks":[{"type":"command","command":"sentinel claude-code-limit"}]}]}}`)

	got := uninstallWithHome(t, &removalDocker{}, installation, userHome, "")

	if got.code != ExitOK {
		t.Fatalf("got %+v", got)
	}
	if after := readFile(t, codex); after != codexBefore {
		t.Errorf("Codex still starts Sentinel:\n%s", after)
	}
	if after := readFile(t, settings); strings.Contains(after, "claude-code-limit") {
		t.Errorf("Claude Code still has the hook: %s", after)
	}
	for _, want := range []string{"Sentinel is taken out of", "Codex", "Claude Code limit warning"} {
		if !strings.Contains(got.stdout, want) {
			t.Errorf("stdout does not say %q: %s", want, got.stdout)
		}
	}
}

func TestUninstallNamesTheMarketplaceAndTheCopyAnUpdateLeft(t *testing.T) {
	installation := filepath.Join(t.TempDir(), "local")
	bin := t.TempDir()
	exe := filepath.Join(bin, "sentinel.exe")
	old := filepath.Join(bin, ".sentinel.old.exe")
	write(t, exe, "new")
	write(t, old, "old")

	got := uninstallWithHome(t, &removalDocker{}, installation, t.TempDir(), exe)

	if got.code != ExitOK {
		t.Fatalf("got %+v", got)
	}
	for _, want := range []string{"claude plugin marketplace remove chisu-sentinel", old} {
		if !strings.Contains(got.stdout, want) {
			t.Errorf("stdout does not say %q: %s", want, got.stdout)
		}
	}
	if !exists(old) || !exists(exe) {
		t.Error("uninstall removed the command or its old copy: it only names them")
	}
}
