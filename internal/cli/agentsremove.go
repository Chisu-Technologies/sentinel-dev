package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/Chisu-Technologies/sentinel-dev/internal/execx"
)

// removeAgents takes Sentinel out of the coding agents `agents` adds it to.
// There was no way to: on 2026-12-14 a reinstall needed the hook of Claude
// Code and Codex's table removed by hand, and the entry of the Claude app was
// missed. Each result says removed, absent, would_remove, not_installed or
// failed.
//
// Claude Code has a command to remove a server, so that command does it. The
// others are files: Codex's table and the entries in the JSON settings are
// taken out where `agents` looks for them, and nothing else in a file changes.
// The Claude Code plugin is not something `agents` installs, so it stays.
func removeAgents(ctx context.Context, env Env, dry bool) []agentResult {
	return []agentResult{
		claudeCodeRemoval(ctx, env, dry),
		codexRemoval(env, dry),
		homeServerRemoval(env, dry, "Gemini CLI", ".gemini", "settings.json"),
		homeServerRemoval(env, dry, "Cursor", ".cursor", "mcp.json"),
		claudeAppRemoval(env, dry),
		claudeCodeLimitRemoval(env, dry),
	}
}

// printRemoved writes one line per agent, as `agents` does.
func printRemoved(env Env, results []agentResult) {
	labels := map[string]string{
		"removed": "removed", "absent": "has no Sentinel", "would_remove": "would be removed",
		"not_installed": "not installed", "failed": "failed",
	}
	for _, r := range results {
		line := fmt.Sprintf("%-12s %s", r.Agent, labels[r.Status])
		if r.Detail != "" {
			line += ": " + r.Detail
		}
		fmt.Fprintln(env.Stdout, line)
	}
}

func claudeCodeRemoval(ctx context.Context, env Env, dry bool) agentResult {
	const label = "Claude Code"
	if _, err := env.Runner.LookPath("claude"); err != nil {
		return agentResult{Agent: label, Status: "not_installed"}
	}
	res, err := env.Runner.Run(ctx, execx.Command{Name: "claude", Args: []string{"mcp", "get", mcpServerName}})
	if err != nil {
		return agentResult{Agent: label, Status: "failed", Detail: err.Error()}
	}
	if res.ExitCode != 0 {
		// The plugin's server is not one `claude mcp get` finds.
		if claudeCodeHasPlugin(ctx, env) {
			return agentResult{Agent: label, Status: "absent", Detail: "its plugin stays; to remove it: claude plugin uninstall " + claudeCodePlugin}
		}
		return agentResult{Agent: label, Status: "absent"}
	}
	// The scope `agents` adds it in: a server a repository declares is the
	// repository's, and stays.
	args := []string{"mcp", "remove", "--scope", "user", mcpServerName}
	if dry {
		return agentResult{Agent: label, Status: "would_remove", Detail: "claude " + strings.Join(args, " ")}
	}
	res, err = env.Runner.Run(ctx, execx.Command{Name: "claude", Args: args})
	if err != nil {
		return agentResult{Agent: label, Status: "failed", Detail: err.Error()}
	}
	if res.ExitCode != 0 {
		return agentResult{Agent: label, Status: "failed", Detail: firstLine(res.Stderr, res.Stdout)}
	}
	return agentResult{Agent: label, Status: "removed"}
}

// codexRemoval takes Sentinel's table out of ~/.codex/config.toml, the file
// the Codex command and its desktop apps share, whichever of them wrote it.
func codexRemoval(env Env, dry bool) agentResult {
	const label = "Codex"
	if env.HomeDir == "" {
		return agentResult{Agent: label, Status: "not_installed"}
	}
	path := filepath.Join(env.HomeDir, ".codex", "config.toml")
	info, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return agentResult{Agent: label, Status: "not_installed"}
	}
	if err != nil {
		return agentResult{Agent: label, Status: "failed", Detail: err.Error()}
	}
	original, err := os.ReadFile(path)
	if err != nil {
		return agentResult{Agent: label, Status: "failed", Detail: err.Error()}
	}
	cleaned, found := withoutTOMLTable(string(original), "mcp_servers."+mcpServerName)
	if !found {
		return agentResult{Agent: label, Status: "absent"}
	}
	if dry {
		return agentResult{Agent: label, Status: "would_remove", Detail: "edit " + path}
	}
	if err := os.WriteFile(path, []byte(cleaned), info.Mode().Perm()); err != nil {
		return agentResult{Agent: label, Status: "failed", Detail: err.Error()}
	}
	removeCopy(path)
	return agentResult{Agent: label, Status: "removed"}
}

// withoutTOMLTable returns text without a table and the tables under it
// ([name] and [name.sub]), and whether it held one. The blank lines before the
// table stay only when something follows it, so a table `agents` appended goes
// together with the line that separated it, and one in the middle leaves its
// neighbours apart as they were. Line endings are kept.
func withoutTOMLTable(text, name string) (string, bool) {
	var out strings.Builder
	var blanks []string
	skipping, found := false, false
	for _, line := range strings.SplitAfter(text, "\n") {
		if line == "" {
			continue
		}
		trimmed := strings.TrimSpace(line)
		if table, ok := tomlTableName(trimmed); ok {
			skipping = table == name || strings.HasPrefix(table, name+".")
			found = found || skipping
		}
		switch {
		case skipping:
		case trimmed == "":
			blanks = append(blanks, line)
		default:
			for _, blank := range blanks {
				out.WriteString(blank)
			}
			blanks = blanks[:0]
			out.WriteString(line)
		}
	}
	if !skipping {
		for _, blank := range blanks {
			out.WriteString(blank)
		}
	}
	return out.String(), found
}

// tomlTableName is the name a line opens a table with: [name] or [[name]].
func tomlTableName(trimmed string) (string, bool) {
	if !strings.HasPrefix(trimmed, "[") {
		return "", false
	}
	end := strings.Index(trimmed, "]")
	if end < 0 {
		return "", false
	}
	return strings.TrimSpace(strings.TrimPrefix(trimmed[1:end], "[")), true
}

// homeServerRemoval takes Sentinel out of mcpServers in a JSON settings file
// under the home folder: Gemini CLI's and Cursor's.
func homeServerRemoval(env Env, dry bool, label, folder, file string) agentResult {
	if env.HomeDir == "" {
		return agentResult{Agent: label, Status: "not_installed"}
	}
	dir := filepath.Join(env.HomeDir, folder)
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		return agentResult{Agent: label, Status: "not_installed"}
	}
	return removeFromJSONSettings(label, filepath.Join(dir, file), dry, withoutServer)
}

func claudeAppRemoval(env Env, dry bool) agentResult {
	const label = "Claude app"
	path := claudeAppConfig(env)
	if path == "" {
		return agentResult{Agent: label, Status: "not_installed"}
	}
	return removeFromJSONSettings(label, path, dry, withoutServer)
}

// withoutServer takes Sentinel out of a document's mcpServers and says whether
// it was there. An mcpServers it leaves empty goes too: `agents` creates it.
func withoutServer(doc map[string]any) bool {
	servers, _ := doc["mcpServers"].(map[string]any)
	if _, ok := servers[mcpServerName]; !ok {
		return false
	}
	delete(servers, mcpServerName)
	if len(servers) == 0 {
		delete(doc, "mcpServers")
	}
	return true
}

// claudeCodeLimitRemoval takes the limit warning out of Claude Code's user
// settings: every StopFailure hook that runs it, whichever binary path it was
// written with, and the groups and keys that leaves empty.
func claudeCodeLimitRemoval(env Env, dry bool) agentResult {
	const label = claudeCodeLimitLabel
	config := env.getenv("CLAUDE_CONFIG_DIR")
	if config == "" {
		if env.HomeDir == "" {
			return agentResult{Agent: label, Status: "not_installed"}
		}
		config = filepath.Join(env.HomeDir, ".claude")
	}
	if info, err := os.Stat(config); err != nil || !info.IsDir() {
		return agentResult{Agent: label, Status: "not_installed"}
	}
	return removeFromJSONSettings(label, filepath.Join(config, "settings.json"), dry, func(doc map[string]any) bool {
		hooks, _ := doc["hooks"].(map[string]any)
		groups, _ := hooks["StopFailure"].([]any)
		if !hasLimitHook(groups) {
			return false
		}
		var kept []any
		for _, g := range groups {
			group, _ := g.(map[string]any)
			inner, _ := group["hooks"].([]any)
			var others []any
			for _, h := range inner {
				if !hasLimitHook([]any{map[string]any{"hooks": []any{h}}}) {
					others = append(others, h)
				}
			}
			switch {
			case len(others) == len(inner):
				kept = append(kept, g)
			case len(others) > 0:
				group["hooks"] = others
				kept = append(kept, group)
			}
		}
		if len(kept) > 0 {
			hooks["StopFailure"] = kept
		} else {
			delete(hooks, "StopFailure")
		}
		if len(hooks) == 0 {
			delete(doc, "hooks")
		}
		return true
	})
}

// removeFromJSONSettings is editJSONSettings for taking something out. remove
// changes the document and says whether it did; false means Sentinel was not
// there. A file that is not plain JSON is never rewritten.
func removeFromJSONSettings(label, path string, dry bool, remove func(doc map[string]any) bool) agentResult {
	original, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return agentResult{Agent: label, Status: "absent"}
	}
	if err != nil {
		return agentResult{Agent: label, Status: "failed", Detail: err.Error()}
	}
	doc := map[string]any{}
	if len(bytes.TrimSpace(original)) > 0 {
		if err := json.Unmarshal(original, &doc); err != nil {
			return agentResult{Agent: label, Status: "failed", Detail: path + " is not JSON; take Sentinel out of it by hand"}
		}
	}
	if !remove(doc) {
		return agentResult{Agent: label, Status: "absent"}
	}
	if dry {
		return agentResult{Agent: label, Status: "would_remove", Detail: "edit " + path}
	}
	data, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return agentResult{Agent: label, Status: "failed", Detail: err.Error()}
	}
	mode := fs.FileMode(0o644)
	if info, err := os.Stat(path); err == nil {
		mode = info.Mode().Perm()
	}
	if err := os.WriteFile(path, append(data, '\n'), mode); err != nil {
		return agentResult{Agent: label, Status: "failed", Detail: err.Error()}
	}
	removeCopy(path)
	return agentResult{Agent: label, Status: "removed"}
}

// removeCopy removes the copy `agents` kept of a file before it added
// Sentinel. With Sentinel taken out again it is a copy of nothing the person
// needs, and it was left behind on every machine.
func removeCopy(path string) {
	_ = os.Remove(path + ".before-sentinel")
}
