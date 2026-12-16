// yomiyasu-vendor は nanaism/yomiyasu の skills/yomiyasu/ を固定した commit から取得し、検査のスクリプトを
// uv で呼ぶ形に書き換えて dot_claude/skills/yomiyasu/ に書き出す。repo のルートで実行する。
//
// 版は下の upstreamVersion / upstreamRevision で固定し、Renovate が書き換える（.github/renovate.json5）。
// 書き換わった push では .github/workflows/vendor-yomiyasu.yaml がこのコマンドで作り直して commit し、
// ci.yaml が作り直した結果と repo の中身が同じかを確かめる。取得したコードは実行しない。
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

// renovate: datasource=github-tags depName=nanaism/yomiyasu
const (
	upstreamVersion  = "v3.5.1"
	upstreamRevision = "f0b626fd7f7a4d466e0f6c6abb31dcd282c1164b"
)

const (
	upstreamURL  = "https://github.com/nanaism/yomiyasu.git"
	upstreamPath = "skills/yomiyasu"
	targetPath   = "dot_claude/skills/yomiyasu"

	// 検査のスクリプトの入口。-I で PYTHONPATH とカレントディレクトリを sys.path から外す。
	runner = "uv run --no-project --no-config --python 3.13 python3 -I"
	// 上流が本文で使う入口。これを runner に置き換える。
	upstreamCommand = "python3 ${CLAUDE_SKILL_DIR}/scripts/"

	// 上流の「実行するコマンド」の節の、python3 → python → py -3 と順に試させる文。
	fallbackSentence = "検査のスクリプトは `python3`、`python`、`py -3` の順に試して、command not found か「Python was not found」で終わったら同じ引数で次を試します。どれも動かなければ目視で点検し（検査の実行にはなりません）、確認の記録に `yomiyasu-check: not_run reason=no_python` と書きます。"
	runnerSentence   = "検査のスクリプトは、このスキルに書いたとおり `" + runner + "` で実行します。`python3`、`python`、`py -3` を直接呼んだり、ほかの Python やほかの起動の仕方に切り替えたりしません。uv が無いか、uv が Python 3.13 を用意できずに失敗したときは目視で点検し（検査の実行にはなりません）、確認の記録に `yomiyasu-check: not_run reason=no_python` と書きます。"
)

// 取り込まないもの。フックは Claude Code や Codex の設定に書いたときだけ動く任意のもので、assets/ はどこからも参照されていない。
var (
	excludedFiles = []string{"scripts/yomiyasu_hook.py"}
	excludedDirs  = []string{"assets"}
)

var (
	// allowed-tools の 1 つのルール。上流は python3・python・py -3 の 3 通りで lint と check を許している。
	upstreamRule = regexp.MustCompile(`^(?:python3|python|py -3) \$\{CLAUDE_SKILL_DIR\}/scripts/([A-Za-z0-9_]+\.py) \*$`)
	bashRule     = regexp.MustCompile(`Bash\(([^()]*)\)`)
	// runner を除いたあとに残る、Python の直接の呼び出し（python3 x.py、py -3 ${CLAUDE_SKILL_DIR}/… など）。
	directCall = regexp.MustCompile("(?m)(?:^|[\\s`(（「])(?:python3|python|py -3)\\s+(?:-[A-Za-z]+\\s+)*(?:\"?\\$\\{CLAUDE_[A-Z_]+\\}|\\S+\\.py\\b)")
)

func main() {
	if err := run(os.Args[1:], os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "yomiyasu-vendor:", err)
		os.Exit(1)
	}
}

func run(args []string, stderr io.Writer) error {
	flags := flag.NewFlagSet("yomiyasu-vendor", flag.ContinueOnError)
	flags.SetOutput(stderr)
	upstream := flags.String("upstream", "", "取得の代わりに使う上流の skills/yomiyasu/ のフォルダ（テスト用。commit の照合はしない）")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return errors.New("引数は受け付けません")
	}
	if _, err := os.Stat("go.mod"); err != nil {
		return errors.New("repo のルートで実行してください")
	}
	source := *upstream
	if source == "" {
		dir, err := os.MkdirTemp("", "yomiyasu-vendor-")
		if err != nil {
			return err
		}
		defer os.RemoveAll(dir)
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		if source, err = fetch(ctx, dir, stderr); err != nil {
			return err
		}
	}
	files, err := build(source)
	if err != nil {
		return err
	}
	return write(targetPath, files)
}

// fetch は上流を固定 SHA で取得し、skills/yomiyasu/ のフォルダを返す。cc-claude-security-source の fetch と同じく、
// 実行中の git の設定・hook・filter を取得先へ持ち込まない。
func fetch(ctx context.Context, dir string, stderr io.Writer) (string, error) {
	var env []string
	for _, value := range os.Environ() {
		if name, _, _ := strings.Cut(value, "="); !strings.HasPrefix(name, "GIT_") {
			env = append(env, value)
		}
	}
	env = append(env, "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_TERMINAL_PROMPT=0", "GIT_LFS_SKIP_SMUDGE=1")
	git := func(args ...string) ([]byte, error) {
		base := []string{"-c", "core.hooksPath=/dev/null", "-c", "core.fsmonitor="}
		cmd := exec.CommandContext(ctx, "git", append(base, args...)...)
		cmd.Dir, cmd.Env, cmd.Stderr = dir, env, stderr
		return cmd.Output()
	}
	for _, args := range [][]string{
		{"init", "--quiet"},
		{"fetch", "--quiet", "--depth=1", "--filter=blob:none", upstreamURL, upstreamRevision},
		{"sparse-checkout", "set", upstreamPath},
		{"checkout", "--quiet", "--detach", "FETCH_HEAD"},
	} {
		if _, err := git(args...); err != nil {
			return "", fmt.Errorf("git %s: %w", args[0], err)
		}
	}
	head, err := git("rev-parse", "HEAD")
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(string(head)) != upstreamRevision {
		return "", errors.New("取得した commit が固定 SHA と一致しません")
	}
	return filepath.Join(dir, filepath.FromSlash(upstreamPath)), nil
}

// build は上流のフォルダから、書き出すファイル（パスは / 区切り）と中身を作る。
func build(source string) (map[string][]byte, error) {
	files := map[string][]byte{}
	err := filepath.WalkDir(source, func(file string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(source, file)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if entry.IsDir() {
			if slices.Contains(excludedDirs, rel) {
				return fs.SkipDir
			}
			return nil
		}
		if !entry.Type().IsRegular() {
			return fmt.Errorf("通常ファイル以外は取り込めません: %s", rel)
		}
		if slices.Contains(excludedFiles, rel) {
			return nil
		}
		data, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		files[rel] = data
		return nil
	})
	if err != nil {
		return nil, err
	}
	skill, ok := files["SKILL.md"]
	if !ok {
		return nil, errors.New("SKILL.md がありません")
	}
	text, err := transformSkill(string(skill))
	if err != nil {
		return nil, fmt.Errorf("SKILL.md: %w", err)
	}
	files["SKILL.md"] = []byte(text)
	for rel, data := range files {
		if rel == "SKILL.md" || !strings.HasSuffix(rel, ".md") {
			continue
		}
		files[rel] = []byte(strings.ReplaceAll(string(data), upstreamCommand, runner+" ${CLAUDE_SKILL_DIR}/scripts/"))
	}
	return files, check(files)
}

// transformSkill は SKILL.md の frontmatter にコメントを足し、allowed-tools・本文のコマンド・「実行するコマンド」の文を
// uv で呼ぶ形に書き換える。上流の形が想定と違えば、書き換えずに誤りを返す。
func transformSkill(text string) (string, error) {
	head, body, ok := strings.Cut(text, "\n")
	if !ok || head != "---" {
		return "", errors.New("frontmatter で始まっていません")
	}
	lines := strings.Split(body, "\n")
	end := slices.Index(lines, "---")
	if end < 0 {
		return "", errors.New("frontmatter が閉じていません")
	}
	found := 0
	for i, line := range lines[:end] {
		rest, ok := strings.CutPrefix(line, "allowed-tools: ")
		if !ok {
			continue
		}
		found++
		rules, err := convertAllowedTools(rest)
		if err != nil {
			return "", err
		}
		lines[i] = "allowed-tools: " + rules
	}
	if found != 1 {
		return "", fmt.Errorf("frontmatter の allowed-tools の行が %d 行あります（1 行のはず）", found)
	}
	body = strings.Join(lines, "\n")
	if n := strings.Count(body, upstreamCommand); n == 0 {
		return "", fmt.Errorf("本文に %q のコマンドがありません", upstreamCommand)
	}
	body = strings.ReplaceAll(body, upstreamCommand, runner+" ${CLAUDE_SKILL_DIR}/scripts/")
	if n := strings.Count(body, fallbackSentence); n != 1 {
		return "", fmt.Errorf("python3 → python → py -3 と順に試させる文が %d か所あります（1 か所のはず）", n)
	}
	body = strings.Replace(body, fallbackSentence, runnerSentence, 1)
	return "---\n" + header() + body, nil
}

// convertAllowedTools は allowed-tools の値を、uv で呼ぶルールだけにする。上流に python3・python・py -3 で
// スクリプトを呼ぶ以外のルールがあれば、黙って落とさずに誤りを返す。
func convertAllowedTools(value string) (string, error) {
	matches := bashRule.FindAllStringSubmatch(value, -1)
	if len(matches) == 0 || strings.TrimSpace(bashRule.ReplaceAllString(value, "")) != "" {
		return "", fmt.Errorf("allowed-tools が Bash(…) のルールだけではありません: %s", value)
	}
	var scripts []string
	for _, match := range matches {
		rule := upstreamRule.FindStringSubmatch(match[1])
		if rule == nil {
			return "", fmt.Errorf("allowed-tools に想定外のルールがあります: %s", match[0])
		}
		if !slices.Contains(scripts, rule[1]) {
			scripts = append(scripts, rule[1])
		}
	}
	rules := make([]string, len(scripts))
	for i, script := range scripts {
		rules[i] = "Bash(" + runner + " ${CLAUDE_SKILL_DIR}/scripts/" + script + " *)"
	}
	return strings.Join(rules, " "), nil
}

func header() string {
	return "# 出典: https://github.com/nanaism/yomiyasu の skills/yomiyasu/（" + upstreamVersion + "、commit " + upstreamRevision + "）/ ライセンス: MIT（LICENSE。Unicode のデータの許諾は UNICODE-LICENSE.txt）\n" +
		"# dotfiles の go/cmd/yomiyasu-vendor が上流から生成するので、手で編集しない。Python のコードは未改変。\n" +
		"# 任意のフック（scripts/yomiyasu_hook.py）と assets/ は入れていない。\n" +
		"# 改変点（いずれも検査のスクリプトの呼び出し方。上流は python3・python・py -3 を PATH から直接呼ぶ）:\n" +
		"#   - allowed-tools: python3・python・py -3 のルールを、uv run で呼ぶルールに置き換えた\n" +
		"#   - 本文と references/ のコマンド: python3 を " + runner + " に置き換えた\n" +
		"#   - 「実行するコマンド」: python3 → python → py -3 と順に試す文を、uv で実行してほかの Python を直接呼ばない文に書き換えた\n"
}

// check は書き出す Markdown に、Python の直接の呼び出しと、取り込まなかったファイルへの参照が残っていないかを確かめる。
func check(files map[string][]byte) error {
	var problems []string
	for rel, data := range files {
		if !strings.HasSuffix(rel, ".md") {
			continue
		}
		text := string(data)
		// SKILL.md の先頭のコメントは、取り込まなかったものを名前で挙げているので除く。
		if rel == "SKILL.md" {
			text = strings.Replace(text, header(), "", 1)
		}
		text = strings.ReplaceAll(text, runner, "")
		for _, match := range directCall.FindAllString(text, -1) {
			problems = append(problems, fmt.Sprintf("%s: Python を直接呼んでいます: %s", rel, strings.TrimSpace(match)))
		}
		for _, name := range excludedFiles {
			if strings.Contains(text, path.Base(name)) {
				problems = append(problems, fmt.Sprintf("%s: 取り込まなかった %s を参照しています", rel, name))
			}
		}
		for _, name := range excludedDirs {
			if strings.Contains(text, name+"/") {
				problems = append(problems, fmt.Sprintf("%s: 取り込まなかった %s/ を参照しています", rel, name))
			}
		}
	}
	if len(problems) > 0 {
		slices.Sort(problems)
		return errors.New(strings.Join(problems, "\n"))
	}
	return nil
}

// write は target を files の中身だけにする。上流で消えたファイルも消すため、フォルダを作り直す。
func write(target string, files map[string][]byte) error {
	if err := os.RemoveAll(target); err != nil {
		return err
	}
	for rel, data := range files {
		file := filepath.Join(target, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(file, data, 0o644); err != nil {
			return err
		}
	}
	return nil
}
