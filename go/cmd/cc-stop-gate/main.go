// cc-stop-gate は、応答終了時に plan / 依頼の完遂確認を要求する。
// 編集履歴、内部 TODO、transcript の読み取りには依存しない。
// pause-tool サブコマンドは CC_STOP_GATE_PAUSE_TOOLS 用の PostToolUse hook（pause.go）。
package main

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/tak848/dotfiles/go/internal/gitstate"
)

const (
	maxInputBytes  = 4 << 20
	maxReasonBytes = 9000
	checkTimeout   = 25 * time.Second
)

// externalWaitEnv は、turn の外で起きたこと（別のエージェントに任せた作業の結果、承認の結果、
// 購読した通知など）をホストが後から新しい turn として届ける環境のための設定。
// これらの待ちは background_tasks にも session_crons にも出ないので、有効なときは
// 待つ対象を書いた「作業待機」を、1 回だけ差し戻して待つ前に確かめさせ（decide.go の waitCheck）、
// 書き直された作業待機（stop_hook_active が true）を通す。待つ相手が実在するかは確かめない。
const externalWaitEnv = "CC_STOP_GATE_EXTERNAL_WAIT"

// phraseCheckEnv は、比喩の動詞の言い回しの確認（decide.go の decide）だけを止める設定。
// cc-phrase-check と同じ変数で、0 / false / off / no で無効になる。
const phraseCheckEnv = "CC_PHRASE_CHECK"

type input struct {
	Event       string  `json:"hook_event_name"`
	Mode        string  `json:"permission_mode"`
	CWD         string  `json:"cwd"`
	LastMessage *string `json:"last_assistant_message"`
	// StopHookActive は、Claude Code が既に Stop hook による継続中のとき true（公式 docs hooks の Stop input）。
	StopHookActive  bool             `json:"stop_hook_active"`
	BackgroundTasks []jsontext.Value `json:"background_tasks"`
	SessionCrons    []jsontext.Value `json:"session_crons"`
}

type decision struct {
	Decision string `json:"decision"`
	Reason   string `json:"reason"`
}

type checkFunc func(context.Context, string, []string) []string

type lookupEnv func(string) (string, bool)

func main() {
	if len(os.Args) > 1 && os.Args[1] == pauseToolCommand {
		runPause(os.Stdin, os.Stdout, os.LookupEnv)
		return
	}
	// 出力できなくても exit 2 にしない。Stop の exit 2 は block となり、stderr が AI に渡る。
	run(os.Stdin, os.Stdout, os.LookupEnv, gitstate.CheckStop)
}

func run(stdin io.Reader, stdout io.Writer, env lookupEnv, check checkFunc) int {
	value, _ := env("CC_STOP_GATE")
	if disabled(value) {
		return 0
	}

	// 入力の異常は AI の作業では直せないので、差し戻さずに通す。
	data, err := io.ReadAll(io.LimitReader(stdin, maxInputBytes+1))
	if err != nil || len(data) > maxInputBytes {
		return 0
	}
	var in *input
	if err := json.Unmarshal(data, &in); err != nil || in == nil || in.Event != "Stop" || in.LastMessage == nil {
		return 0
	}
	switch in.Mode {
	case "plan", "default", "acceptEdits", "auto", "dontAsk", "bypassPermissions":
	default:
		return 0
	}

	message := analyze(*in.LastMessage)
	externalWait, _ := env(externalWaitEnv)
	phraseCheck, _ := env(phraseCheckEnv)
	f := facts{
		PhraseCheck:    !disabled(phraseCheck),
		CWD:            in.CWD,
		Mode:           in.Mode,
		Message:        message,
		Inflight:       inflightCount(in.BackgroundTasks) + inflightCount(in.SessionCrons),
		ExternalWait:   enabled(externalWait),
		StopHookActive: in.StopHookActive,
	}
	// 待機・質問予告と plan mode は git より先。背景作業中・質問中・計画作成中の差分に
	// commit を要求せず、不要なネットワーク照会も行わない。
	if message.Signature != waiting && message.Signature != question && in.Mode != "plan" {
		if !filepath.IsAbs(in.CWD) {
			f.Issues = []string{gitstate.CheckFailurePrefix + " [input-cwd] 作業ディレクトリを特定できません。対象ディレクトリの設定を確認してください。"}
		} else {
			ctx, cancel := context.WithTimeout(context.Background(), checkTimeout)
			f.Issues = check(ctx, in.CWD, requiredPROwners(env))
			if ctx.Err() != nil {
				f.Issues = append(f.Issues, gitstate.CheckFailurePrefix+" [deadline] git / PR の検査時間を超過しました。plan の照合では直らないため、先に表示された照会の接続・実行時間を確認してください。")
			}
			cancel()
		}
	}
	return emit(stdout, decide(f))
}

// 要素が null / 空オブジェクトの壊れた入力を稼働中の仕事として数えない。
// 実行中の仕事の抽出自体は Claude Code の registry が担う。
func inflightCount(items []jsontext.Value) int {
	count := 0
	for _, raw := range items {
		var item struct {
			ID string `json:"id"`
		}
		if json.Unmarshal(raw, &item) == nil && strings.TrimSpace(item.ID) != "" {
			count++
		}
	}
	return count
}

func disabled(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "0", "false", "off", "no":
		return true
	default:
		return false
	}
}

// enabled は、明示的に有効にされたときだけ true を返す。未設定・空・それ以外の値は無効のまま。
func enabled(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "1", "true", "on", "yes":
		return true
	default:
		return false
	}
}

func requiredPROwners(env lookupEnv) []string {
	value, set := env("CC_STOP_GATE_REQUIRE_PR_OWNERS")
	if !set {
		return []string{"tak848"}
	}
	var owners []string
	seen := map[string]bool{}
	for _, owner := range strings.Split(value, ",") {
		owner = strings.ToLower(strings.TrimSpace(owner))
		if owner != "" && !seen[owner] {
			owners = append(owners, owner)
			seen[owner] = true
		}
	}
	return owners
}

func emit(w io.Writer, d decision) int {
	if d.Decision == "" {
		return 0
	}
	_ = json.MarshalWrite(w, d)
	return 0
}

func block(reason string) decision {
	return decision{Decision: "block", Reason: clip(reason, maxReasonBytes)}
}

// byte 上限を守りつつ UTF-8 を途中で切らない。動的な理由を先に制限して、
// 最後に付ける完遂確認の指示が切り落とされないようにする。
func clip(text string, limit int) string {
	text = strings.ToValidUTF8(text, "?")
	if len(text) <= limit {
		return text
	}
	end := limit - len("…")
	for end > 0 && !utf8.RuneStart(text[end]) {
		end--
	}
	return text[:end] + "…"
}
