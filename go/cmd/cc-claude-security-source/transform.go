package main

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const (
	runner = "uv run --no-project --no-config --python 3.13 python3"
	// 第三者の plugin 名には claude- を使えないので、生成する plugin はこの名前にする。
	namespace = "security-uv"
)

// 上流の hooks/hooks.sh の先頭に足す。hooks.sh は Python を python3・python・py という名前だけで起動するので、
// 同じ名前の関数で受けて uv に渡し、直呼びへの fallback を無くす。関数の呼び出しに付けた一時的な環境変数が
// 子プロセスに渡るかは sh の実装によるため、tip が git に渡す 2 つはここで export する。
const hookPrelude = `# dotfiles のローカル版: Python は uv 経由でだけ起動する。
python3() { ` + runner + ` "$@"; }
python() { return 127; }
py() { return 127; }
export GIT_TERMINAL_PROMPT=0 GIT_NO_LAZY_FETCH=1
`

const pythonPolicy = `

## Python の実行方法（dotfiles のローカル版）

同梱の Python helper は必ず ` + "`" + runner + "`" + ` に絶対パスと引数を続けて実行する。出力や workflow が helper の名前だけを示した場合も、この呼び出し方を使う。Python インタープリターの直呼びや uvx への fallback はしない。uv が使えない・失敗する場合は停止して報告する。

検証対象の Python テストも必ず uv run 経由（例: uv run pytest、uv run python3 -m pytest）にする。テストには対象プロジェクトの依存を使うため、helper 用の --no-project を付けない。make や shell を使って直呼び禁止を迂回せず、実行方法が不明なら勝手に直接起動しない。
`

type replacement struct {
	path, old, new string
	count          int
}

const metricsAnchor = "    if words[:2] == [PY_LAUNCHER, PY_VERSION_OPTION]:"

var metricsUnwrap = `    uv_prefix = ["` + strings.ReplaceAll(runner, " ", `", "`) + `"]
    if words[:len(uv_prefix)] != uv_prefix:
        return None
    words = words[len(uv_prefix) - 1:]
`

// 上流の入口を 1 件ずつ明示する。件数が変わった版は、部分的に変換せずエラーにする。
var entrypoints = []replacement{
	{"README.md", "python3 -IS <plugin>", runner + " -IS <plugin>", 1},
	{"README.md", "python -IS <plugin>", runner + " -IS <plugin>", 1},
	{"README.md", "/plugin configure claude-security", "/plugin configure " + namespace, 1},
	{"claude-security", "exec python3 ", "exec " + runner + " ", 1},
	{"agents/patch-generator.md", "`python -c`", "`uv run python3 -c`", 1},
	{"agents/patch-verifier.md", "`python -c`", "`uv run python3 -c`", 1},
	{"skills/attack-surface-analysis/pipeline.md", `python3 "`, runner + ` "`, 1},
	{"skills/ci-review/SKILL.md", "`python3 -c`", "`uv run python3 -c`", 1},
	{"skills/claude-security/jobs/scan-changes.md", `python3 "`, runner + ` "`, 4},
	{"skills/claude-security/jobs/scan-codebase.md", `python3 "`, runner + ` "`, 4},
	{"skills/claude-security/jobs/suggest-patches.md", `python3 "`, runner + ` "`, 12},
	{"skills/claude-security/jobs/triage-findings.md", `python3 "`, runner + ` "`, 1},
	{"skills/claude-security/jobs/triage-findings.md", "It may need Python 3.9 or newer on your PATH.", "It may need uv on your PATH.", 1},
	{"skills/claude-security/specs/patch-spec.md", "python -m pytest", "uv run python3 -m pytest", 1},
	{"skills/hosted/SKILL.md", `python3 -IS "`, runner + ` -IS "`, 1},
	{"skills/install-cli/SKILL.md", `python3 "`, runner + ` "`, 1},
	{"scripts/attack_surface_report.py", `python3 "`, runner + ` "`, 3},
	{"scripts/save_result.py", "run render_report.py", "run " + runner + ` \"SCRIPTS/render_report.py\"`, 1},
	{"scripts/save_result.py", "run save_result.py", "run " + runner + ` \"SCRIPTS/save_result.py\"`, 1},
	{"scripts/lib/place.py", "before python3", "before uv", 1},
	{"scripts/lib/live/command.py", `"exec" "python3"`, `"exec" "` + strings.ReplaceAll(runner, " ", `" "`) + `"`, 1},
	{"scripts/lib/live/stream.py", `command.startswith("python3")`, `command.startswith("uv run ")`, 1},
	{"workflows/scan.js", "Run save_result.py", "Run " + runner + ` \"SCRIPTS/save_result.py\"`, 1},

	// plugin.NAME から組み立てる名前空間は「claude-security:」という文字列で現れず、rewriteFiles では置き換わらない。
	// NAME は ~/.local/bin に置くコマンドの名前などにも使われるため、名前空間として使う箇所だけを変える。
	{"scripts/lib/plugin.py", `"{NAME}:scan"`, `"` + namespace + `:scan"`, 1},
	{"scripts/write_scan_meta.py", "{plugin.NAME}:{plugin.NAME}", namespace + ":{plugin.NAME}", 1},
	{"scripts/lib/live/session.py", "/{plugin.NAME}:{plugin.NAME} ", "/" + namespace + ":{plugin.NAME} ", 1},
	{"scripts/lib/live/stream.py", "{plugin.NAME}:scan-redactor", namespace + ":scan-redactor", 1},
	{"scripts/lib/live/stream.py", `each.get("name") != plugin.NAME`, `each.get("name") != "` + namespace + `"`, 1},

	// guard は agent が実行するコマンドの先頭の語を見て、インタープリターや pip install などを拒否する。
	// 「uv run ... python3」と「uv pip install」でも後ろの語まで読ませる（オプションと 3.13 は上流が読み飛ばす）。
	{"hooks/hooks.py", `"timeout", "xargs"}`, `"timeout", "xargs", "uv", "uvx", "run"}`, 1},
	// metrics は uv の prefix を外してから上流の parser に渡す。uv 経由でない python3 は数えない。
	{"hooks/hooks.py", metricsAnchor, metricsUnwrap + metricsAnchor, 1},

	{"hooks/hooks.sh", "Python 3.9 or newer on PATH as python3, python or py. Run each with --version. If none shows 3.9 or newer, install Python or fix PATH. If one does,", "uv on PATH. Run uv --version. If it fails, install uv or fix PATH. If it works,", 1},
	{"hooks/hooks.sh", "(python3, python and py are missing or failed)", "(uv is missing or failed)", 1},
	{"hooks/hooks.sh", "a working python3, Claude Code", "a working uv, Claude Code", 1},
	{"hooks/hooks.sh", "a working python3 (3.9 or newer) on PATH and could not run one. Install Python 3,", "a working uv on PATH and could not run it. Install uv,", 1},
}

const localInstallation = `## Installation

これは dotfiles で取得・加工するローカル版です。通常は tak848/dotfiles の chezmoi update で、生成コマンドの配布とプラグインの導入をまとめて行います。公式版とは二重導入しません。

生成コマンドが配布済みの環境で手動導入する場合は、自前マーケットプレイスを使います。

    claude plugin marketplace add tak848/dotfiles
    claude plugin install security-uv@tak848-plugins --scope user

初回は無効です。使うときだけ /plugin の Installed から security-uv を明示的に有効化してください。必要なら /reload-plugins で反映します。有効化後の完全な skill 名は /security-uv:claude-security です。

同梱の Python helper と hook は uv run 経由で動き、直呼びにはフォールバックしません。

シェルから使う claude-security コマンド、scripts/sandbox.py、GitHub Action（action.yml）は、このローカル版の対象外です。上流の sandbox はホームに入れた uv を中に見せないので、sandbox の中では helper と hook が動きません。
`

func patchReadme(dir string) error {
	path := filepath.Join(dir, "README.md")
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	text := string(data)
	start, end := "## Installation\n", "\n## Getting started\n"
	if strings.Count(text, start) != 1 || strings.Count(text, end) != 1 {
		return errors.New("README の Installation 節が想定外です")
	}
	begin, finish := strings.Index(text, start), strings.Index(text, end)
	if finish <= begin {
		return errors.New("README の節の順序が想定外です")
	}
	text = text[:begin] + strings.TrimRight(localInstallation, "\n") + "\n" + text[finish:]
	return os.WriteFile(path, []byte(text), 0o600)
}

func transform(dir string) error {
	if err := patchReadme(dir); err != nil {
		return err
	}
	for _, edit := range entrypoints {
		if err := replace(dir, edit); err != nil {
			return err
		}
	}
	if err := patchHookLauncher(dir); err != nil {
		return err
	}
	for _, path := range []string{
		"skills/claude-security/role.md", "agents/patch-generator.md", "agents/patch-verifier.md",
	} {
		full := filepath.Join(dir, filepath.FromSlash(path))
		data, err := os.ReadFile(full)
		if err != nil {
			return err
		}
		if err := os.WriteFile(full, []byte(strings.TrimRight(string(data), "\n")+pythonPolicy), 0o600); err != nil {
			return err
		}
	}
	if err := patchManifest(dir); err != nil {
		return err
	}
	if err := checkHooks(dir); err != nil {
		return err
	}
	for _, name := range []string{"LICENSE", "NOTICE.md"} {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil || len(data) == 0 {
			return fmt.Errorf("%s が欠けています", name)
		}
	}
	if err := rewriteFiles(dir); err != nil {
		return err
	}
	return validateEntrypoints(dir)
}

func patchHookLauncher(dir string) error {
	path := filepath.Join(dir, "hooks", "hooks.sh")
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	body, ok := strings.CutPrefix(string(data), "#!/bin/sh\n")
	if !ok {
		return errors.New("hooks.sh が /bin/sh のスクリプトではありません")
	}
	return os.WriteFile(path, []byte("#!/bin/sh\n"+hookPrelude+body), 0o600)
}

// rewriteFiles は、件数を数えなくても結果が決まる書き換えを全ファイルに行う。agent/workflow/hook の名前空間を
// 生成する plugin の名前に揃え、Python の shebang を uv 経由にする。
func rewriteFiles(dir string) error {
	return filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		if !entry.Type().IsRegular() {
			return fmt.Errorf("通常ファイルではありません: %s", path)
		}
		ext := filepath.Ext(path)
		switch ext {
		case ".md", ".json", ".js", ".py", ".sh":
		default:
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		text := strings.ReplaceAll(string(data), "claude-security:", namespace+":")
		if rest, ok := strings.CutPrefix(text, "#!/usr/bin/env python3\n"); ok && ext == ".py" {
			text = "#!/usr/bin/env -S " + runner + "\n" + rest
		}
		if text == string(data) {
			return nil
		}
		return os.WriteFile(path, []byte(text), 0o600)
	})
}

func replace(dir string, edit replacement) error {
	path := filepath.Join(dir, filepath.FromSlash(edit.path))
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if count := strings.Count(string(data), edit.old); count != edit.count {
		return fmt.Errorf("%s: 変換対象の件数が想定外です（期待 %d、実際 %d）: %s", edit.path, edit.count, count, edit.old)
	}
	return os.WriteFile(path, []byte(strings.ReplaceAll(string(data), edit.old, edit.new)), 0o600)
}

// JSON は文字列置換ではなく構造を保って変更し、元の metadata は残す。
func patchManifest(dir string) error {
	path := filepath.Join(dir, ".claude-plugin", "plugin.json")
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var manifest map[string]any
	if err := json.Unmarshal(data, &manifest); err != nil {
		return err
	}
	if manifest["name"] != "claude-security" {
		return errors.New("取得した plugin の名前が違います")
	}
	manifest["name"] = namespace
	manifest["defaultEnabled"] = false
	data, err = json.Marshal(manifest, json.Deterministic(true))
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o600)
}

const (
	hookCommand = `sh "${CLAUDE_PLUGIN_ROOT}/hooks/hooks.sh" `
	// 上流の metrics hook の条件。uv 経由の helper の呼び出しにもそのまま一致するので、書き換えない。
	metricsCondition = "Bash(*py* *plugin*scripts/*.py *)"
)

// checkHooks は、hook がすべて hooks.sh（Python を uv 経由で起動する入口）を通ることと、metrics hook の条件が
// 想定した形のままであることを確かめる。
func checkHooks(dir string) error {
	data, err := os.ReadFile(filepath.Join(dir, "hooks", "hooks.json"))
	if err != nil {
		return err
	}
	var document struct {
		Hooks map[string][]struct {
			Hooks []struct {
				Type    string `json:"type"`
				Command string `json:"command"`
				If      string `json:"if"`
			} `json:"hooks"`
		} `json:"hooks"`
	}
	if err := json.Unmarshal(data, &document); err != nil {
		return err
	}
	metrics := 0
	for event, groups := range document.Hooks {
		for _, group := range groups {
			for _, hook := range group.Hooks {
				args, ok := strings.CutPrefix(hook.Command, hookCommand)
				if hook.Type != "command" || !ok {
					return fmt.Errorf("hooks.sh を通らない hook があります: %s", event)
				}
				if strings.HasPrefix(args, "metrics") && hook.If == metricsCondition {
					metrics++
				}
			}
		}
	}
	if metrics != 2 {
		return fmt.Errorf("metrics hook が想定した2件ではありません: %d", metrics)
	}
	return nil
}

var (
	// 解析用の interpreter 名とは区別し、command/例示の未変換を検出する。
	barePython = regexp.MustCompile("(?m)(^|[ \\t`\"(/])(?:python[0-9.]*|py)(?:[ \\t]+|$)")
	// .py の中で、Claude に実行させるコマンドとして組み立てた文字列（python3 "..." の形）を検出する。
	printedPython = regexp.MustCompile(`(?:^|[^\w.-])(?:python[0-9.]*|py) (?:-\S+ )*["{]`)
	// .py の中で、plugin.NAME から組み立てた名前空間（{plugin.NAME}:scan の形）を検出する。
	builtNamespace = regexp.MustCompile(`\{(?:plugin\.)?NAME\}:[\w{]`)
	// hooks.sh の中で、hookPrelude の関数を通らずに Python を起動する書き方を検出する。
	bypassesPrelude = regexp.MustCompile(`(?:\b(?:exec|command|env|nohup|xargs)[ \t]+|/)(?:python[0-9.]*|py)\b`)
)

func validateEntrypoints(dir string) error {
	return filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		if !entry.Type().IsRegular() {
			return fmt.Errorf("通常ファイルではありません: %s", path)
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		ext := filepath.Ext(path)
		switch ext {
		case ".md", ".sh", ".js", ".mjs", ".py", ".json", "":
		default:
			return nil
		}
		switch rel {
		case "hooks/hooks.json":
			// 起動するコマンドは checkHooks で確かめた。残りは説明文。
			return nil
		case "scripts/sandbox/sandboxed-claude.sh":
			// GitHub Action（action.yml）だけが使う。Action はローカル版の対象外。
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		text := string(data)
		if rel == "hooks/hooks.sh" {
			body, ok := strings.CutPrefix(text, "#!/bin/sh\n"+hookPrelude)
			if !ok || bypassesPrelude.MatchString(body) {
				return fmt.Errorf("%s に uv を通らない Python の起動があります", rel)
			}
			return nil
		}
		converted := strings.ReplaceAll(text, runner, "UV_PYTHON")
		converted = strings.ReplaceAll(converted, "uv run python3", "UV_PYTHON")
		if ext == ".py" {
			// Python 本体のコメントや parser の文字列は起動命令ではない。
			shebang, _, _ := strings.Cut(text, "\n")
			if strings.HasPrefix(shebang, "#!") && shebang != "#!/usr/bin/env -S "+runner {
				return fmt.Errorf("%s に未対応の shebang があります", rel)
			}
			if printedPython.MatchString(converted) {
				return fmt.Errorf("%s に未対応の Python 実行コマンドがあります", rel)
			}
			if builtNamespace.MatchString(text) {
				return fmt.Errorf("%s に変換していない名前空間があります", rel)
			}
			return nil
		}
		if barePython.MatchString(converted) {
			return fmt.Errorf("%s に未対応の Python 実行入口があります", rel)
		}
		return nil
	})
}
