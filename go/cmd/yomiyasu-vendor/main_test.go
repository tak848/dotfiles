package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const upstreamSkill = "---\n" +
	"name: yomiyasu\n" +
	"allowed-tools: Bash(python3 ${CLAUDE_SKILL_DIR}/scripts/yomiyasu_lint.py *) Bash(python3 ${CLAUDE_SKILL_DIR}/scripts/yomiyasu_check.py *) Bash(python ${CLAUDE_SKILL_DIR}/scripts/yomiyasu_lint.py *) Bash(python ${CLAUDE_SKILL_DIR}/scripts/yomiyasu_check.py *) Bash(py -3 ${CLAUDE_SKILL_DIR}/scripts/yomiyasu_lint.py *) Bash(py -3 ${CLAUDE_SKILL_DIR}/scripts/yomiyasu_check.py *)\n" +
	"metadata:\n" +
	"  version: \"3.5.1\"\n" +
	"---\n" +
	"\n" +
	"1. 原文に lint をかけます（`python3 ${CLAUDE_SKILL_DIR}/scripts/yomiyasu_lint.py 元の文.md`）。\n" +
	"4. sed、perl、python などの置換で本文をまとめて直しません。\n" +
	"\n" +
	fallbackSentence + "`${CLAUDE_SKILL_DIR}` はこのスキルのフォルダです。\n" +
	"\n" +
	"```bash\n" +
	"python3 ${CLAUDE_SKILL_DIR}/scripts/yomiyasu_check.py verify --final 提出するファイル\n" +
	"```\n"

func TestTransformSkill(t *testing.T) {
	got, err := transformSkill(upstreamSkill)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"---\n# 出典: https://github.com/nanaism/yomiyasu の skills/yomiyasu/（" + upstreamVersion + "、commit " + upstreamRevision + "）",
		"\nallowed-tools: Bash(" + runner + " ${CLAUDE_SKILL_DIR}/scripts/yomiyasu_lint.py *) Bash(" + runner + " ${CLAUDE_SKILL_DIR}/scripts/yomiyasu_check.py *)\n",
		"（`" + runner + " ${CLAUDE_SKILL_DIR}/scripts/yomiyasu_lint.py 元の文.md`）",
		"\n" + runner + " ${CLAUDE_SKILL_DIR}/scripts/yomiyasu_check.py verify --final 提出するファイル\n",
		runnerSentence + "`${CLAUDE_SKILL_DIR}` はこのスキルのフォルダです。",
		// check は SKILL.md の metadata.version を読むので、frontmatter のほかの行は変えない
		"metadata:\n  version: \"3.5.1\"\n---\n",
		"sed、perl、python などの置換",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("出力に %q がありません:\n%s", want, got)
		}
	}
	if strings.Contains(got, upstreamCommand) || strings.Contains(got, fallbackSentence) {
		t.Errorf("上流の呼び出しが残っています:\n%s", got)
	}
	if err := check(map[string][]byte{"SKILL.md": []byte(got)}); err != nil {
		t.Errorf("書き換えた SKILL.md が検査に通りません: %v", err)
	}
}

func TestTransformSkillRejectsUnexpectedInput(t *testing.T) {
	for name, input := range map[string]string{
		"frontmatter が無い":     strings.TrimPrefix(upstreamSkill, "---\n"),
		"frontmatter が閉じていない": strings.Replace(upstreamSkill, "\n---\n", "\n", 1),
		"allowed-tools が無い":   strings.Replace(upstreamSkill, "allowed-tools: ", "tools: ", 1),
		"想定外のルール":             strings.Replace(upstreamSkill, "Bash(py -3 ${CLAUDE_SKILL_DIR}/scripts/yomiyasu_check.py *)", "Bash(git *)", 1),
		"ルールの外に文字がある":         strings.Replace(upstreamSkill, "allowed-tools: Bash(", "allowed-tools: Read Bash(", 1),
		"本文にコマンドが無い": strings.NewReplacer(
			"`python3 ${CLAUDE_SKILL_DIR}/scripts/yomiyasu_lint.py 元の文.md`", "lint",
			"python3 ${CLAUDE_SKILL_DIR}/scripts/yomiyasu_check.py verify", "verify",
		).Replace(upstreamSkill),
		"順に試させる文が無い":    strings.Replace(upstreamSkill, fallbackSentence, "検査のスクリプトを実行します。", 1),
		"順に試させる文が 2 か所": strings.Replace(upstreamSkill, fallbackSentence, fallbackSentence+fallbackSentence, 1),
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := transformSkill(input); err == nil {
				t.Fatal("誤りになりません")
			}
		})
	}
}

func TestCheck(t *testing.T) {
	for name, tc := range map[string]struct {
		text string
		ok   bool
	}{
		"uv の形":            {"`" + runner + " ${CLAUDE_SKILL_DIR}/scripts/yomiyasu_check.py run`", true},
		"置換の道具としての python": {"sed、perl、python などの置換で直しません。", true},
		"python3 の直接の呼び出し": {"`python3 ${CLAUDE_SKILL_DIR}/scripts/yomiyasu_check.py run`", false},
		"py -3 の直接の呼び出し":   {"py -3 scripts/yomiyasu_lint.py article.md", false},
		"python の直接の呼び出し":  {"（python -B scripts/yomiyasu_lint.py article.md）", false},
		"フックへの参照":          {"yomiyasu_hook.py を設定に書きます。", false},
		"assets への参照":      {"![](assets/algo-artis.png)", false},
	} {
		t.Run(name, func(t *testing.T) {
			err := check(map[string][]byte{"references/x.md": []byte(tc.text + "\n")})
			if (err == nil) != tc.ok {
				t.Fatalf("結果が想定と違います: %v", err)
			}
		})
	}
}

func TestBuildAndWrite(t *testing.T) {
	source := t.TempDir()
	for rel, text := range map[string]string{
		"SKILL.md":                    upstreamSkill,
		"LICENSE":                     "MIT\n",
		"references/doc.md":           "```bash\npython3 ${CLAUDE_SKILL_DIR}/scripts/yomiyasu_check.py run --stdin\n```\n",
		"scripts/yomiyasu_lint.py":    "print('python3 ${CLAUDE_SKILL_DIR}/scripts/x.py')\n",
		"scripts/yomiyasu_hook.py":    "hook\n",
		"assets/algo-artis.png":       "png",
		"references/lists/hedges.txt": "かもしれない\n",
	} {
		file := filepath.Join(source, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	files, err := build(source)
	if err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{"scripts/yomiyasu_hook.py", "assets/algo-artis.png"} {
		if _, ok := files[rel]; ok {
			t.Errorf("%s を取り込んでいます", rel)
		}
	}
	if got := string(files["references/doc.md"]); !strings.Contains(got, runner+" ${CLAUDE_SKILL_DIR}/scripts/yomiyasu_check.py run --stdin") {
		t.Errorf("references のコマンドが書き換わっていません: %s", got)
	}
	// Python のコードは書き換えない
	if got := string(files["scripts/yomiyasu_lint.py"]); got != "print('python3 ${CLAUDE_SKILL_DIR}/scripts/x.py')\n" {
		t.Errorf("スクリプトが変わっています: %s", got)
	}

	target := filepath.Join(t.TempDir(), "yomiyasu")
	stale := filepath.Join(target, "scripts", "removed_upstream.py")
	if err := os.MkdirAll(filepath.Dir(stale), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(stale, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := write(target, files); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Errorf("上流で消えたファイルが残っています: %v", err)
	}
	if _, err := os.Stat(filepath.Join(target, "references", "lists", "hedges.txt")); err != nil {
		t.Error(err)
	}
}

func TestBuildRejectsSymlink(t *testing.T) {
	source := t.TempDir()
	if err := os.WriteFile(filepath.Join(source, "SKILL.md"), []byte(upstreamSkill), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("/etc/passwd", filepath.Join(source, "LICENSE")); err != nil {
		t.Fatal(err)
	}
	if _, err := build(source); err == nil {
		t.Fatal("symlink を取り込んでいます")
	}
}
