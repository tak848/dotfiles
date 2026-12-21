---
paths:
  - "dot_zsh/functions/claudex.zsh"
  - "dot_zsh/functions/claudep.zsh"
  - "dot_zsh/functions/codexp.zsh"
  - "dot_zsh/functions/git-worktree.zsh"
  - "go/cmd/cc-model-router/**"
  - "dot_config/cli-proxy-api/**"
  - "dot_claude/agents/gpt-review.md"
  - "dot_codex/modify_config.toml"
  - "dot_claude/settings.jsonnet"
  - "dot_zshenv.tmpl"
---

# claudex（Claude Code を Codex のモデルで駆動する）

`dot_zsh/functions/claudex.zsh` が提供する `claudex` コマンドは、Claude Code のハーネス（ツールループ・サブエージェント・hooks・MCP）をそのままに、推論するモデルだけを GPT-6.1 Sol / GPT-6 Astra に差し替える。CLIProxyAPI（`router-for-me/CLIProxyAPI`、mise の `github:` backend で導入、バイナリ名は `cli-proxy-api`）が Anthropic Messages API 互換のプロキシとして `127.0.0.1:8317` に立ち、ChatGPT サブスクの OAuth 経由で Codex backend に転送する。設定は `dot_config/cli-proxy-api/config.yaml.tmpl`（`$XDG_CONFIG_HOME/cli-proxy-api/config.yaml`）。初回のみ `cli-proxy-api --config "$XDG_CONFIG_HOME/cli-proxy-api/config.yaml" --codex-login` が必要で、トークンとログは `$XDG_STATE_HOME/cli-proxy-api/` に置かれる。CLIProxyAPI は設定内で環境変数を展開しない（`~` のみ）ため、auth-dir は chezmoi apply 時の `XDG_STATE_HOME` をテンプレートで焼き込んでいる。`XDG_STATE_HOME` は `dot_zshenv.tmpl` で他の XDG 変数と同様に export している。

- 素の `claude` は従来通り Claude サブスク / Opus 5.6 で動く。`claudex` 使用中は Anthropic にリクエストが飛ばないため Claude の quota は減らず、代わりに ChatGPT 側の quota を消費する
- プロキシはマシン単位で 1 プロセス。worktree ごとには立たず、全 worktree・全セッションが 1 つを共有する（`claudex` が未起動時のみ自動起動する）。listen ポートは config.yaml の `port` が唯一の情報源で、`claudex` はそれを読む
- Anthropic は非 Claude モデルへの gateway ルーティングを公式サポートしていない。壊れても直らない前提で使う
- Claude 側の 4 スロット（fable / opus / sonnet / haiku）はそれぞれ `ANTHROPIC_DEFAULT_*_MODEL` で Codex モデルに向ける。GPT-6 世代だけで fable を `gpt-6-astra`、opus を `gpt-6.1-sol`、sonnet を `gpt-6.1-sol`、haiku を `gpt-6-luna` に割り当てる。primary（`--model`）は素の Claude の既定が Opus であるのに合わせて sol。sol は 2026-09-29 に出た `gpt-6.1-sol` で、Codex 0.159.1 の既定モデル。Codex のカタログ（`router-for-me/models` の `codex_client_models.json`）の priority 順は 6.1-sol(1) > astra(2) > 6-sol(3) > luna(4) > 5.6-sol(5) > 5.6-terra(8) > 5.6-luna(9) で 6.1-sol が astra より上に並ぶが、カタログの紹介文が "near-Astra performance at a lower cost" なので fable スロットは astra のままにしている。**GPT-6 世代に terra は無い**（terra は 5.6 のみ）ため sonnet スロットにも sol を当てており、`gpt-6-luna` ですら `gpt-5.6-terra` より上位に置かれているので世代を跨いで下げていない。subagent も、定義側で model を明示しているものはこのスロット経由で解決される。上書きは `CLAUDEX_MODEL` / `CLAUDEX_FABLE_MODEL` / `CLAUDEX_MID_MODEL` / `CLAUDEX_SMALL_MODEL`
- Claude Code は model ID のパターンで effort / thinking の対応を判定するため、`gpt-*` ではどちらも無効になる。`claudex` は各スロットの `ANTHROPIC_DEFAULT_*_MODEL_SUPPORTED_CAPABILITIES` で `effort,xhigh_effort,thinking,adaptive_thinking,interleaved_thinking` を宣言する。`adaptive_thinking` が無いと Claude Code は thinking を `budget_tokens` 付きで送り、CLIProxyAPI は budget から effort を逆算して `/effort` の値を無視する
- CLIProxyAPI はモデルカタログを起動時と 3 時間ごとに `router-for-me/models`（GitHub）から取り直すので、Codex に新モデルが出てもバイナリ更新を待たずに使える
- 認証状態は `/v1/models` に `gpt-*` が出るかで判定する。CLIProxyAPI は認証済みプロバイダのモデルしか一覧に出さないので、空なら未認証かトークン失効。ログイン後は auth-dir の file watcher が拾うのでプロキシの再起動は要らない
- `claudexf` は 4 スロットとも `<model>-fast`（config.yaml の `oauth-model-alias` で `fork: true` の別名。既定のスロットは 3 モデルなので `gpt-6-astra-fast` / `gpt-6.1-sol-fast` / `gpt-6-luna-fast` の 3 本）に向け、CLIProxyAPI の `payload.override`（`gpt-*-fast` に `service_tier: priority`）で Codex の priority tier に送る。Claude Code の fast mode（`fastMode: true`）は使わない。fast mode は Opus 専用で、`gpt-*` の primary では `speed` が付かない（Codex の代わりに立てた捕捉サーバーで確認）。別名方式で上流 payload に `"service_tier":"priority"` が入ることは CLIProxyAPI の `request-log` で確認済み（素の名前では null）。`payload.override` の `name` はクライアント指定名と解決後の上流名の両方に照合されるので、別名側のパターンで書いてある
- `claudex` は `CLAUDE_CODE_MAX_CONTEXT_TOKENS` で Codex モデルの実 context 長（872K）を宣言する。値の根拠は ChatGPT アカウントに配られる Codex の live カタログの `max_context_window` で、`codex debug models` で確認できる。カタログは過去に 272K ↔ 372K と揺れているため、巻き戻ったら `CLAUDEX_CONTEXT_TOKENS` で下げる
- tool search は既定どおり有効にしている（`ENABLE_TOOL_SEARCH` を設定しない）。2.1.304 で gateway の先でも既定で有効になり（changelog）、`gpt-*` のような認識できない model ID でも有効になる（2.1.314 を捕捉サーバーに向けて確認。MCP ツールや WebFetch などは最初の `tools` に載らず `DeferredToolPlaceholder` と `ToolSearch` が載る）。読み込んだツールは次のリクエストから `tools[]` に定義ごと `defer_loading: true` 付きで載り、CLIProxyAPI（v8.0.47 の `internal/translator/codex/claude/codex_claude_request.go`）が `defer_loading` を消して普通の function として Codex に渡す。`tool_reference` だけの `tool_result` は JSON 文字列のまま `function_call_output` になる。CLIProxyAPI は拒否せずに変換するので、2.1.314 の「gateway が拒否したら tool search なしで送り直す」は働かない。ツールを読み込むたびに `tools[]` の途中が変わるので Codex のプロンプトキャッシュはそのたびに外れうる。問題が出たら `ENABLE_TOOL_SEARCH=false` を付ける
- `CLAUDE_CODE_AUTO_COMPACT_WINDOW` は設定しておらず（`dot_zshenv.tmpl` でコメントアウト）、閾値は `settings.jsonnet` の `autoCompactWindow`（1M）で決まる。値は各モデルの context window で頭打ちになるので、素の Claude（Opus 5.6[1m]）では約 967K、`claudex` では `CLAUDE_CODE_MAX_CONTEXT_TOKENS` の 872K で compaction が走る（2.1.334 からの 1M モデルの既定は 400K 付近なので、settings で上書きしている）。環境変数は settings より優先されるので、コメントを外すと両方の閾値がその値になる

これは既に有効化されている `codex@openai-codex` プラグイン（Claude Code から Codex CLI に作業を委譲する）とは別物で、両立する。

# claudep（1 セッションで Claude と Codex のモデルを混ぜる）

`dot_zsh/functions/claudep.zsh` が提供する `claudep` コマンドは、Claude Code を素の Claude（サブスクの OAuth、既定モデルのまま）で起動しつつ、`gpt-*` を名乗るリクエストだけを Codex に流す。`claudex` がセッション全体のモデルを差し替えるのに対し、こちらは `model: gpt-6-astra` のような frontmatter を持つ subagent を Claude のセッションの中から呼ぶためのもので、そういう agent は `claudep`（または `claudex`）の下でしか動かない。素の `claude` では Anthropic にそのモデル名を弾かれる。

```
claude ─→ cc-model-router（127.0.0.1:8318、go/cmd/cc-model-router）
            ├─ claude-* / model 無し → api.anthropic.com（ヘッダ・本文とも素通し）
            └─ gpt-*                 → cli-proxy-api（127.0.0.1:8317）→ Codex
```

- Claude Code は `ANTHROPIC_BASE_URL` だけ設定して `ANTHROPIC_AUTH_TOKEN` / `ANTHROPIC_API_KEY` / `apiKeyHelper` を設定しなければ、gateway 越しでも claude.ai のログインを認証に使い続ける（公式ドキュメント llm-gateway "Subscriptions and gateways"）。条件は gateway が `Authorization` と `anthropic-beta`（OAuth の capability）をそのまま転送することで、router は Claude 向けの経路で Host 以外を一切触らない。`httputil.ReverseProxy` の `Director` ではなく `Rewrite` を使っているのは、`Director` が `X-Forwarded-For` を勝手に足すため
- Codex 向けの経路では `Authorization` / `x-api-key` を落としてダミーの Bearer に差し替える。Claude サブスクのトークンが CLIProxyAPI（とそのログ）に渡らないようにするため。router 自身のログも method / path / model / 転送先 / status / 所要時間しか出さず、ヘッダや本文は決して出さない
- 振り分けは本文 JSON のトップレベル `model` の前方一致（既定 `gpt-`、大文字小文字を区別しない）だけ。本文が無い・JSON でない・`model` が無いリクエスト（`HEAD /api/hello`、`GET /v1/models` 等）は Anthropic に流す。`/v1/messages/count_tokens` も同じ規則で振り分ける（CLIProxyAPI が `gpt-*` で 200 と本文長に応じた `input_tokens` を返すことは curl で確認済み。Claude Code が実際にこのパスを叩くかは観測していない）
- router・cli-proxy-api ともマシン単位で 1 プロセス、未起動時だけ `claudep` が自動起動する（`claudex` と同じ mkdir ロック）。起動済みの router は `/healthz` の `codex=` が今の CLIProxyAPI のポートと一致することを確認してから使う。バイナリ更新（`chezmoi update`）は検出できないので、その後は `pkill -x cc-model-router` で入れ替える。router のログは `$XDG_STATE_HOME/cc-model-router/router.log`。バイナリは `run_onchange_after_45-build-statusline.sh.tmpl` が `~/.claude/bin/cc-model-router` に置く
- `claudex` が付ける `ANTHROPIC_DEFAULT_*_MODEL` / `CLAUDE_CODE_SUBAGENT_MODEL` 等は「primary が gpt-*」前提の調整なので `claudep` は付けない。付けるのは `ANTHROPIC_CUSTOM_MODEL_OPTION=gpt-6-astra`（`/model` の候補に 1 件足す）とその `_SUPPORTED_CAPABILITIES`、`CLAUDE_CODE_MAX_CONTEXT_TOKENS=872000` だけ。後者は Claude Code が認識できる ID（`claude-opus-5-6` など）には `DISABLE_COMPACT` を併用しない限り効かず、認識できない ID（`gpt-*` と、2.1.324 からは `claude-sonnet-latest` のような未認識の `claude-*`）にだけ効く（model-config "Which IDs CLAUDE_CODE_MAX_CONTEXT_TOKENS applies to"）ので、Claude 側の context 判定は変わらない
- `claudex` / `claudexf` / `claudep` / `claudeap` / `claudeapf` は `CLAUDE_CODE_RESUME_HINT_COMMAND`（2.1.323+）に自分の名前を入れ、終了時の案内を `claudex --resume <id>` などにする。素の `claude` で再開すると proxy や router を通らず、gpt-* が動かないため。この変数は settings の `env` に書いても無視される（env-vars）ので、起動時の環境変数で渡す。claudeap / claudeapf は名前を `_CLAUDEP_RESUME_NAME` で claudep に渡す
- 実機で確認済み: `claudep -p` の Claude 経路がサブスクの OAuth で通ること、`--model gpt-6-astra` が Codex に届くこと、primary が Claude のセッションから `model: gpt-6-astra` の subagent（`--agents` で定義）を起動すると Claude Code が frontmatter の model ID をそのまま送り、router が Codex に振り分けて応答が返ること
- subagent の effort / thinking は `ANTHROPIC_CUSTOM_MODEL_OPTION_SUPPORTED_CAPABILITIES` に関係なく送られる（Codex の代わりに立てた捕捉サーバーで観測。変数の有無にかかわらず `thinking: {type: adaptive}` と `output_config.effort` が付き、frontmatter の `effort:` がそのまま `output_config.effort` になる。無指定なら settings の `modelSettings[<model ID>]`、それも無ければ `effortLevel`）。`modelSettings` のキーには `gpt-6-astra` のような未認識 ID も書けて primary / subagent の両方に効くが、未認識 ID には alias 展開が無いので `gpt-6-astra-fast` は別エントリになる（いずれも捕捉サーバーで確認済み）。subagent は main の thinking 設定を継承する仕様（sub-agents "Choose a model"）で、model ID のパターン判定は通らないらしい。この変数が効くのは `/model gpt-6-astra` で primary を切り替えたときだけ

# gpt-review（GPT-6 Astra で動くレビュー専用 subagent）

`dot_claude/agents/gpt-review.md`。`model: gpt-6-astra` の frontmatter を持つので `claudep` / `claudex` の下でしか動かない（素の `claude` では Anthropic に弾かれる）。Claude Code のネイティブな subagent として Read / Grep / Glob / Bash / WebFetch / WebSearch などを自分で使ってレビューする。修正はしない。

- 修正後の再レビューは Claude Code の subagent resume を使い、同じ agent に `SendMessage` で修正内容を送る（会話が残るので前回指摘と突き合わせられる）。確証バイアスを避ける最終確認は、前回の指摘を渡さずに新しいインスタンスを起動する
- effort は frontmatter に書かず、`settings.jsonnet` の `modelSettings['gpt-6-astra']`（high）に従う。frontmatter の `effort:` は modelSettings より優先されるので、agent 側で固定したいときだけ書く。Codex の reasoning.effort は low / medium / high / xhigh / max / ultra（astra のカタログ `supported_reasoning_levels`。sol も同じで、luna だけ ultra が無い）
- `tools` は読み取り系に絞っているが Bash は含める（テスト・lint・`git diff` を根拠にさせるため）。ファイルを変える操作は本文で禁止している
- 出力形式（結論 / 重要度付きの指摘 / 問題なしと判断した点 / 参照ファイル / 未確認事項）は本文で固定し、呼び出し元が全文を読む前提
- Claude への通信は素の `claude` と同じなので Claude の quota を消費する。`gpt-*` の分だけ ChatGPT 側の quota。上書きは `CLAUDEP_GPT_MODEL` / `CLAUDEP_CONTEXT_TOKENS` / `CLAUDEP_ROUTER_PORT`
- `gwc` の `--cc` / `--ccp` / `--ccf` / `--cco` / `--ccs` は `claude` ではなく `claudep` を起動する（`--model` はそのまま渡る）。claudep は素の claude に gpt-* の subagent を足すだけで Claude 側の挙動は変わらないため。Codex 未認証のマシンでは claudep がエラーで止まる。`--ccap` は `claudeap`。`--ccco` は従来通り素の `claude`。`--` 以降の引数は起動するエージェントにそのまま渡る（`--model` の後、プロンプトの前に置く。`--ccco` では claude と codexp の両方に渡る）
- `claudeap` は claudep の fable スロットだけを GPT-6 Astra に向けた版。`ANTHROPIC_DEFAULT_FABLE_MODEL=gpt-6-astra` と `--model fable` で起動し、opus / sonnet / haiku のスロットは触らない。`--model fable` を明示するのは、`ANTHROPIC_DEFAULT_FABLE_MODEL` が効くのが `fable` エイリアスだけで、settings.json の `model` に入っている `claude-fable-5-2[1m]` のような full ID には効かないため。`"$@"` より前に置いてあるので、呼び出し側の `--model opus` が勝つ。実機で確認済み: primary が `gpt-6-astra` になる、`claudeap --model opus` は Claude の opus エイリアスに解決される（確認時は `claude-opus-5`。2.1.354 で `claude-opus-5-6` が既定の Opus になったので現在はそちらになるはずだが未再確認）、`model: sonnet` の subagent は `claude-sonnet-5`（確認時。2.1.354 で `claude-sonnet-5-6` が既定の Sonnet になったので現在はそちらになるはずだが未再確認）、`model: fable` の subagent は `gpt-6-astra` に振り分けられる。上書きは `CLAUDEP_FABLE_MODEL`
- `claudeapf` は claudeap の fable スロットを `gpt-6-astra-fast`（Codex の priority tier。claudexf と同じ別名方式）に向けた版。`gwc --ccapf` から起動できる。Claude 側は通常速度のまま。実機で `gpt-6-astra-fast` として router を通り、CLIProxyAPI の request-log で上流に `service_tier: priority` が付くことを確認済み

# codexp（Codex を profile 付きで起動する）

`dot_zsh/functions/codexp.zsh` が提供する `codexp` コマンドは、環境変数 `CODEX_PROFILE` を読んで `codex --profile <name>` に変換する薄いラッパー。Codex CLI の `--profile` は `$CODEX_HOME/<name>.config.toml` を base config の上にレイヤーする仕組みだが、Codex 自身には profile を選ぶ環境変数が無いため、repo ごとの切り替えをこの関数で補う。`CODEX_PROFILE` 未設定なら素の `codex` と完全に同じ挙動になる。

- `--profile` が使えるのは runtime サブコマンド（サブコマンド無し / `exec` / `review` / `resume` / `archive` / `delete` / `unarchive` / `fork` / `mcp` / `sandbox` / `debug prompt-input`）だけで、`login` や `doctor` に付けると Codex はエラーで即終了する。そのため非対応サブコマンドを denylist で除外している
- Codex は存在しない profile 名を黙って無視するため、`codexp` 側で profile ファイルの存在を確認して警告を出す
- profile 定義ファイル（`$CODEX_HOME/<name>.config.toml`）は chezmoi 管理外。`dot_codex/modify_config.toml` に残る legacy な `[profiles.*]`（現在は `fast` と `xhigh` の 2 つ。どちらも `gpt-6.1-sol`）と同名の profile 名を指定すると Codex がエラーになるため、名前を衝突させないこと。`gpt-5.3-codex` を指していた `codex` / `codex-fast` / `codex-xhigh` は、このモデルが live カタログ（`codex debug models`）から消えたため削除した
- `gwc` の `--co` / `--ccco` は `codex` ではなく `codexp` を起動する
