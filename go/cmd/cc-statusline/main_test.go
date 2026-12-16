package main

import (
	"encoding/json/v2"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/tak848/dotfiles/go/internal/render"
)

func ptr[T any](v T) *T { return &v }

// stripANSI は表示内容だけを取り出す。セパレータの重複判定などに使う。
// OSC 8 の URL まで正しく飛ばす必要があるので、描画側と同じ実装を使う。
func stripANSI(s string) string { return render.StripANSI(s) }

// checkLine は全ケースに共通する不変条件を確かめる。行が増える・崩れるバグは
// 個別の期待文字列より、この 4 つで捕まえたほうが確実に効く。
func checkLine(t *testing.T, line string, width int) {
	t.Helper()

	if strings.ContainsAny(line, "\n\r") {
		t.Errorf("line contains a newline, which would add a phantom row: %q", line)
	}
	if w := render.Width(line); w > width {
		t.Errorf("line width = %d, exceeds %d: %q", w, width, line)
	}

	plain := stripANSI(line)
	if strings.Contains(plain, "|  |") || strings.Contains(plain, " |  ") {
		t.Errorf("line has an empty segment between separators: %q", plain)
	}
	if strings.HasPrefix(strings.TrimSpace(plain), "|") || strings.HasSuffix(strings.TrimSpace(plain), "|") {
		t.Errorf("line starts or ends with a separator: %q", plain)
	}
}

// fullData は全フィールドが揃った入力。各テストはここから必要な部分を削る。
func fullData() *Data {
	d := &Data{}
	d.Model.DisplayName = "Opus"
	d.ContextWindow.UsedPercentage = ptr(25.0)
	d.ContextWindow.ContextWindowSize = 1_000_000
	d.ContextWindow.CurrentUsage = &struct {
		InputTokens              float64 `json:"input_tokens"`
		CacheCreationInputTokens float64 `json:"cache_creation_input_tokens"`
		CacheReadInputTokens     float64 `json:"cache_read_input_tokens"`
	}{InputTokens: 50_000, CacheReadInputTokens: 200_000}
	d.Cost.TotalCostUSD = 1.23
	d.Cost.TotalDurationMs = 754_000
	d.Cost.TotalAPIDurationMs = 251_000
	d.Cost.TotalLinesAdded = 156
	d.Cost.TotalLinesRemoved = 23
	d.Workspace.GitWorktree = "feat-x"
	d.Workspace.Repo = &struct {
		Host  string `json:"host"`
		Owner string `json:"owner"`
		Name  string `json:"name"`
	}{Host: "github.com", Owner: "tak848", Name: "dotfiles"}
	d.OutputStyle.Name = "default"
	d.Effort = &struct {
		Level string `json:"level"`
	}{Level: "high"}
	d.Thinking.Enabled = true
	d.PromptCache = &PromptCache{Warm: true, CachingObserved: true, TTL: "1h", Misses: 2, HitRatio: ptr(0.91)}
	d.RateLimits = &struct {
		FiveHour   *Window `json:"five_hour"`
		SevenDay   *Window `json:"seven_day"`
		SpendLimit *Window `json:"spend_limit"`
	}{
		// 2100 年。テストの now より確実に未来にして、時刻表記が出る状態にする。
		FiveHour: &Window{UsedPercentage: 23.5, ResetsAt: 4102412400},
		SevenDay: &Window{UsedPercentage: 41.2, ResetsAt: 4102412400},
	}
	d.PR = &struct {
		Number      float64 `json:"number"`
		URL         string  `json:"url"`
		ReviewState string  `json:"review_state"`
		Kind        string  `json:"kind"`
	}{Number: 1234, URL: "https://github.com/tak848/dotfiles/pull/1234", ReviewState: "approved"}
	d.SessionID = "abc12345-6789-0000"
	d.SessionName = "my-session"
	d.Version = "2.1.257"
	return d
}

func TestRenderModelLine(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		mutate      func(*Data)
		wantContain []string
		wantAbsent  []string
	}{
		// auto-compact が無効だと used_percentage は context window に対する
		// 割合なので、閾値は context window と同じになり、2 つ目の割合は出さない。
		"full": {
			mutate:      func(*Data) {},
			wantContain: []string{"[Opus·high]", "⎇ feat-x", "25%", "(250k/1000k)"},
			wantAbsent:  []string{" of "},
		},
		// 2.1.346 の実機で 1M の model（auto = 400K）から来た値。
		"auto_compact_window": {
			mutate: func(d *Data) {
				d.ContextWindow.UsedPercentage = ptr(23.0)
				d.ContextWindow.CurrentUsage.InputTokens = 2
				d.ContextWindow.CurrentUsage.CacheCreationInputTokens = 22_478
				d.ContextWindow.CurrentUsage.CacheReadInputTokens = 71_172
			},
			wantContain: []string{"23%", "(93k/400k)", "· 9% of 1000k"},
		},
		"no_effort": {
			mutate:      func(d *Data) { d.Effort = nil },
			wantContain: []string{"[Opus]"},
		},
		"unknown_effort": {
			mutate:      func(d *Data) { d.Effort.Level = "turbo" },
			wantContain: []string{"[Opus·turbo]"},
		},
		"fast_mode": {
			mutate:      func(d *Data) { d.FastMode = true },
			wantContain: []string{"[Opus·high·fast]"},
		},
		"thinking_off": {
			mutate:      func(d *Data) { d.Thinking.Enabled = false },
			wantContain: []string{"nothink"},
		},
		"output_style": {
			mutate:      func(d *Data) { d.OutputStyle.Name = "explanatory" },
			wantContain: []string{"‹explanatory›"},
		},
		"agent": {
			mutate: func(d *Data) {
				d.Agent = &struct {
					Name string `json:"name"`
				}{Name: "reviewer"}
			},
			wantContain: []string{"@reviewer"},
		},
		// 使用率が未確定のうちは 0% と言い切らず伏せる。バーの枠は出したまま。
		"percentage_null": {
			mutate:      func(d *Data) { d.ContextWindow.UsedPercentage = nil },
			wantContain: []string{"--%", "▏"},
			wantAbsent:  []string{"0%"},
		},
		// current_usage が null のときに 0k と出すと嘘になるので伏せる。閾値も
		// トークン数から逆算するので分からない。
		"usage_null": {
			mutate:      func(d *Data) { d.ContextWindow.CurrentUsage = nil },
			wantContain: []string{"(--k/--k)", "· --% of 1000k"},
		},
		"no_worktree": {
			mutate:     func(d *Data) { d.Workspace.GitWorktree = "" },
			wantAbsent: []string{"⎇"},
		},
		"empty_model": {
			mutate:      func(d *Data) { d.Model.DisplayName = "" },
			wantContain: []string{"[?·high]"},
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			d := fullData()
			tt.mutate(d)
			got := renderModelLine(d, 120)
			checkLine(t, got, 120)
			for _, want := range tt.wantContain {
				if !strings.Contains(stripANSI(got), want) {
					t.Errorf("renderModelLine() = %q, want it to contain %q", got, want)
				}
			}
			for _, absent := range tt.wantAbsent {
				if strings.Contains(stripANSI(got), absent) {
					t.Errorf("renderModelLine() = %q, want it not to contain %q", got, absent)
				}
			}
		})
	}
}

func TestRenderCostLine(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 3, 23, 10, 0, 0, 0, time.Local)
	soon := float64(now.Add(time.Hour).Unix())

	tests := map[string]struct {
		mutate      func(*Data)
		wantContain []string
		wantAbsent  []string
	}{
		"full": {
			mutate:      func(d *Data) { d.PromptCache.ExpiresAt = ptr(soon) },
			wantContain: []string{"$1.23", "12:34", "(api 33%)", "+156", "-23", "cache 1h", "warm(~11:00)", "91%", "miss2", "5h:", "7d:"},
		},
		// 統計が届く前でも枠は残す。消すと初回応答で行が横に伸びる。
		"no_prompt_cache": {
			mutate:      func(d *Data) { d.PromptCache = nil },
			wantContain: []string{"cache -- -- --% miss0"},
		},
		"caching_not_observed": {
			mutate:      func(d *Data) { d.PromptCache.CachingObserved = false },
			wantContain: []string{"cache -- -- --% miss0"},
		},
		"cold": {
			mutate:      func(d *Data) { d.PromptCache.Warm = false },
			wantContain: []string{"cold"},
			wantAbsent:  []string{"warm"},
		},
		// 期限を過ぎた expires_at は時刻を伏せる。枠は残すので幅は動かない。
		"expired": {
			mutate:      func(d *Data) { d.PromptCache.ExpiresAt = ptr(float64(now.Add(-time.Hour).Unix())) },
			wantContain: []string{"warm(~--:--)"},
		},
		"hit_ratio_null": {
			mutate:      func(d *Data) { d.PromptCache.HitRatio = nil },
			wantContain: []string{"cache 1h", "--%"},
		},
		// ミスが 0 でも miss0 を出す。出し入れすると幅が動く。
		"no_misses": {
			mutate:      func(d *Data) { d.PromptCache.Misses = 0 },
			wantContain: []string{"miss0"},
		},
		"miss_cause": {
			mutate: func(d *Data) {
				d.PromptCache.LastMissCause = &struct {
					Causes []string `json:"causes"`
				}{Causes: []string{"tools_changed", "system_prompt_changed"}}
			},
			wantContain: []string{"miss2(tools+system)"},
		},
		// 型定義に無い値でも落とさず、_changed を外して出す。
		"miss_cause_unknown": {
			mutate: func(d *Data) {
				d.PromptCache.LastMissCause = &struct {
					Causes []string `json:"causes"`
				}{Causes: []string{"new_thing_changed"}}
			},
			wantContain: []string{"miss2(new_thing)"},
		},
		// 原因を特定できなかったミスでは last_miss_cause が null になる。
		"miss_cause_null": {
			mutate:      func(*Data) {},
			wantContain: []string{"miss2"},
			wantAbsent:  []string{"miss2("},
		},
		"no_rate_limits": {
			mutate:      func(d *Data) { d.RateLimits = nil },
			wantContain: []string{"5h:--%", "7d:--%"},
		},
		"only_five_hour": {
			mutate:      func(d *Data) { d.RateLimits.SevenDay = nil },
			wantContain: []string{"5h:", "7d:--%"},
		},
		"spend_limit": {
			mutate:      func(d *Data) { d.RateLimits.SpendLimit = &Window{UsedPercentage: 62.8} },
			wantContain: []string{"$:"},
		},
		"no_api_duration": {
			mutate:      func(d *Data) { d.Cost.TotalAPIDurationMs = 0 },
			wantContain: []string{"(api --%)"},
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			d := fullData()
			tt.mutate(d)
			got := renderCostLine(d, now, 200)
			checkLine(t, got, 200)
			for _, want := range tt.wantContain {
				if !strings.Contains(stripANSI(got), want) {
					t.Errorf("renderCostLine() = %q, want it to contain %q", stripANSI(got), want)
				}
			}
			for _, absent := range tt.wantAbsent {
				if strings.Contains(stripANSI(got), absent) {
					t.Errorf("renderCostLine() = %q, want it not to contain %q", stripANSI(got), absent)
				}
			}
		})
	}
}

func TestRenderSessionLine(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		mutate      func(*Data)
		links       bool
		wantContain []string
		wantAbsent  []string
	}{
		"full": {
			mutate:      func(*Data) {},
			wantContain: []string{"tak848/dotfiles", "#1234", "✓", "my-session", "abc12345", "v2.1.257"},
		},
		"no_repo": {
			mutate:     func(d *Data) { d.Workspace.Repo = nil },
			wantAbsent: []string{"tak848/dotfiles"},
		},
		"no_pr": {
			mutate:     func(d *Data) { d.PR = nil },
			wantAbsent: []string{"#1234"},
		},
		"merge_request": {
			mutate:      func(d *Data) { d.PR.Kind = "mr" },
			wantContain: []string{"!1234"},
			wantAbsent:  []string{"#1234"},
		},
		"changes_requested": {
			mutate:      func(d *Data) { d.PR.ReviewState = "changes_requested" },
			wantContain: []string{"✗"},
		},
		"draft": {
			mutate:      func(d *Data) { d.PR.ReviewState = "draft" },
			wantContain: []string{"◌"},
		},
		// review_state だけが単独で欠落することがある。
		"no_review_state": {
			mutate:      func(d *Data) { d.PR.ReviewState = "" },
			wantContain: []string{"#1234"},
		},
		"no_session_name": {
			mutate:      func(d *Data) { d.SessionName = "" },
			wantContain: []string{"abc12345"},
			wantAbsent:  []string{"my-session"},
		},
		"remote": {
			mutate: func(d *Data) {
				d.Remote = &struct {
					SessionID string `json:"session_id"`
				}{SessionID: "x"}
			},
			wantContain: []string{"⇄"},
		},
		// 非 git ディレクトリでは repo も PR も無い。行は最小形になるが空にはならない。
		"minimal": {
			mutate: func(d *Data) {
				d.Workspace.Repo = nil
				d.PR = nil
				d.SessionName = ""
			},
			wantContain: []string{"abc12345", "v2.1.257"},
		},
		"links_enabled": {
			mutate:      func(*Data) {},
			links:       true,
			wantContain: []string{"\033]8;;https://github.com/tak848/dotfiles\a"},
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			d := fullData()
			tt.mutate(d)
			got := renderSessionLine(d, 200, tt.links)
			checkLine(t, got, 200)
			hay := got
			if !tt.links {
				hay = stripANSI(got)
			}
			for _, want := range tt.wantContain {
				if !strings.Contains(hay, want) {
					t.Errorf("renderSessionLine() = %q, want it to contain %q", hay, want)
				}
			}
			for _, absent := range tt.wantAbsent {
				if strings.Contains(stripANSI(got), absent) {
					t.Errorf("renderSessionLine() = %q, want it not to contain %q", stripANSI(got), absent)
				}
			}
		})
	}
}

// TestSanitizesHostileStrings は外部由来の文字列に制御文字が混ざっても行が
// 増えないことを確かめる。session_name はユーザーが自由に付けられる。
func TestSanitizesHostileStrings(t *testing.T) {
	t.Parallel()

	d := fullData()
	d.SessionName = "evil\nsecond line"
	d.Workspace.GitWorktree = "wt\033[31m"
	d.Model.DisplayName = "Opus\x07"

	for _, line := range []string{
		renderModelLine(d, 120),
		renderSessionLine(d, 120, true),
	} {
		checkLine(t, line, 120)
	}
}

// TestDecodeNullsAreNotZero は null が 0 に化けないことを確かめる。
// encoding/json/v2 は非ポインタ型に null を入れるとゼロ値にするので、
// ここが崩れると /compact 直後に「0k・0%」という嘘が表示される。
func TestDecodeNullsAreNotZero(t *testing.T) {
	t.Parallel()

	const input = `{
		"model": {"display_name": "Opus"},
		"context_window": {
			"used_percentage": null,
			"remaining_percentage": null,
			"context_window_size": 200000,
			"current_usage": null
		},
		"prompt_cache": {"caching_observed": true, "warm": true, "ttl": "1h", "expires_at": null, "hit_ratio": null},
		"session_id": "abc12345",
		"version": "2.1.257"
	}`

	var d Data
	if err := json.Unmarshal([]byte(input), &d); err != nil {
		t.Fatalf("Unmarshal() error = %v", err)
	}
	if d.ContextWindow.UsedPercentage != nil {
		t.Errorf("UsedPercentage = %v, want nil", *d.ContextWindow.UsedPercentage)
	}
	if d.ContextWindow.CurrentUsage != nil {
		t.Error("CurrentUsage should stay nil so that it is distinguishable from zero tokens")
	}
	if d.PromptCache == nil || d.PromptCache.HitRatio != nil || d.PromptCache.ExpiresAt != nil {
		t.Error("prompt_cache null fields should stay nil")
	}
}

func TestDecodeZeroAndNullUsage(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name, usage string
		wantNil     bool
	}{
		{"null", `{"USED_PERCENTAGE":null,"CURRENT_USAGE":null}`, true},
		{"missing", `{}`, true},
		{"zero", `{"USED_PERCENTAGE":0,"CURRENT_USAGE":{"INPUT_TOKENS":0}}`, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var d Data
			payload := `{"CONTEXT_WINDOW":` + tt.usage + `,"unknown":{"field":null}}`
			if err := json.UnmarshalRead(strings.NewReader(payload), &d, json.MatchCaseInsensitiveNames(true)); err != nil {
				t.Fatal(err)
			}
			if (d.ContextWindow.UsedPercentage == nil) != tt.wantNil || (d.ContextWindow.CurrentUsage == nil) != tt.wantNil {
				t.Fatalf("null/missing and zero must stay distinct: %+v", d.ContextWindow)
			}
			line := stripANSI(renderModelLine(&d, 200))
			if tt.wantNil && (!strings.Contains(line, "--%") || !strings.Contains(line, "--k/")) {
				t.Errorf("null/missing usage must render placeholders: %q", line)
			}
			if !tt.wantNil && (!strings.Contains(line, "0%") || !strings.Contains(line, "(0k/")) {
				t.Errorf("real zero usage must render zero: %q", line)
			}
		})
	}
}

// TestDecodeAcceptsFractionalNumbers は epoch やトークン数が小数で来ても
// decode 全体が落ちないことを確かめる。int64 で受けているとここで失敗し、
// statusline が丸ごと消える。
func TestDecodeAcceptsFractionalNumbers(t *testing.T) {
	t.Parallel()

	const input = `{
		"cost": {"total_cost_usd": 1.5, "total_duration_ms": 754000.5, "total_lines_added": 156.0},
		"context_window": {"context_window_size": 200000.0, "current_usage": {"input_tokens": 8500.5}},
		"rate_limits": {"five_hour": {"used_percentage": 23.5, "resets_at": 1756800000.0}},
		"prompt_cache": {"caching_observed": true, "expires_at": 1756800000.5, "misses": 2.0},
		"pr": {"number": 1234.0, "url": "https://example.com/pull/1234"}
	}`

	var d Data
	if err := json.Unmarshal([]byte(input), &d); err != nil {
		t.Fatalf("Unmarshal() error = %v", err)
	}
	if d.RateLimits == nil || d.RateLimits.FiveHour == nil || d.RateLimits.FiveHour.ResetsAt == 0 {
		t.Error("fractional resets_at should decode")
	}
	if d.PR == nil || int(d.PR.Number) != 1234 {
		t.Error("fractional pr.number should decode")
	}
}

// TestCompactWindow は整数に丸められた used_percentage から auto-compact の
// 閾値を推定できることを確かめる。四捨五入と切り捨てのどちらで丸められても、
// 切りのよい本来の閾値に当たる必要がある。
func TestCompactWindow(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		tokens, pct, size float64
		want              float64
		wantOK            bool
	}{
		// 2.1.346 の実機で 1M の model から来た値（93,652 トークンで 23%）。
		"auto_400k":            {tokens: 93_652, pct: 23, size: 1_000_000, want: 400_000, wantOK: true},
		"auto_400k_late":       {tokens: 300_000, pct: 75, size: 1_000_000, want: 400_000, wantOK: true},
		"auto_400k_round_half": {tokens: 30_000, pct: 8, size: 1_000_000, want: 400_000, wantOK: true}, // 7.5 を四捨五入
		"auto_400k_floor":      {tokens: 30_000, pct: 7, size: 1_000_000, want: 400_000, wantOK: true}, // 7.5 を切り捨て
		"autocompact_500k":     {tokens: 123_456, pct: 25, size: 1_000_000, want: 500_000, wantOK: true},
		"autocompact_450k":     {tokens: 200_000, pct: 44, size: 1_000_000, want: 450_000, wantOK: true},
		"autocompact_350k":     {tokens: 105_000, pct: 30, size: 1_000_000, want: 350_000, wantOK: true},
		// auto-compact が無効なら context window に対する割合なので、閾値は
		// context window になり、それより大きくはならない。
		"disabled_1m":   {tokens: 250_000, pct: 25, size: 1_000_000, want: 1_000_000, wantOK: true},
		"disabled_200k": {tokens: 50_000, pct: 25, size: 200_000, want: 200_000, wantOK: true},
		// 小数で来たら丸められていないので、そのまま割る。
		"fractional": {tokens: 93_652, pct: 23.413, size: 1_000_000, want: 400_000, wantOK: true},
		"no_tokens":  {tokens: 0, pct: 23, size: 1_000_000, wantOK: false},
		"usage_null": {tokens: -1, pct: 23, size: 1_000_000, wantOK: false},
		"zero_pct":   {tokens: 10_000, pct: 0, size: 1_000_000, wantOK: false},
		// 閾値を超えて続いた session で 100 に止められていると、逆算した分母が
		// トークン数に付いて動くので推定しない。
		"past_threshold": {tokens: 520_000, pct: 100, size: 1_000_000, wantOK: false},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got, ok := compactWindow(tt.tokens, tt.pct, tt.size)
			if ok != tt.wantOK {
				t.Fatalf("compactWindow(%v, %v, %v) ok = %v, want %v", tt.tokens, tt.pct, tt.size, ok, tt.wantOK)
			}
			if ok && math.Abs(got-tt.want) > 500 {
				t.Errorf("compactWindow(%v, %v, %v) = %v, want %v", tt.tokens, tt.pct, tt.size, got, tt.want)
			}
		})
	}
}

// TestDecodeLastMissCause は last_miss_cause を docs の JSON の形で読めることを
// 確かめる。causes 以外の数（tools_added など）が並んでいても落ちない。
func TestDecodeLastMissCause(t *testing.T) {
	t.Parallel()

	const input = `{"prompt_cache": {"caching_observed": true, "misses": 2,
		"last_miss_cause": {"causes": ["tools_changed"], "tools_added": 2, "tools_removed": 0},
		"miss_causes": {"tools_changed": 2}}}`

	var d Data
	if err := json.Unmarshal([]byte(input), &d); err != nil {
		t.Fatalf("Unmarshal() error = %v", err)
	}
	if got := missCause(d.PromptCache); got != "tools" {
		t.Errorf("missCause() = %q, want %q", got, "tools")
	}
}

func TestBarWidthShrinksWithTerminal(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		width int
		want  int
	}{
		"wide":   {width: 200, want: 25},
		"medium": {width: 100, want: 15},
		"narrow": {width: 60, want: 8},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if got := barWidth(tt.width); got != tt.want {
				t.Errorf("barWidth(%d) = %d, want %d", tt.width, got, tt.want)
			}
		})
	}
}

// TestLayoutDoesNotGrowWhenDataArrives は、指標がまだ届いていない状態と
// 全部揃った状態でセグメントの数が変わらないことを確かめる。値が来た瞬間に
// 行が横に伸びると、読んでいる位置が飛ぶ。
func TestLayoutDoesNotGrowWhenDataArrives(t *testing.T) {
	t.Parallel()

	now := time.Now()
	full := fullData()

	// セッション開始直後に相当する、指標がまだ何も届いていない状態。
	empty := fullData()
	empty.ContextWindow.UsedPercentage = nil
	empty.ContextWindow.CurrentUsage = nil
	empty.PromptCache = nil
	empty.RateLimits = nil
	empty.PR = nil

	tests := map[string]struct {
		got, want string
	}{
		"cost":    {got: renderCostLine(empty, now, 200), want: renderCostLine(full, now, 200)},
		"session": {got: renderSessionLine(empty, 200, false), want: renderSessionLine(full, 200, false)},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			gotSeps := strings.Count(stripANSI(tt.got), "|")
			wantSeps := strings.Count(stripANSI(tt.want), "|")
			if gotSeps != wantSeps {
				t.Errorf("segment count changes as data arrives: %d vs %d\n  empty: %q\n  full:  %q",
					gotSeps, wantSeps, stripANSI(tt.got), stripANSI(tt.want))
			}
		})
	}

	// 1 行目はセパレータを持たないので、枠そのものが残ることを直接見る。
	line := stripANSI(renderModelLine(empty, 200))
	for _, want := range []string{"▏", "--%", "(--k/"} {
		if !strings.Contains(line, want) {
			t.Errorf("renderModelLine() = %q, want it to keep %q while values are missing", line, want)
		}
	}
}

// TestNarrowTerminalKeepsAnchors は端末が狭くても各行の要となる情報が
// 残ることを確かめる。行が空になると statusline の高さが変わってしまう。
func TestNarrowTerminalKeepsAnchors(t *testing.T) {
	t.Parallel()

	d := fullData()
	for _, width := range []int{40, 60, 80} {
		model := renderModelLine(d, width)
		cost := renderCostLine(d, time.Now(), width)
		session := renderSessionLine(d, width, false)

		for _, line := range []string{model, cost, session} {
			checkLine(t, line, width)
			if strings.TrimSpace(stripANSI(line)) == "" {
				t.Errorf("width %d produced an empty line", width)
			}
		}
		if !strings.Contains(stripANSI(model), "Opus") {
			t.Errorf("width %d dropped the model badge: %q", width, stripANSI(model))
		}
		if !strings.Contains(stripANSI(cost), "$") {
			t.Errorf("width %d dropped the cost: %q", width, stripANSI(cost))
		}
		if !strings.Contains(stripANSI(session), "v2.1.257") {
			t.Errorf("width %d dropped the version: %q", width, stripANSI(session))
		}
	}
}
