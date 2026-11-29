package cli

import (
	"embed"
	"fmt"
	"sort"
	"strings"

	"github.com/Chisu-Technologies/sentinel-dev/internal/mcp"
)

// The plugin's skills, in full. The plugin's own SKILL.md files are stubs that
// ask sentinel_instructions for this text: the plugin updates apart from this
// binary, so keeping the text here, once, means an old plugin never runs a
// newer Sentinel with stale instructions.
//
//go:embed skills/*.md
var instructionSkills embed.FS

// instructionsAnswer is one part of the text sentinel_instructions serves.
type instructionsAnswer struct {
	Kind         string `json:"kind"`
	Name         string `json:"name"`
	Version      string `json:"version"`
	Instructions string `json:"instructions"`
	Part         int    `json:"part"`
	Parts        int    `json:"parts"`
	Next         string `json:"next,omitempty"`
}

// stripFrontmatter drops the header a plugin file starts with and the blank
// space around the text.
func stripFrontmatter(data string) string {
	text := strings.ReplaceAll(data, "\r\n", "\n")
	if strings.HasPrefix(text, "---\n") {
		if end := strings.Index(text[4:], "\n---\n"); end >= 0 {
			text = text[4+end+5:]
		}
	}
	return strings.TrimSpace(text)
}

// instructionNames lists the names of one kind, as sentinel_instructions takes them.
func instructionNames(fsys embed.FS, dir string) []string {
	entries, _ := fsys.ReadDir(dir)
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, strings.TrimSuffix(e.Name(), ".md"))
	}
	sort.Strings(names)
	return names
}

// instructionText is the full text of one role or skill of the plugin.
func instructionText(kind, name string) (string, error) {
	var fsys embed.FS
	var dir string
	switch kind {
	case "role":
		fsys, dir = attendRoles, "roles"
	case "skill":
		fsys, dir = instructionSkills, "skills"
	default:
		return "", fmt.Errorf("kind %q is not one Sentinel serves: it is \"role\" or \"skill\"", kind)
	}
	known := instructionNames(fsys, dir)
	for _, k := range known {
		if k == name {
			data, err := fsys.ReadFile(dir + "/" + name + ".md")
			if err != nil {
				return "", err
			}
			return stripFrontmatter(string(data)), nil
		}
	}
	return "", fmt.Errorf("there is no %s named %q; the %ss are: %s", kind, name, kind, strings.Join(known, ", "))
}

// mcpInstructionsFor answers sentinel_instructions. It needs no server and no
// sign-in: the text is built into this binary.
func mcpInstructionsFor(version, kind, name string, part int) mcp.Result {
	text, err := instructionText(kind, name)
	if err != nil {
		return mcp.Result{Text: err.Error(), IsError: true}
	}
	parts := splitParts(text, sessionPartBytes)
	if part == 0 {
		part = 1
	}
	if part < 1 || part > len(parts) {
		return mcp.Result{Text: fmt.Sprintf("the %s %q has %d parts; part %d is not one of them", kind, name, len(parts), part), IsError: true}
	}
	answer := instructionsAnswer{
		Kind: kind, Name: name, Version: version,
		Instructions: parts[part-1], Part: part, Parts: len(parts),
	}
	if part < len(parts) {
		answer.Next = fmt.Sprintf("This is part %d of %d. Before you do anything else, call sentinel_instructions again "+
			"with the same kind and name and \"part\": %d, and go on to part %d: you need all of them.", part, len(parts), part+1, len(parts))
	}
	return mcpJSON(answer)
}
