package cli

import (
	"os"
	"strings"
	"testing"
)

// frontmatterModel returns the `model:` line of a role file's frontmatter.
func frontmatterModel(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	if !strings.HasPrefix(text, "---\n") {
		t.Fatalf("%s has no frontmatter", path)
	}
	front, _, _ := strings.Cut(strings.TrimPrefix(text, "---\n"), "\n---\n")
	for _, line := range strings.Split(front, "\n") {
		if model, ok := strings.CutPrefix(line, "model:"); ok {
			return strings.TrimSpace(model)
		}
	}
	return ""
}

// The model every session of a run is answered on when Claude Code answers it. A
// literal, so that this file compiles and fails on what the files say where the
// change is missing.
const wantAgentModel = "claude-opus-5-5"

// Every session of a run is answered on the same named model, in the plugin and in
// the copy `sentinel attend` embeds. Measured from 2026-12-02 to 2026-12-06: the
// supervisor, the implementer and the QA ran on the model of the session that sent
// the task and the adversarial QA on the alias `opus`, and an installation of Claude
// Code from June answered all of them on models two generations old. The supervisor,
// the senior of each task, was the smallest model of its team.
func TestEverySessionOfARunIsAnsweredOnTheNamedModel(t *testing.T) {
	for _, dir := range []string{"roles", "../../plugin/agents"} {
		for _, role := range []string{"supervisor", "implementer", "qa", "reviewer-a"} {
			path := dir + "/sentinel-" + role + ".md"
			if got := frontmatterModel(t, path); got != wantAgentModel {
				t.Errorf("%s: model %q, want %q", path, got, wantAgentModel)
			}
		}
	}
}

// `sentinel attend` starts Claude Code on that model unless the user names another.
func TestAttendStartsClaudeOnTheNamedModel(t *testing.T) {
	env := Env{Runner: &browser{}, ConfigDir: t.TempDir()}
	for asked, want := range map[string]string{
		"":                  wantAgentModel,
		"claude-sonnet-5-5": "claude-sonnet-5-5",
	} {
		driver, err := newAttendDriver(env, "claude", asked)
		if err != nil {
			t.Fatal(err)
		}
		claude, ok := driver.(*claudeDriver)
		if !ok {
			t.Fatalf("the driver of claude is %T", driver)
		}
		if claude.model != want {
			t.Errorf("--model %q: Claude Code is started on %q, want %q", asked, claude.model, want)
		}
	}
}
