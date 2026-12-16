---
paths:
  - "go/cmd/cc-statusline/**"
  - "go/internal/render/**"
  - "go/internal/colors/**"
  - "claude-plugins/agent-row/**"
  - "run_onchange_after_45-build-statusline.sh.tmpl"
---

# statusline（cc-statusline）と subagent の行（agent-row の mod）

`go/cmd/cc-statusline` が画面下部の statusline を 3 行で描く。表示ロジックは `go/internal/render` に集約している。subagent の実行中だけプロンプトの下に出る行は、`claude-plugins/agent-row` の mod（後述）が描く。

入力 JSON のスキーマは [公式ドキュメント](https://code.claude.com/docs/en/statusline) にあるが、手元の環境で来るかどうかは別問題なので、実装時に確認した結果を残す。

- `context_window.used_percentage` は 2.1.336 から auto-compact の閾値に対する割合で、auto-compact が無効なときだけ `context_window_size` に対する割合（changelog と docs）。2.1.346 では整数で来る（1M の model で 93,652 トークンのとき `23`。tmux で起動した Claude Code の statusline の入力を保存して確認した）。閾値そのものは入力に無い。1 行目は、バーと 1 つ目の % を auto-compact までの割合にし、括弧の分母に閾値を出し、続けて context window 全体に対する割合を出す（閾値が context window と同じなら出さない）。閾値は `used_percentage` とトークン数から逆算するが、整数に丸められているので割り算だけでは 400K が 407K のように揺れる。`compactWindow` は四捨五入と切り捨てのどちらでも成り立つ範囲を求め、その中で有効桁の最も少ない値を選ぶ。auto（1M の model で 400K）や `/autocompact 500k` のような切りのよい値なら当たるが、推定であることは変わらない。100% 以上では推定せず伏せる（閾値を超えて続く session で上流が 100 に止めるなら、逆算した分母がトークン数に付いて動くため。止めるかは未確認）
- `prompt_cache.last_miss_cause.causes` は Claude Code の型定義（mods の `PromptCacheMissCause`）にある閉じた集合で、`missCauseLabels` で短くして `miss2(tools+system)` のように出す。原因を特定できなかったミスでは null（手元の実データでもそうだった）
- `rate_limits.spend_limit` は Claude apps gateway 配下でのみ生成される。個人の Max 契約では来ないので、読むだけにして表示は成り行きに任せている
- `permission_mode` は JSON に含まれない。statusline の再実行トリガーではあるが値は渡らないため、表示はできない
- `remote.session_id` は公式ドキュメントに記載が無いが、remote session では実際に来る
- `worktree.*` は Claude Code の worktree セッション機能専用で、`gwc` 運用では来ない。ワークツリー名は `workspace.git_worktree` を使う

実装で踏みやすい落とし穴が 4 つある。

- **null をポインタで受ける。** `null` と有効なゼロ値を区別するため、`context_window.current_usage` はポインタで受ける。値型では `/compact` 直後の未取得を「0k・0%・緑バー」と誤表示してしまう
- **数値は `float64` で受ける。** `resets_at` を `int64` で受けていると、上流が小数付き数値を出した瞬間に decode 全体が失敗し、statusline が丸ごと消える
- **外部由来の文字列は制御文字を落とす。** `session_name` や PR タイトルに改行が 1 個混ざると幻の行が増え、ESC が混ざると色や OSC 8 の終端を乗っ取られる。`render.Sanitize` を必ず通す
- **各行に必ず残るセグメントを置く。** 行が空になると statusline の高さが変わり、fullscreen renderer では入力欄が上下に跳ねる。`render.Segment` の `Drop` が 0 のものは幅が足りなくても落とさない

そのほかの設計上の判断。

- 時刻はすべて絶対時刻で出しているので `refreshInterval` は設定していない。`resets_at` / `expires_at` の到達自体が再実行トリガーなので、イベント駆動だけで表示が古びない。ただし経過時間だけは入力のスナップショットなので、アイドル中は止まって見える
- OSC 8 ハイパーリンクの可否は環境変数だけで決める（stdout がパイプなので isatty が使えない）。`CC_STATUSLINE_HYPERLINKS` で明示的に上書きでき、`NO_COLOR` や `TERM=dumb` では出さない
- cc-statusline は無出力だと statusline が黙って消えて壊れたことに気づけないので、入力を読めないときはエラー行を出す
- `run_onchange_after_45-build-statusline.sh.tmpl` の `include` リストから漏れたファイルは、編集しても再ビルドされず古いバイナリが残る。エラーも警告も出ないので、`go/cmd/cc-statusline/buildscript_test.go` が網羅を検証している

subagent の行は、以前は `subagentStatusLine` のコマンド（`go/cmd/cc-subagent-statusline`）で描いていた。2.1.346 で起動時に `subagentStatusLine is deprecated in favor of mods` と出るようになったので、mods の `ui.render` の `AgentRow`（2.1.326 以降）で描く `claude-plugins/agent-row` に移した。なお changelog の 2.1.323 には「`subagentStatusLine` を削除した」とあるが、2.1.346 のバイナリには実行する処理が残っていて、警告も「将来動かなくなる」という書き方だった。

- 並びと色は以前のコマンドと同じ（モデル・effort・使用率のバー・名前・進捗）。名前は props の `type`（agent の種類。`general-purpose` など）を出す。以前のコマンドへの入力では `type` が `local_agent` で、agent の種類は `agentType` に別に入っていたので、行の名前は `local_agent` になっていた（2.1.346 で入力を保存して確認）。色と幅の扱いは `go/internal/colors` / `go/internal/render` を TypeScript に移したもの（`hooks/body.ts`）。本体の文字列（`body`）は SGR と OSC 8 だけ描かれ、行の端で切られる
- props の `effort` は agent の定義や呼び出しで決めたときだけ来て、session の値を使う subagent では来ない（実機でも来なかった。以前のコマンドへの入力でも `effort` は null だった）。そのときは `lastRequest.effort`（直近のリクエストが実際に送った effort）を出すので、最初のリクエストが返るまでは effort が付かない
- ターミナルの行だけ差し替える。デスクトップや VS Code の行は 1 行に詰めて描かれるので、既定の表示のままにしている
- 入れ子の行は連結線が 1 段 2 セル使うが、何段目かは props から分からないので 1 段分だけ引く。溢れた分は Claude Code が切る
- テストは `claude plugin test claude-plugins/agent-row`（CI の `Test Claude Code mods`）。`ui.render` の chain の下に置いたテストの hook で、mod が `next` に渡した `body` を受け取って確かめている。空の `CLAUDE_CONFIG_DIR`（未ログイン）でも通る
- 実際の描画は、目印を付けた複製を `--plugin-dir` で読み込ませた tmux の中の Claude Code 2.1.346 で、subagent の行が差し替わり、使用率と effort と進捗が更新されることを確かめた。marketplace からの導入は、空の `CLAUDE_CONFIG_DIR` で worktree を marketplace として add し、`claude plugin install` と `claude plugin list`（enabled）まで確かめた。marketplace から入れたものが描かれるところ、入れ子の行、ターミナル以外の surface は確かめていない
