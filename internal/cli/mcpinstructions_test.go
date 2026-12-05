package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/Chisu-Technologies/sentinel-dev/internal/mcp"
	"github.com/Chisu-Technologies/sentinel-dev/internal/server"
)

// maxStubBytes bounds a plugin file that only asks this binary for its text:
// past it, the text is being kept in the plugin again, where it goes stale.
const maxStubBytes = 1200

func pluginFiles(t *testing.T, pattern string) []string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join("..", "..", "plugin", pattern))
	if err != nil || len(files) == 0 {
		t.Fatalf("plugin files %s: %v %v", pattern, files, err)
	}
	return files
}

func asked(t *testing.T, path string) (kind, name string, stub string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	stub = strings.ReplaceAll(string(data), "\r\n", "\n")
	if len(stub) > maxStubBytes {
		t.Errorf("%s is %d bytes: a stub asks sentinel_instructions for the text, it does not carry it", path, len(stub))
	}
	m := regexp.MustCompile("`kind` `(role|skill)` and `name` `([a-z-]+)`").FindStringSubmatch(strings.Join(strings.Fields(stub), " "))
	if m == nil {
		t.Fatalf("%s does not ask sentinel_instructions for a kind and a name", path)
	}
	return m[1], m[2], stub
}

func TestPluginAgentsAreStubsForTheRolesBuiltIntoTheCommand(t *testing.T) {
	files := pluginFiles(t, "agents/*.md")
	if len(files) != 5 {
		t.Fatalf("plugin agents: %v", files)
	}
	for _, path := range files {
		kind, name, stub := asked(t, path)
		if kind != "role" || name != strings.TrimSuffix(filepath.Base(path), ".md") {
			t.Errorf("%s asks for %s %q", path, kind, name)
		}
		if _, err := instructionText(kind, name); err != nil {
			t.Errorf("%s: %v", path, err)
		}
		for _, tool := range []string{"mcp__plugin_sentinel_sentinel__sentinel_instructions", "mcp__sentinel__sentinel_instructions"} {
			if !strings.Contains(stub, "  - "+tool+"\n") {
				t.Errorf("%s does not list %s in its tools", path, tool)
			}
		}
		if !strings.Contains(stub, "sentinel update") {
			t.Errorf("%s does not say what an older sentinel needs", path)
		}
	}
}

func TestPluginSkillsAreStubsForTheSkillsBuiltIntoTheCommand(t *testing.T) {
	files := pluginFiles(t, "skills/*/SKILL.md")
	if len(files) != 5 {
		t.Fatalf("plugin skills: %v", files)
	}
	for _, path := range files {
		kind, name, stub := asked(t, path)
		if kind != "skill" || name != filepath.Base(filepath.Dir(path)) {
			t.Errorf("%s asks for %s %q", path, kind, name)
		}
		if _, err := instructionText(kind, name); err != nil {
			t.Errorf("%s: %v", path, err)
		}
		if !strings.Contains(stub, "sentinel update") {
			t.Errorf("%s does not say what an older sentinel needs", path)
		}
	}
}

func instructionsCall(t *testing.T, args string) (string, bool) {
	t.Helper()
	answers, _ := mcpSession(t, nil, call(1, "sentinel_instructions", args))
	return toolText(t, answers["1"])
}

func TestSentinelInstructionsServesEveryRoleAndSkillAsBuilt(t *testing.T) {
	for kind, names := range map[string][]string{
		"role":  instructionNames(attendRoles, "roles"),
		"skill": instructionNames(instructionSkills, "skills"),
	} {
		if len(names) != 5 {
			t.Fatalf("%ss built in: %v", kind, names)
		}
		for _, name := range names {
			want, err := instructionText(kind, name)
			if err != nil || want == "" || strings.HasPrefix(want, "---") {
				t.Fatalf("%s %s: %q %v", kind, name, want, err)
			}
			var got instructionsAnswer
			var sb strings.Builder
			for part := 1; part == 1 || part <= got.Parts; part++ {
				text, isError := instructionsCall(t, `{"kind":"`+kind+`","name":"`+name+`","part":`+string(rune('0'+part))+`}`)
				if isError {
					t.Fatalf("%s %s part %d: %s", kind, name, part, text)
				}
				got = instructionsAnswer{}
				if err := json.Unmarshal([]byte(text), &got); err != nil {
					t.Fatal(err)
				}
				sb.WriteString(got.Instructions)
			}
			if sb.String() != want || got.Version != "v0.0.0-test" || got.Kind != kind || got.Name != name {
				t.Errorf("%s %s: served %d bytes, version %q; want %d bytes", kind, name, sb.Len(), got.Version, len(want))
			}
		}
	}
	// A role given to attend is the same text the tool serves.
	prompt, err := attendPrompt(server.AgentSession{ID: "S1", RunID: "R1", Role: "qa"})
	want, _ := instructionText("role", "sentinel-qa")
	if err != nil || !strings.HasPrefix(prompt, want) {
		t.Errorf("attend gives a role other text than sentinel_instructions serves")
	}
}

func TestSentinelInstructionsRefusesWhatItDoesNotKnow(t *testing.T) {
	for _, c := range []struct{ args, says string }{
		{`{"kind":"role","name":"astronaut"}`, "sentinel-qa"},
		{`{"kind":"skill","name":"nope"}`, "verify-pr"},
		{`{"kind":"poem","name":"verify"}`, `"role" or "skill"`},
		{`{"kind":"role","name":"sentinel-qa","part":9}`, "has 1 parts"},
		{`{"kind":"role","name":"sentinel-qa","extra":1}`, "extra"},
		{`{"kind":"role"}`, "name"},
	} {
		text, isError := instructionsCall(t, c.args)
		if !isError || !strings.Contains(text, c.says) {
			t.Errorf("%s: error %v, text %q; want an error that says %q", c.args, isError, text, c.says)
		}
	}
}

func TestSentinelInstructionsCutsLongTextInParts(t *testing.T) {
	old := sessionPartBytes
	sessionPartBytes = 700
	defer func() { sessionPartBytes = old }()

	want, _ := instructionText("skill", "verify")
	var sb strings.Builder
	parts := 0
	for part := 1; part == 1 || part <= parts; part++ {
		text, isError := instructionsCall(t, `{"kind":"skill","name":"verify","part":`+string(rune('0'+part))+`}`)
		if isError {
			t.Fatalf("part %d: %s", part, text)
		}
		var got instructionsAnswer
		if err := json.Unmarshal([]byte(text), &got); err != nil {
			t.Fatal(err)
		}
		if len(got.Instructions) > 700 || got.Part != part {
			t.Fatalf("part %d: %d bytes, says part %d", part, len(got.Instructions), got.Part)
		}
		if (part < got.Parts) != (got.Next != "") {
			t.Errorf("part %d of %d: next = %q", part, got.Parts, got.Next)
		}
		parts = got.Parts
		sb.WriteString(got.Instructions)
	}
	if parts < 3 || sb.String() != want {
		t.Errorf("%d parts, %d of %d bytes put together", parts, sb.Len(), len(want))
	}
}

// Measured on 2026-12-02: two adversarial QAs read "call again with the same
// call number" and numbered every call they made. One never got a tool to run.
func TestEveryRoleIsToldThatANewCallTakesNoCallNumber(t *testing.T) {
	for _, name := range instructionNames(attendRoles, "roles") {
		served, err := instructionText("role", name)
		if err != nil {
			t.Fatal(err)
		}
		text := strings.Join(strings.Fields(served), " ")
		if !strings.Contains(text, "and no `call` number: Sentinel numbers each call") {
			t.Errorf("%s does not say that a new call takes no call number", name)
		}
	}
}

// Measured on 2026-12-02: a subagent died on an error of its model's API with
// its session taken, the agent started no other, and the session waited 30
// minutes. Every skill that starts subagents says to start another for the same
// session, and every role stops on a session that is not, or no longer, its own.
func TestASessionWhoseSubagentStoppedGoesToAnother(t *testing.T) {
	for _, name := range instructionNames(attendRoles, "roles") {
		served, err := instructionText("role", name)
		if err != nil {
			t.Fatal(err)
		}
		text := strings.Join(strings.Fields(served), " ")
		for _, code := range []string{"`relay_session_taken`", "`relay_session_not_yours`"} {
			if !strings.Contains(text, code) {
				t.Errorf("%s does not say what to do on %s", name, code)
			}
		}
	}
	for _, name := range []string{"attend", "plan", "verify", "verify-pr"} {
		served, err := instructionText("skill", name)
		if err != nil {
			t.Fatal(err)
		}
		text := strings.Join(strings.Fields(served), " ")
		if !strings.Contains(text, "start another one for the same `session_id`") {
			t.Errorf("skill %s does not start another subagent for a session whose subagent stopped", name)
		}
	}
}

// Measured on 2026-12-02: a request to hand Sentinel a task, which said to use
// "my Claude plan" for its sessions, started the plan skill; it asked for a plan
// id and ended with no run. The descriptions call the subscription what it is,
// and a task given to the plan skill goes to the verify skill.
func TestATaskHandedToSentinelIsNotTakenForAPlan(t *testing.T) {
	descriptions := map[string]string{}
	for _, path := range pluginFiles(t, "skills/*/SKILL.md") {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		for _, line := range strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n") {
			if strings.HasPrefix(line, "description:") {
				descriptions[filepath.Base(filepath.Dir(path))] = line
			}
		}
	}
	for name, description := range descriptions {
		if strings.Contains(description, "the user's plan") {
			t.Errorf("skill %s calls the user's subscription a plan: %s", name, description)
		}
	}
	if !strings.Contains(descriptions["plan"], "Not for one task the user describes") {
		t.Errorf("the plan skill does not say it is not for one task: %s", descriptions["plan"])
	}
	if !strings.Contains(descriptions["verify"], "a task the user describes") {
		t.Errorf("the verify skill does not say it takes a task: %s", descriptions["verify"])
	}
	served, err := instructionText("skill", "plan")
	if err != nil {
		t.Fatal(err)
	}
	text := strings.Join(strings.Fields(served), " ")
	if !strings.Contains(text, "this is not your skill: hand the task to Sentinel as the verify skill says") {
		t.Errorf("the plan skill does not send a task it was given to the verify skill")
	}
}

// A subagent whose call waits for another session ends with the line its answer
// gives, and the agent that started it answers that session and continues it.
func TestASubagentWaitingForAnotherSessionWakesItsAgent(t *testing.T) {
	for _, name := range []string{"sentinel-implementer", "sentinel-qa", "sentinel-reviewer-a", "sentinel-reviewer-b"} {
		served, err := instructionText("role", name)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(strings.Join(strings.Fields(served), " "), "end it with the line the answer gives") {
			t.Errorf("%s does not end its turn when its call waits for another session", name)
		}
	}
	for _, name := range []string{"attend", "plan", "verify", "verify-pr"} {
		served, err := instructionText("skill", name)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(strings.Join(strings.Fields(served), " "), "continue the first with SendMessage") {
			t.Errorf("skill %s does not continue a subagent that ended to wake it", name)
		}
	}
}

// Measured on 2026-12-05: a run's supervisor paused it with a question for the user
// (whether a protected folder could be written), and the agent that started the run
// answered it itself, "this task creates it for the first time", and resumed the run
// with that as the reply. The question is the user's: the agent asks it and passes
// the user's answer.
func TestAQuestionForTheUserIsAskedOfTheUser(t *testing.T) {
	served, err := instructionText("skill", "verify")
	if err != nil {
		t.Fatal(err)
	}
	text := strings.Join(strings.Fields(served), " ")
	for _, want := range []string{
		"When it paused with a question (its reason is `needs_input`), the question is the user's to answer, not yours",
		"end your turn asking it as Sentinel wrote it",
		"Do not answer it yourself, and never write that the user said what they did not.",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the verify skill does not say: %s", want)
		}
	}
	var resume mcp.Tool
	for _, tool := range mcpTools(Env{}) {
		if tool.Name == "sentinel_resume_run" {
			resume = tool
		}
	}
	schema, err := json.Marshal(resume.InputSchema)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(schema), "never answer it yourself") {
		t.Errorf("sentinel_resume_run does not say the reply is the user's answer: %s", schema)
	}
}

// Measured on 2026-12-05: handed tasks with their acceptance criteria, the agent sent
// Sentinel "a one or two sentence task", as the skill and the tool said, and each lost
// what QA then never checked: "Explicit list of risks", "Types and constraints match
// the approved spec", "with no empty rows". A task the user gave goes as written.
func TestATaskTheUserGaveGoesAsTheyWroteIt(t *testing.T) {
	served, err := instructionText("skill", "verify")
	if err != nil {
		t.Fatal(err)
	}
	text := strings.Join(strings.Fields(served), " ")
	for _, want := range []string{
		"When the user handed you the task, pass it as they wrote it",
		"with every acceptance criterion, requirement and verification step word for word",
		"what you leave out of it is checked by nobody",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the verify skill does not say: %s", want)
		}
	}
	if strings.Contains(text, "with a one or two sentence `task`") {
		t.Errorf("the verify skill still asks for a task of one or two sentences")
	}
	var run mcp.Tool
	for _, tool := range mcpTools(Env{}) {
		if tool.Name == "sentinel_run_task" {
			run = tool
		}
	}
	schema, err := json.Marshal(run.InputSchema)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"A task the user gave you goes as they wrote it",
		"with every acceptance criterion, requirement and verification step word for word",
	} {
		if !strings.Contains(string(schema), want) {
			t.Errorf("sentinel_run_task does not say: %s\n%s", want, schema)
		}
	}
}
