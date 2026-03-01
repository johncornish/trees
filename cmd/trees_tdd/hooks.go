package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const (
	precheckCmd = `INPUT=$(cat); FILE=$(echo "$INPUT" | jq -r '.tool_input.file_path // empty'); if [ -z "$FILE" ]; then exit 0; fi; trees-tdd precheck "$FILE"`
	checkCmd    = `INPUT=$(cat); FILE=$(echo "$INPUT" | jq -r '.tool_input.file_path // empty'); if [ -z "$FILE" ]; then exit 0; fi; trees-tdd check "$FILE"`
)

type hookEntry struct {
	Type    string `json:"type"`
	Command string `json:"command"`
}

type hookMatcher struct {
	Matcher string      `json:"matcher"`
	Hooks   []hookEntry `json:"hooks"`
}

type hooksBlock struct {
	PreToolUse  []hookMatcher `json:"PreToolUse,omitempty"`
	PostToolUse []hookMatcher `json:"PostToolUse,omitempty"`
}

// settingsFile is a partial view of .claude/settings.json for marshalling.
// Unknown top-level keys are preserved via the raw map.
type settingsFile struct {
	Hooks hooksBlock `json:"hooks"`
}

// mergeHookSettings adds or updates trees-tdd PreToolUse/PostToolUse hooks
// in the given settings JSON. Idempotent — existing trees-tdd entries are
// replaced in place; all other content is preserved.
func mergeHookSettings(existing []byte) ([]byte, error) {
	// Parse into a generic map to preserve unknown top-level keys.
	raw := map[string]json.RawMessage{}
	if len(existing) > 0 {
		if err := json.Unmarshal(existing, &raw); err != nil {
			return nil, fmt.Errorf("parsing settings JSON: %w", err)
		}
	}

	// Parse existing hooks block (or start fresh).
	var hooks hooksBlock
	if hooksRaw, ok := raw["hooks"]; ok {
		json.Unmarshal(hooksRaw, &hooks) //nolint:errcheck — empty block on failure is fine
	}

	treestddPre := hookMatcher{
		Matcher: "Edit|Write",
		Hooks:   []hookEntry{{Type: "command", Command: precheckCmd}},
	}
	treestddPost := hookMatcher{
		Matcher: "Edit|Write",
		Hooks:   []hookEntry{{Type: "command", Command: checkCmd}},
	}

	hooks.PreToolUse = upsertTreesTDD(hooks.PreToolUse, treestddPre)
	hooks.PostToolUse = upsertTreesTDD(hooks.PostToolUse, treestddPost)

	hooksJSON, err := json.Marshal(hooks)
	if err != nil {
		return nil, err
	}
	raw["hooks"] = hooksJSON

	return json.MarshalIndent(raw, "", "  ")
}

// upsertTreesTDD replaces the first trees-tdd entry in matchers with entry,
// or appends if none exists.
func upsertTreesTDD(matchers []hookMatcher, entry hookMatcher) []hookMatcher {
	for i, m := range matchers {
		for _, h := range m.Hooks {
			if strings.Contains(h.Command, "trees-tdd") {
				matchers[i] = entry
				return matchers
			}
		}
	}
	return append(matchers, entry)
}

func cmdInstallHooks(args []string, stdout, stderr io.Writer) error {
	global := len(args) > 0 && args[0] == "--global"

	var settingsPath string
	if global {
		home, err := os.UserHomeDir()
		if err != nil {
			return fmt.Errorf("finding home dir: %w", err)
		}
		settingsPath = filepath.Join(home, ".claude", "settings.json")
	} else {
		repoRoot, err := detectRepoRoot()
		if err != nil {
			return fmt.Errorf("detecting repo root: %w", err)
		}
		settingsPath = filepath.Join(repoRoot, ".claude", "settings.json")
	}

	existing, err := os.ReadFile(settingsPath)
	if os.IsNotExist(err) {
		existing = []byte("{}")
	} else if err != nil {
		return fmt.Errorf("reading %s: %w", settingsPath, err)
	}

	merged, err := mergeHookSettings(existing)
	if err != nil {
		return fmt.Errorf("merging hooks: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(settingsPath), 0755); err != nil {
		return err
	}
	if err := os.WriteFile(settingsPath, merged, 0644); err != nil {
		return fmt.Errorf("writing %s: %w", settingsPath, err)
	}

	scope := "project"
	if global {
		scope = "global"
	}
	fmt.Fprintf(stdout, "trees-tdd hooks installed in %s settings (%s)\n", scope, settingsPath)
	return nil
}
