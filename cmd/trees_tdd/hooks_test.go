package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestMergeHookSettingsIntoEmpty(t *testing.T) {
	out, err := mergeHookSettings([]byte(`{}`))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	var s settingsFile
	if err := json.Unmarshal(out, &s); err != nil {
		t.Fatalf("output is not valid JSON: %v", err)
	}
	assertHasTreesTDDHooks(t, s)
}

func TestMergeHookSettingsIdempotent(t *testing.T) {
	first, _ := mergeHookSettings([]byte(`{}`))
	second, err := mergeHookSettings(first)
	if err != nil {
		t.Fatalf("unexpected error on second merge: %v", err)
	}

	var s settingsFile
	json.Unmarshal(second, &s)

	// Should not duplicate entries.
	preCount := countTreesTDDHooks(s.Hooks.PreToolUse)
	postCount := countTreesTDDHooks(s.Hooks.PostToolUse)
	if preCount != 1 {
		t.Errorf("expected 1 PreToolUse trees-tdd hook, got %d", preCount)
	}
	if postCount != 1 {
		t.Errorf("expected 1 PostToolUse trees-tdd hook, got %d", postCount)
	}
}

func TestMergeHookSettingsPreservesOtherHooks(t *testing.T) {
	existing := `{
		"hooks": {
			"PostToolUse": [
				{"matcher": "Bash", "hooks": [{"type": "command", "command": "echo other-tool"}]}
			]
		}
	}`
	out, err := mergeHookSettings([]byte(existing))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	var s settingsFile
	json.Unmarshal(out, &s)

	// The "Bash" matcher from the other tool must still be there.
	foundOther := false
	for _, m := range s.Hooks.PostToolUse {
		if m.Matcher == "Bash" {
			foundOther = true
		}
	}
	if !foundOther {
		t.Error("existing non-trees-tdd hook was removed")
	}
	assertHasTreesTDDHooks(t, s)
}

func TestMergeHookSettingsPreservesOtherTopLevelKeys(t *testing.T) {
	existing := `{"permissions": {"allow": ["Bash"]}, "hooks": {}}`
	out, err := mergeHookSettings([]byte(existing))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(string(out), `"permissions"`) {
		t.Error("top-level 'permissions' key was dropped")
	}
}

// --- helpers ---

func assertHasTreesTDDHooks(t *testing.T, s settingsFile) {
	t.Helper()
	if countTreesTDDHooks(s.Hooks.PreToolUse) == 0 {
		t.Error("no trees-tdd PreToolUse hook found")
	}
	if countTreesTDDHooks(s.Hooks.PostToolUse) == 0 {
		t.Error("no trees-tdd PostToolUse hook found")
	}
}

func countTreesTDDHooks(matchers []hookMatcher) int {
	n := 0
	for _, m := range matchers {
		for _, h := range m.Hooks {
			if strings.Contains(h.Command, "trees-tdd") {
				n++
			}
		}
	}
	return n
}
