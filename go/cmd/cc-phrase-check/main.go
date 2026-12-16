// cc-phrase-check は PreToolUse(Bash) の hook。commit message、PR や issue の本文、コメントを書き込むコマンドから、
// 避ける言い回し（出来事を比喩で言う動詞と、英語の技術用語の直訳。go/internal/phrase）を探し、見つかれば deny して書き直させる。
// 書き込む前に止めるので、公開される文章には残らない。
package main

import (
	"encoding/json/v2"
	"io"
	"os"
	"path/filepath"
	"strings"

	"mvdan.cc/sh/v3/syntax"

	"github.com/tak848/dotfiles/go/internal/phrase"
)

const (
	maxInputBytes = 1 << 20
	// maxFileBytes は、本文のファイル（--body-file など）を読む上限。
	maxFileBytes = 1 << 20
)

type input struct {
	CWD       string `json:"cwd"`
	ToolName  string `json:"tool_name"`
	ToolInput *struct {
		Command *string `json:"command"`
	} `json:"tool_input"`
}

func main() {
	// 出力できなくても exit 2 にしない。通常のツール実行を妨げない。
	_ = run(os.Stdin, os.Stdout, os.Getenv)
}

func run(r io.Reader, w io.Writer, getenv func(string) string) error {
	switch strings.ToLower(strings.TrimSpace(getenv("CC_PHRASE_CHECK"))) {
	case "0", "false", "off", "no":
		return nil
	}
	// 入力の異常や解析できないコマンドは、AI の作業では直せないので無出力で通す。
	data, err := io.ReadAll(io.LimitReader(r, maxInputBytes+1))
	if err != nil || len(data) > maxInputBytes {
		return nil
	}
	var in input
	if json.Unmarshal(data, &in) != nil || in.ToolName != "Bash" || in.ToolInput == nil || in.ToolInput.Command == nil {
		return nil
	}
	command := *in.ToolInput.Command
	files, ok := publishes(command)
	if !ok {
		return nil
	}
	// heredoc や -m / --body の引数はコマンドの文字列に入っているので、コマンド全体を探す。
	texts := []string{command}
	for _, f := range files {
		if text, ok := readFile(in.CWD, f); ok {
			texts = append(texts, text)
		}
	}
	hits := phrase.Find(strings.Join(texts, "\n"))
	if len(hits) == 0 {
		return nil
	}
	reason := "書き込もうとしている文章（commit message、PR や issue の本文、コメント）に、避ける言い回し（出来事を比喩で言う動詞、英語の技術用語の直訳）がある。\n" +
		phrase.Format(hits) + "\n" + phrase.Guide + "\n書き直してから、もう一度実行しろ。"
	return json.MarshalWrite(w, map[string]any{"hookSpecificOutput": map[string]string{
		"hookEventName":            "PreToolUse",
		"permissionDecision":       "deny",
		"permissionDecisionReason": reason,
	}})
}

// publishes は、command が文章を書き込むコマンド（git commit、gh pr / gh issue の作成・編集・コメント・レビュー、
// body を送る gh api）を含むかと、本文を読むファイルのパスを返す。
func publishes(command string) (files []string, ok bool) {
	file, err := syntax.NewParser(syntax.Variant(syntax.LangBash)).Parse(strings.NewReader(command), "")
	if err != nil {
		file, err = syntax.NewParser(syntax.Variant(syntax.LangZsh)).Parse(strings.NewReader(command), "")
		if err != nil {
			return nil, false
		}
	}
	syntax.Walk(file, func(node syntax.Node) bool {
		call, isCall := node.(*syntax.CallExpr)
		if !isCall {
			return true
		}
		args := make([]string, 0, len(call.Args))
		for _, w := range call.Args {
			args = append(args, literal(w))
		}
		if f, hit := publishing(args); hit {
			ok = true
			files = append(files, f...)
		}
		return true
	})
	return files, ok
}

// publishing は 1 つのコマンドの引数を見て、文章を書き込むかと、本文のファイルを返す。
func publishing(args []string) (files []string, ok bool) {
	if len(args) == 0 {
		return nil, false
	}
	switch filepath.Base(args[0]) {
	case "git":
		rest := args[1:]
		// -C <dir> / -c <key=value> などの大域オプションを飛ばしてサブコマンドを探す。
		for len(rest) > 0 && strings.HasPrefix(rest[0], "-") {
			if rest[0] == "-C" || rest[0] == "-c" {
				rest = rest[1:]
			}
			if len(rest) > 0 {
				rest = rest[1:]
			}
		}
		if len(rest) == 0 || rest[0] != "commit" {
			return nil, false
		}
		return flagValues(rest[1:], []string{"-F", "--file"}), true
	case "gh":
		if len(args) < 3 {
			return nil, false
		}
		switch args[1] {
		case "pr", "issue":
			switch args[2] {
			case "create", "edit", "comment", "review", "close":
				return flagValues(args[3:], []string{"--body-file", "-F"}), true
			}
		case "api":
			for i, a := range args[2:] {
				if !strings.HasPrefix(a, "body=") && !strings.Contains(a, "[body]=") {
					continue
				}
				ok = true
				prev := ""
				if i > 0 {
					prev = args[2+i-1]
				}
				if value, isFile := strings.CutPrefix(a[strings.Index(a, "=")+1:], "@"); isFile && (prev == "-F" || prev == "--field") {
					files = append(files, value)
				}
			}
			return files, ok
		}
	}
	return nil, false
}

// flagValues は、names のどれかのフラグの値を集める（`--flag value` と `--flag=value`）。
func flagValues(args []string, names []string) []string {
	var values []string
	for i := 0; i < len(args); i++ {
		for _, name := range names {
			if args[i] == name && i+1 < len(args) {
				values = append(values, args[i+1])
			} else if v, ok := strings.CutPrefix(args[i], name+"="); ok {
				values = append(values, v)
			}
		}
	}
	return values
}

// literal は単語の引用を外した文字列を返す。展開（変数やコマンド置換）は書かれたまま残す。
func literal(w *syntax.Word) string {
	var b strings.Builder
	for _, part := range w.Parts {
		switch p := part.(type) {
		case *syntax.Lit:
			b.WriteString(p.Value)
		case *syntax.SglQuoted:
			b.WriteString(p.Value)
		case *syntax.DblQuoted:
			for _, q := range p.Parts {
				if lit, isLit := q.(*syntax.Lit); isLit {
					b.WriteString(lit.Value)
				} else {
					_ = syntax.NewPrinter().Print(&b, q)
				}
			}
		default:
			_ = syntax.NewPrinter().Print(&b, part)
		}
	}
	return b.String()
}

// readFile は本文のファイルを読む。標準入力（-）・展開を含むパス・読めないファイルは飛ばす。
func readFile(cwd, path string) (string, bool) {
	if path == "" || path == "-" || strings.ContainsAny(path, "$`*?") {
		return "", false
	}
	if !filepath.IsAbs(path) {
		if !filepath.IsAbs(cwd) {
			return "", false
		}
		path = filepath.Join(cwd, path)
	}
	f, err := os.Open(path)
	if err != nil {
		return "", false
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxFileBytes))
	if err != nil {
		return "", false
	}
	return string(data), true
}
