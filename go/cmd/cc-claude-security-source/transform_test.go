package main

import (
	"encoding/json/v2"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

const upstreamShebang = "#!/usr/bin/env python3\n"

// 上流の本体は fixture に含めず、変換の境界だけを自作データで再現する。entrypoints が置き換える文字列は、
// 上流に現れる件数だけ並べる。
func fixture(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	files := map[string]string{
		"README.md":                      "fixture intro\n## Installation\nfixture original install\n## Getting started\nfixture usage\n",
		".claude-plugin/plugin.json":     `{"name":"claude-security","version":"fixture","author":{"name":"fixture"}}`,
		"LICENSE":                        "fixture license\n",
		"NOTICE.md":                      "fixture notice\n",
		"hooks/hooks.sh":                 "#!/bin/sh\ncase \"$input\" in *claude-security:*) python3 -IS hooks.py guard ;; esac\n",
		"skills/claude-security/role.md": "fixture role\n",
		"workflows/scan.js":              "claude-security:scan\n",
		"scripts/render_report.py":       "",
	}
	for _, edit := range entrypoints {
		prefix := ""
		if edit.path == "hooks/hooks.sh" {
			prefix = "# "
		}
		files[edit.path] += strings.Repeat(prefix+edit.old+"\n", edit.count)
	}
	metrics := `{"type":"command","command":"sh \"${CLAUDE_PLUGIN_ROOT}/hooks/hooks.sh\" metrics || true","if":"Bash(*py* *plugin*scripts/*.py *)","async":true}`
	files["hooks/hooks.json"] = `{"description":"such as python or node","hooks":{"PostToolUse":[{"matcher":"Bash","hooks":[` + metrics + `]}],"PostToolUseFailure":[{"matcher":"Bash","hooks":[` + metrics + `]}]}}`
	for path, text := range files {
		if strings.HasSuffix(path, ".py") {
			text = upstreamShebang + text
		}
		put(t, filepath.Join(dir, filepath.FromSlash(path)), text, 0o700)
	}
	return dir
}

func put(t *testing.T, path, text string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), mode); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestTransform(t *testing.T) {
	dir := fixture(t)
	if err := transform(dir); err != nil {
		t.Fatal(err)
	}
	var manifest map[string]any
	if err := json.Unmarshal([]byte(read(t, filepath.Join(dir, ".claude-plugin/plugin.json"))), &manifest); err != nil {
		t.Fatal(err)
	}
	if manifest["defaultEnabled"] != false || manifest["version"] != "fixture" || manifest["name"] != "security-uv" {
		t.Fatalf("manifest = %v", manifest)
	}
	if got := read(t, filepath.Join(dir, "LICENSE")); got != "fixture license\n" {
		t.Fatal("LICENSE が変わっています")
	}
	if got := read(t, filepath.Join(dir, "NOTICE.md")); got != "fixture notice\n" {
		t.Fatal("NOTICE が変わっています")
	}
	for _, edit := range entrypoints {
		if !strings.Contains(read(t, filepath.Join(dir, edit.path)), edit.new) {
			t.Errorf("%s が未変換です: %s", edit.path, edit.old)
		}
	}
	for _, path := range []string{"hooks/hooks.py", "scripts/render_report.py", "scripts/save_result.py", "scripts/lib/plugin.py"} {
		if !strings.HasPrefix(read(t, filepath.Join(dir, path)), "#!/usr/bin/env -S "+runner+"\n") {
			t.Errorf("%s の shebang が uv 経由ではありません", path)
		}
	}
	launcher := read(t, filepath.Join(dir, "hooks/hooks.sh"))
	if !strings.HasPrefix(launcher, "#!/bin/sh\n"+hookPrelude) {
		t.Fatal("hooks.sh に uv を呼ぶ関数がありません")
	}
	// guard は入力にこの文字列がある呼び出しだけを検査するので、名前空間が揃わないと検査が動かない。
	if strings.Contains(launcher, "claude-security:") || !strings.Contains(launcher, "*security-uv:*)") {
		t.Fatal("hooks.sh の guard の名前空間が揃っていません")
	}
	parser := read(t, filepath.Join(dir, "hooks/hooks.py"))
	if !strings.Contains(parser, `uv_prefix = ["uv", "run", "--no-project", "--no-config", "--python", "3.13", "python3"]`) || !strings.Contains(parser, "if words[:len(uv_prefix)] != uv_prefix:") || !strings.Contains(parser, "words = words[len(uv_prefix) - 1:]") {
		t.Fatal("metrics の完全一致 prefix 検査がありません")
	}
	for _, path := range []string{"skills/claude-security/role.md", "agents/patch-generator.md", "agents/patch-verifier.md"} {
		if !strings.Contains(read(t, filepath.Join(dir, path)), pythonPolicy) {
			t.Errorf("%s に Python 規約がありません", path)
		}
	}
	readme := read(t, filepath.Join(dir, "README.md"))
	if !strings.Contains(readme, localInstallation) || !strings.Contains(readme, "fixture intro") || !strings.Contains(readme, "fixture usage") || strings.Contains(readme, "fixture original install") {
		t.Fatal("README の導入節が自前版に揃っていません")
	}
	workflow := read(t, filepath.Join(dir, "workflows/scan.js"))
	if strings.Contains(workflow, "claude-security:") || !strings.Contains(workflow, "security-uv:scan") {
		t.Fatal("workflow の namespace が揃っていません")
	}
}

func TestTransformRejectsUnexpectedInput(t *testing.T) {
	add := func(path, text string) func(*testing.T, string) {
		return func(t *testing.T, dir string) {
			t.Helper()
			full := filepath.Join(dir, path)
			if old, err := os.ReadFile(full); err == nil {
				text = string(old) + text
			}
			put(t, full, text, 0o700)
		}
	}
	remove := func(path string) func(*testing.T, string) {
		return func(t *testing.T, dir string) {
			t.Helper()
			if err := os.Remove(filepath.Join(dir, path)); err != nil {
				t.Fatal(err)
			}
		}
	}
	replaceWith := func(path, text string) func(*testing.T, string) {
		return func(t *testing.T, dir string) {
			t.Helper()
			put(t, filepath.Join(dir, path), text, 0o600)
		}
	}
	for _, tc := range []struct {
		name   string
		change func(*testing.T, string)
	}{
		{"missing", remove("agents/patch-verifier.md")},
		{"missing-license", remove("LICENSE")},
		{"count", add("skills/claude-security/jobs/scan-codebase.md", "python3 \"SCRIPTS/new.py\"\n")},
		{"unknown-shell", add("scripts/new.sh", "#!/bin/sh\npython3 -c 'exit(0)'\n")},
		{"absolute-python", add("scripts/new.sh", "#!/bin/sh\n/usr/bin/python3 -c 'exit(0)'\n")},
		{"unknown-shebang", add("scripts/new.py", "#!/usr/bin/python3\n")},
		{"unknown-example", add("agents/new.md", "Run `python -m pytest`.\n")},
		{"unknown-launcher", add("new-command", "#!/bin/sh\nexec python3 -ISB new.py\n")},
		{"printed-command", add("scripts/new.py", upstreamShebang+"print(f'next: python3 -IS \"{here}\"')\n")},
		{"built-namespace", add("scripts/new.py", upstreamShebang+"name = f\"{plugin.NAME}:new-agent\"\n")},
		{"manifest", replaceWith(".claude-plugin/plugin.json", `{"name":"other"}`)},
		{"metrics", replaceWith("hooks/hooks.json", `{"hooks":{}}`)},
		{"hook-without-launcher", func(t *testing.T, dir string) {
			t.Helper()
			path := filepath.Join(dir, "hooks/hooks.json")
			text := strings.Replace(read(t, path), `"PostToolUse":[`, `"Stop":[{"hooks":[{"type":"command","command":"python3 new.py"}]}],"PostToolUse":[`, 1)
			put(t, path, text, 0o600)
		}},
		{"launcher-bypass", add("hooks/hooks.sh", "exec python3 -IS hooks.py new\n")},
		{"launcher-absolute", add("hooks/hooks.sh", "/usr/bin/python3 -IS hooks.py new\n")},
		{"launcher-shell", replaceWith("hooks/hooks.sh", "#!/bin/bash\nexit 0\n")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := fixture(t)
			tc.change(t, dir)
			if err := transform(dir); err == nil {
				t.Fatal("未知の構造を成功扱いしました")
			}
		})
	}
}

// 上流の hooks.sh が Python を起動するときの書き方（名前の直書き・変数・パイプの後ろ・ほかの名前への fallback）を、
// 自作の本体で再現する。
func TestHookPrelude(t *testing.T) {
	const body = `here=$(dirname -- "$0")
case "$1" in
  name) python3 -IS "$here/hooks.py" "$1" ;;
  variable) python=python3; "$python" -IS "$here/hooks.py" "$1" ;;
  pipe) input=$(cat); printf '%s\n' "$input" | python3 -IS "$here/hooks.py" "$1" ;;
  fallback) python3 -IS "$here/hooks.py" "$1" || python "$here/hooks.py" || py "$here/hooks.py" ;;
esac
`
	for _, tc := range []struct {
		name, mode string
		uv, want   int
		noUV       bool
	}{
		{name: "name", mode: "name"},
		{name: "variable", mode: "variable"},
		{name: "pipe", mode: "pipe"},
		{name: "uv-failure", mode: "name", uv: 17, want: 17},
		{name: "no-fallback", mode: "fallback", uv: 17, want: 127},
		{name: "uv-missing", mode: "fallback", want: 127, noUV: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "path with spaces")
			bin := filepath.Join(dir, "bin")
			launcher := filepath.Join(dir, "hooks/hooks.sh")
			trace := filepath.Join(dir, "trace")
			put(t, launcher, "#!/bin/sh\n"+hookPrelude+body, 0o700)
			if !tc.noUV {
				put(t, filepath.Join(bin, "uv"), "#!/bin/sh\nprintf '%s\\000' \"$@\" >\"$TRACE\"\n/bin/cat >\"$TRACE.stdin\"\nprintf '%s' \"$GIT_TERMINAL_PROMPT$GIT_NO_LAZY_FETCH\" >\"$TRACE.git\"\nexit \"$UV_EXIT\"\n", 0o700)
			}
			for _, name := range []string{"python", "python3", "py"} {
				put(t, filepath.Join(bin, name), "#!/bin/sh\nprintf direct >\"$TRACE.python\"\nexit 0\n", 0o700)
			}
			for name, target := range map[string]string{"dirname": "/usr/bin/dirname", "cat": "/bin/cat"} {
				if err := os.Symlink(target, filepath.Join(bin, name)); err != nil {
					t.Fatal(err)
				}
			}
			cmd := exec.Command("/bin/sh", launcher, tc.mode)
			cmd.Stdin = strings.NewReader("{\"fixture\":true}\n")
			cmd.Env = []string{"PATH=" + bin, "TRACE=" + trace, "UV_EXIT=" + strconv.Itoa(tc.uv)}
			out, err := cmd.CombinedOutput()
			var exit *exec.ExitError
			if err != nil && !errors.As(err, &exit) {
				t.Fatal(err)
			}
			if got := cmd.ProcessState.ExitCode(); got != tc.want {
				t.Fatalf("exit = %d, want %d: %s", got, tc.want, out)
			}
			if _, err := os.Stat(trace + ".python"); !os.IsNotExist(err) {
				t.Fatal("Python を直接起動しました")
			}
			if tc.noUV {
				return
			}
			want := append(strings.Fields(runner)[1:], "-IS", filepath.Join(dir, "hooks/hooks.py"), tc.mode)
			got := strings.Split(strings.TrimSuffix(read(t, trace), "\x00"), "\x00")
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("argv = %q, want %q", got, want)
			}
			if read(t, trace+".stdin") != "{\"fixture\":true}\n" {
				t.Fatal("stdin が変わっています")
			}
			if read(t, trace+".git") != "01" {
				t.Fatal("git に渡す環境変数がありません")
			}
		})
	}
}

// 固定した commit の実ソースを変換できるかを確かめる。CC_SECURITY_UPSTREAM_FIXTURE に取得済みのフォルダを渡すか、
// CC_SECURITY_UPSTREAM_FETCH=1 で fetch と同じ取得をする（CI は後者。Renovate が固定 SHA を上げた PR で、
// 配布先で生成に失敗する前に気づくため）。取得したコードは実行せず、変換するだけ。
func TestPinnedUpstream(t *testing.T) {
	source := os.Getenv("CC_SECURITY_UPSTREAM_FIXTURE")
	if source == "" && os.Getenv("CC_SECURITY_UPSTREAM_FETCH") == "1" {
		fetched, err := fetch(t.Context(), t.TempDir(), os.Stderr)
		if err != nil {
			t.Fatal(err)
		}
		source = fetched
	}
	if source == "" {
		t.Skip("固定版の実ソース検証は CC_SECURITY_UPSTREAM_FIXTURE か CC_SECURITY_UPSTREAM_FETCH=1 のときだけ実行")
	}
	dir := t.TempDir()
	if err := copyTree(source, dir); err != nil {
		t.Fatal(err)
	}
	if err := transform(dir); err != nil {
		t.Fatal(err)
	}
}
