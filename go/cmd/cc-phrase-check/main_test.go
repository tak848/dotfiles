package main

import (
	"bytes"
	"encoding/json/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func runCommand(t *testing.T, cwd, command string, env map[string]string) string {
	t.Helper()
	in, err := json.Marshal(map[string]any{"cwd": cwd, "tool_name": "Bash", "tool_input": map[string]string{"command": command}})
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := run(bytes.NewReader(in), &out, func(k string) string { return env[k] }); err != nil {
		t.Fatal(err)
	}
	return out.String()
}

func denied(out string) bool {
	return strings.Contains(out, `"permissionDecision":"deny"`)
}

func TestDeniesPublishingCommands(t *testing.T) {
	t.Parallel()
	for _, command := range []string{
		`git commit -m "fix: 設定が黙って無視されるのを直す"`,
		`git -C /repo commit -m "安全側に倒す"`,
		"git add a && git commit -F - <<'EOF'\nfix: 未確認の項目を潰す\nEOF",
		`gh pr create --title t --body "別の issue に逃がした"`,
		"gh pr edit 1 --body \"$(cat <<'EOF'\n## Why\n名指しするほうが効く。\nEOF\n)\"",
		`gh pr comment 1 -b "黙って捨てていた"`,
		`gh issue comment 2 --body "安全側に倒す"`,
		`gh api repos/o/r/pulls/1/comments/2/replies -f body="黙って消える (by Claude Code)"`,
	} {
		if out := runCommand(t, "/repo", command, nil); !denied(out) {
			t.Errorf("command %q: got %q, want deny", command, out)
		}
	}
}

func TestReadsBodyFiles(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "body.md"), []byte("## Why\n設定が黙って無視される。\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "ok.md"), []byte("## Why\n「黙って」を使わない。\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for command, want := range map[string]bool{
		"gh pr create --title t --body-file body.md":                         true,
		"gh pr create --title t -F " + filepath.Join(dir, "body.md"):         true,
		"gh pr edit 1 --body-file=body.md":                                   true,
		"git commit -F body.md":                                              true,
		"gh api -X PUT repos/o/r/pulls/1/artifacts/a -F body=@body.md":       true,
		"gh pr create --title t --body-file ok.md":                           false,
		"gh pr create --title t --body-file missing.md":                      false,
		"gh api -X PUT repos/o/r/pulls/1/artifacts/a -f body=@body.md -f x=": false,
	} {
		if got := denied(runCommand(t, dir, command, nil)); got != want {
			t.Errorf("command %q: deny=%v, want %v", command, got, want)
		}
	}
}

func TestPassesOtherCommandsAndMentions(t *testing.T) {
	t.Parallel()
	for _, command := range []string{
		`grep -n 黙って README.md`,
		`echo "安全側に倒す"`,
		`git log --grep 黙って`,
		`git commit -m "docs: 「黙って」を言い換える"`,
		"gh pr create --title t --body \"`黙って` を使わない\"",
		`gh pr view 1 --json body`,
		`gh api repos/o/r/pulls/1`,
		`git commit -m "fix: typo`, // 解析できないコマンドは通す
	} {
		if out := runCommand(t, "/repo", command, nil); out != "" {
			t.Errorf("command %q: got %q, want no output", command, out)
		}
	}
}

func TestDisabledAndBadInput(t *testing.T) {
	t.Parallel()
	for _, v := range []string{"0", "false", " OFF ", "no"} {
		if out := runCommand(t, "/repo", `git commit -m "黙って"`, map[string]string{"CC_PHRASE_CHECK": v}); out != "" {
			t.Errorf("CC_PHRASE_CHECK=%q: got %q", v, out)
		}
	}
	for _, in := range []string{"", "{", `{"tool_name":"Read","tool_input":{"command":"git commit -m 黙って"}}`, `{"tool_name":"Bash"}`} {
		var out bytes.Buffer
		if err := run(strings.NewReader(in), &out, func(string) string { return "" }); err != nil || out.Len() != 0 {
			t.Errorf("input %q: out=%q err=%v", in, out.String(), err)
		}
	}
}

func TestDenyReasonNamesTheWord(t *testing.T) {
	t.Parallel()
	out := runCommand(t, "/repo", `git commit -m "設定が黙って無視される"`, nil)
	var got struct {
		HookSpecificOutput struct {
			Reason string `json:"permissionDecisionReason"`
		} `json:"hookSpecificOutput"`
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"「黙って」", "設定が黙って無視される", "言い換えの例", "もう一度実行しろ"} {
		if !strings.Contains(got.HookSpecificOutput.Reason, s) {
			t.Errorf("reason %q does not contain %q", got.HookSpecificOutput.Reason, s)
		}
	}
}
