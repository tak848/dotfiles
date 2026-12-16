package phrase

import (
	"strings"
	"testing"
)

func words(hits []Hit) []string {
	var w []string
	for _, h := range hits {
		w = append(w, h.Word)
	}
	return w
}

func TestFindRules(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, text string
		want       []string
	}{
		{"黙って", "存在しない profile 名は黙って無視される。", []string{"黙って"}},
		{"潰す", "未確認の項目があるので潰します。", []string{"潰す"}},
		{"潰す（否定）", "可能性を潰さないまま進めた。", []string{"潰す"}},
		{"握り潰すは対象外", "429 を握り潰している件を直した。", nil},
		{"時間を潰すは対象外", "待ち時間を潰した。", nil},
		{"食い潰すは対象外", "context を食い潰す。", nil},
		{"倒す", "安全側に倒しています。", []string{"〜に倒す"}},
		{"倒す（へ）", "deny へ倒す。", []string{"〜に倒す"}},
		{"を倒すは対象外", "木を倒す。", nil},
		{"逃がす", "別の issue に逃がしたのは誤りでした。", []string{"〜に逃がす"}},
		{"取り逃がすは対象外", "通知を取り逃がしていた。", nil},
		{"効くのは（反映の意味）は対象外", "この変数が効くのは primary を切り替えたときだけ。効いているのは shims だけ。", nil},
		{"効いたのは", "特に効いたのは 3 点です。", []string{"効く"}},
		{"効いてくる", "あとで効いてくる。", []string{"効く"}},
		{"ほうが効く", "名指しするほうが効く。", []string{"効く"}},
		{"設定が効くは対象外", "この設定は primary にも効く。設定が効かない。", nil},
		{"有効かは対象外", "有効かどうかは確かめていない。", nil},
		{"複数", "黙って捨てる。安全側に倒す。", []string{"黙って", "〜に倒す"}},
		{"窓", "デプロイの窓では旧コードしか動かない。", []string{"窓"}},
		{"窓（時間窓）", "集計の時間窓を広げた。", []string{"窓"}},
		{"窓口・検索窓・窓関数も当たる", "請求の窓口に聞く。検索窓に入れる。窓関数を掛ける。", []string{"窓"}},
		{"知らせ", "終わり次第知らせます。", []string{"知らせ"}},
		{"知らせ（名詞）", "知らせが来たら進めます。お知らせします。", []string{"知らせ"}},
		{"配線", "呼び出し側の配線をやっていませんでした。", []string{"配線"}},
		{"比喩と直訳", "黙って捨てる。配線する。", []string{"黙って", "配線"}},
		{"正典", "正典に照らして確かめた。", []string{"正典"}},
		{"正典（かぎ括弧で用語として）", "「正典」に照らして確かめた。", nil},
		{"幸福経路", "幸福経路だけテストした。", []string{"幸福経路"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := words(Find(tc.text))
			if strings.Join(got, ",") != strings.Join(tc.want, ",") {
				t.Fatalf("Find(%q) = %v, want %v", tc.text, got, tc.want)
			}
		})
	}
}

func TestFindSkipsCodeQuotesAndMentions(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, text string }{
		{"フェンス", "例:\n```\n黙って無視される\n```\n"},
		{"チルダのフェンス", "~~~text\n安全側に倒す\n~~~"},
		{"インラインコード", "`黙って` を使わない。"},
		{"二重のバッククォート", "``a ` 黙って``"},
		{"引用行", "> 黙って無視される\n本文。"},
		{"かぎ括弧", "「黙って無視される」を「気づかないうちに無視される」に直した。"},
		{"入れ子のかぎ括弧", "「例:『黙って』と「潰す」」"},
		{"二重かぎ括弧", "『安全側に倒す』"},
		{"HTML の pre", "<p>例:</p>\n<pre>git commit -m \"黙って\n無視される\"</pre>"},
		{"HTML の code", "<td><code>安全側に倒す</code></td>"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := Find(tc.text); len(got) != 0 {
				t.Fatalf("Find(%q) = %v, want none", tc.text, words(got))
			}
		})
	}
}

func TestFindOutsideUnclosedMarks(t *testing.T) {
	t.Parallel()
	// 閉じていない括弧・バッククォートは除かない。フェンスの後の本文も対象。
	for _, text := range []string{
		"「黙って無視される",
		"`黙って無視される",
		"```\ncode\n```\n黙って無視される",
	} {
		if got := words(Find(text)); len(got) != 1 || got[0] != "黙って" {
			t.Errorf("Find(%q) = %v, want [黙って]", text, got)
		}
	}
}

func TestHitExcerptAndCount(t *testing.T) {
	t.Parallel()
	text := "前の行\n" + strings.Repeat("あ", 40) + "黙って" + strings.Repeat("い", 40) + "\n黙って消える。`黙って`"
	hits := Find(text)
	if len(hits) != 1 {
		t.Fatalf("hits = %v", words(hits))
	}
	h := hits[0]
	want := "…" + strings.Repeat("あ", 30) + "黙って" + strings.Repeat("い", 30) + "…"
	if h.Excerpt != want {
		t.Errorf("Excerpt = %q, want %q", h.Excerpt, want)
	}
	if h.Count != 2 {
		t.Errorf("Count = %d, want 2 (インラインコードの中は数えない)", h.Count)
	}
	out := Format(hits)
	for _, s := range []string{"「黙って」", "ほかに 1 か所", "言い換えの例"} {
		if !strings.Contains(out, s) {
			t.Errorf("Format() = %q, want it to contain %q", out, s)
		}
	}
}

func TestMaskKeepsOffsets(t *testing.T) {
	t.Parallel()
	text := "a「いう」b`c`\n> d\n```\ne\n```\nf"
	m := mask(text)
	if len(m) != len(text) {
		t.Fatalf("len(mask) = %d, want %d", len(m), len(text))
	}
	if strings.Count(m, "\n") != strings.Count(text, "\n") {
		t.Fatalf("mask changed the line breaks: %q", m)
	}
	if !strings.HasPrefix(m, "a") || !strings.HasSuffix(m, "f") || strings.Contains(m, "いう") || strings.Contains(m, "d") || strings.Contains(m, "e") {
		t.Fatalf("mask = %q", m)
	}
}
