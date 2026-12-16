// Package phrase は、日本語の文章から、技術的な出来事を比喩で言う動詞の言い回し
// （「黙って無視される」「deny に倒す」など）を探す。cc-stop-gate（ターン最後の text）と
// cc-phrase-check（commit message・PR の本文などを書き込むコマンド）が使う。
//
// 一覧は語の禁止表ではない。グローバルの CLAUDE.md の「出来事を比喩の動詞で言わない」を
// 書いた後も出る言い回しだけを、普通の用法と区別できる形で足す（.claude/rules/phrase-check.md）。
package phrase

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/tak848/dotfiles/go/internal/render"
)

type rule struct {
	// word は差し戻し文に出す名前。
	word    string
	pattern *regexp.Regexp
	// skip は、一致の直前がこれで終わるなら一致としない言い方（「握り潰す」「取り逃がす」のような定着した言い方）。
	skip []string
	// say は言い換えの例。
	say string
}

var rules = []rule{
	{
		word:    "黙って",
		pattern: regexp.MustCompile(`黙って`),
		say:     "「気づかないうちに」「何も出さずに」。エラーや通知が出ないと分かっているときだけ「エラーを出さずに」。人に知らせずに行う意味なら「断らずに」「確認せずに」",
	},
	{
		word:    "潰す",
		pattern: regexp.MustCompile(`潰[さしすせそ]`),
		skip:    []string{"握り", "押し", "叩き", "暇を", "時間を"},
		say:     "「直す」「確かめる」「なくす」。何をしたのかで選ぶ",
	},
	{
		word:    "〜に倒す",
		pattern: regexp.MustCompile(`[にへ]倒[さしすせそ]`),
		say:     "「〜にする」「〜を優先する」「〜を選ぶ」",
	},
	{
		word:    "〜に逃がす",
		pattern: regexp.MustCompile(`[にへ]逃が[さしすせそ]`),
		say:     "「〜に移す」「〜で扱う」「〜に任せる」",
	},
	{
		// 「設定が効く（設定が反映される）」は普通の用法なので、効き目をぼかして言う形だけを対象にする。
		// 「効くのは」「効いているのは」は「この変数が効くのは〜だけ」のように反映の意味でも多く使われるので入れない。
		word:    "効く",
		pattern: regexp.MustCompile(`効いたのは|効いてく|地味に効|(?:ほう|方)が効[かきくけ]`),
		say:     "何がどう変わるのかを書く（「〜が速くなる」「〜を防げる」「〜の結果が変わる」など）",
	},
}

// Hit は一覧の言い回しの、文章の中で最初に見つかった箇所。
type Hit struct {
	Word string
	// Excerpt は一致した箇所を含む同じ行の、前後 excerptRunes 文字までの抜粋。
	Excerpt string
	Say     string
	// Count はその言い回しが見つかった数。
	Count int
}

const excerptRunes = 30

// Find は text から一覧の言い回しを探し、言い回しごとに最初の一致を返す。
// コード（フェンスの中とインライン、HTML の pre と code）、`>` で始まる引用行、「」『』の中は、
// 語そのものに触れていることが多いので除く。
func Find(text string) []Hit {
	masked := mask(text)
	var hits []Hit
	for _, r := range rules {
		var hit Hit
		for _, loc := range r.pattern.FindAllStringIndex(masked, -1) {
			if skipped(text[:loc[0]], r.skip) {
				continue
			}
			if hit.Count == 0 {
				hit = Hit{Word: r.word, Excerpt: excerpt(text, loc[0], loc[1]), Say: r.say}
			}
			hit.Count++
		}
		if hit.Count > 0 {
			hits = append(hits, hit)
		}
	}
	return hits
}

// Guide は差し戻し文の締めに使う、何をすべきかの説明。
const Guide = "何が起きたのか・何をしたのかを、その出来事の言葉で書け。読み手は比喩から出来事を補うことになり、補い方によって意味がずれる。コードの中、`>` の引用、「」の中で語そのものに触れている箇所は対象外。"

// Format は hits を差し戻し文の箇条書きにする。
func Format(hits []Hit) string {
	var b strings.Builder
	for _, h := range hits {
		b.WriteString("- 「")
		b.WriteString(h.Word)
		b.WriteString("」: ")
		b.WriteString(render.Sanitize(h.Excerpt))
		if h.Count > 1 {
			b.WriteString("（ほかに ")
			b.WriteString(strconv.Itoa(h.Count - 1))
			b.WriteString(" か所）")
		}
		b.WriteString("\n  言い換えの例: ")
		b.WriteString(h.Say)
		b.WriteByte('\n')
	}
	return strings.TrimSuffix(b.String(), "\n")
}

func skipped(before string, skip []string) bool {
	for _, s := range skip {
		if strings.HasSuffix(before, s) {
			return true
		}
	}
	return false
}

// mask は、除く箇所を同じバイト数の空白に置き換えた文字列を返す。改行は残すので、
// 置き換えた後の一致の位置は元の text でもそのまま使える。
func mask(text string) string {
	b := []byte(text)
	blank := func(from, to int) {
		for i := from; i < to; i++ {
			if b[i] != '\n' {
				b[i] = ' '
			}
		}
	}
	var fenceChar byte
	fenceLen := 0
	for start := 0; start <= len(text); {
		end := strings.IndexByte(text[start:], '\n')
		if end < 0 {
			end = len(text)
		} else {
			end += start
		}
		trimmed := strings.TrimSpace(text[start:end])
		char, count := fence(trimmed)
		switch {
		case fenceLen > 0:
			if char == fenceChar && count >= fenceLen && strings.TrimSpace(trimmed[count:]) == "" {
				fenceLen = 0
			}
			blank(start, end)
		case count >= 3:
			fenceChar, fenceLen = char, count
			blank(start, end)
		case strings.HasPrefix(trimmed, ">"):
			blank(start, end)
		default:
			maskInline(text, start, end, blank)
		}
		start = end + 1
	}
	// PR artifact などの HTML では、コードは pre と code の要素に入る。
	for _, loc := range htmlCode.FindAllStringIndex(text, -1) {
		blank(loc[0], loc[1])
	}
	return string(b)
}

var htmlCode = regexp.MustCompile(`(?is)<pre\b.*?</pre>|<code\b.*?</code>`)

var pairs = [][2]string{{"「", "」"}, {"『", "』"}}

// maskInline は 1 行の中のインラインコードと、「」『』で括った箇所を除く。閉じていなければ除かない。
func maskInline(text string, start, end int, blank func(int, int)) {
	for i := start; i < end; {
		if text[i] == '`' {
			n := 1
			for i+n < end && text[i+n] == '`' {
				n++
			}
			if j := closingTicks(text[i+n:end], n); j >= 0 {
				blank(i, i+n+j+n)
				i += n + j + n
				continue
			}
			i += n
			continue
		}
		matched := false
		for _, p := range pairs {
			if !strings.HasPrefix(text[i:end], p[0]) {
				continue
			}
			if j := closingPair(text[i:end], p); j >= 0 {
				blank(i, i+j)
				i += j
				matched = true
			}
			break
		}
		if !matched {
			i++
		}
	}
}

// closingTicks は s の中で、ちょうど n 個並んだバッククォートの位置を返す。無ければ -1。
func closingTicks(s string, n int) int {
	for i := 0; i < len(s); {
		if s[i] != '`' {
			i++
			continue
		}
		m := 1
		for i+m < len(s) && s[i+m] == '`' {
			m++
		}
		if m == n {
			return i
		}
		i += m
	}
	return -1
}

// closingPair は s（開き括弧で始まる）の中で、対応する閉じ括弧の直後の位置を返す。無ければ -1。
func closingPair(s string, p [2]string) int {
	depth := 0
	for i := 0; i < len(s); {
		switch {
		case strings.HasPrefix(s[i:], p[0]):
			depth++
			i += len(p[0])
		case strings.HasPrefix(s[i:], p[1]):
			depth--
			i += len(p[1])
			if depth == 0 {
				return i
			}
		default:
			i++
		}
	}
	return -1
}

func fence(line string) (byte, int) {
	if len(line) == 0 || (line[0] != '`' && line[0] != '~') {
		return 0, 0
	}
	count := 0
	for count < len(line) && line[count] == line[0] {
		count++
	}
	return line[0], count
}

// excerpt は一致箇所を含む行を、前後 excerptRunes 文字までに切り詰める。
func excerpt(text string, start, end int) string {
	lineStart := strings.LastIndexByte(text[:start], '\n') + 1
	lineEnd := len(text)
	if i := strings.IndexByte(text[end:], '\n'); i >= 0 {
		lineEnd = end + i
	}
	before := []rune(text[lineStart:start])
	after := []rune(text[end:lineEnd])
	prefix, suffix := "", ""
	if len(before) > excerptRunes {
		before = before[len(before)-excerptRunes:]
		prefix = "…"
	}
	if len(after) > excerptRunes {
		after = after[:excerptRunes]
		suffix = "…"
	}
	return strings.TrimSpace(prefix + string(before) + text[start:end] + string(after) + suffix)
}
