# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Project Overview

Chezmoi で管理している個人用 dotfiles リポジトリ。macOS/Linux 対応。

**重要: このリポジトリの remote main が single source of truth。** ターゲットマシンでは `chezmoi update` でリモートから pull & apply する運用のみ。ローカルの chezmoi source directory とこのリポジトリは直接リンクしていないため、このリポジトリ内で `chezmoi cat` / `chezmoi diff` / `chezmoi apply` 等を実行しても意味がない。

## Commands

```bash
# mise ツールをインストール
mise install
```

## Taskfile（自動生成ファイル管理）

自動生成ファイル（mise.lock, mise bootstrap）を統一的に管理するための Task ランナー。
jsonnet からの JSON 生成は `chezmoi apply` 時に run_onchange スクリプトで実行される。

### 基本コマンド

```bash
# 全ての自動生成を実行（lockfiles + checksums + bootstrap）
task

# lockfiles/checksums/bootstrap のみ更新
task lock

# 個別タスク
task mise:lock      # mise lockfile のみ
task mise:bootstrap # bootstrap のみ

# CI用: 生成後に diff チェック（mise.lock, JSON 除外）
task check
```

### 設計方針

| 項目 | 説明 |
|------|------|
| `root: true` | サブディレクトリからも task コマンドを実行可能 |
| `method: checksum` | ファイル内容が変わった時のみ再実行（キャッシュ） |
| `-p PLATFORMS` | mise lock で全プラットフォームを明示的に指定 |

### mise.lock の既知の問題

mise.lock は実行環境（macOS/Linux）によって結果が異なる[既知の問題](https://github.com/jdx/mise/discussions/6942)がある。そのため：

- **CI の diff チェックからは除外**（`task check` は mise.lock を検証しない）
- **mise.lock の更新は GitHub Actions ワークフロー（`lockfiles-and-checksums.yaml`）に任せる**

### 配布先の mise install と lock の鮮度

- 配布先の `run_onchange_after_10` は `mise install --locked` で入れる。lock の URL と checksum だけを使い、lock を書き換えない。素の `mise install` は、lock が今の mise の形式でなければ全ツール・全プラットフォーム分を作り直す（mise 2026.12.6 で `mise install conda:rsync` だけでも 424 件を lock し直すことを隔離環境で確認した）。mise 2026.12.6 では conda の lock の形式（`conda-packages` のキーに channel ごとの hash が付く）が変わり、Linux の配布先が macOS 向けの conda の依存を解けずに exit 1 になって、chezmoi apply が 10 で止まった（40 の `settings.json` が作られない）。lazy の install（shim からの初回の実行）は、形式の古い lock でも作り直さなかった。config の `locked = false` は対話で使う `mise use` 等のためにそのままにする
- conda backend のツールの macOS 向けの依存を macOS 以外で解くと、mise が使う rattler は `__osx`（macOS の版）を 13.0 と仮定する（rattler の `default_mac_os_version`。既定ブランチのソースで確認し、mise 2026.12.6 が使う rattler_virtual_packages 8.1.8 の版では未確認）。conda-forge の今のパッケージは `__osx` が 13 以下だと rsync / mysql-client が解けず、14 以上で解ける（`CONDA_OVERRIDE_OSX` を変えて確認。どのパッケージが下限を上げたかは特定していない）。mise 2026.11.12 でも lock の無い状態からは同じく解けず、既存のエントリを使い回していただけだった。`lockfiles-and-checksums.yaml` と `ci.yaml` は `CONDA_OVERRIDE_OSX`（今は 26.0。この lock から入れる一番古い macOS 以下にする）を渡す。Mac の上で lock するときは実機の版が使われる
- CI の `Verify mise lockfiles are up to date`（Ubuntu のみ）は、root と `dot_config/mise` で `mise lock --dry-run` を実行し、変わるエントリが 0 件でなければ失敗する。Setup mise は `--locked` で入れるので、形式の古い lock でも通る。`lockfiles-and-checksums.yaml` の失敗も、後から bot（mise-bootstrap 等）が commit すると先頭の commit には残らない。#1094 ではこの 2 つが重なり、lock の作り直しが失敗したまま merge された。dry-run は既存のエントリを解き直さない（作り直した lock に `CONDA_OVERRIDE_OSX=13.0` で dry-run しても 0 件だった）ので、conda-forge に新しい build が出ても結果は変わらない

### mise.lock の sidecar（lockfile revision 2 以降）

mise 2026.9.7 で入った lockfile revision 2 以降、npm ツール（embedded aube）と pipx / pypi ツール（uv）の推移的依存を lockfile 横の `<置き場>/<backend-tool>/<version>/` に sidecar として書く。現在の lockfile は version 3。`mise.lock` にはそのパスと digest だけが入り、sidecar が無いと `mise install` は失敗する。ワークフローもタスクも既存の lockfile を残して `mise lock` し、変更のない依存グラフを再利用する。全削除して作り直すと `uv.lock` の `exclude-newer` が実行時刻に変わり、digest も変わって無関係な Renovate PR 間で競合する。full `mise lock` は削除済みツールと旧バージョンを自動で整理するので、事前削除は不要。

- 置き場は mise が lockfile のパスから決める（mise の `src/lockfile/graph.rs` の `sidecar_root`）。lockfile のディレクトリが `mise` でその親が `.config` なら `<dir>/locks/`、それ以外は `<dir>/.mise/locks/`。root の `mise.lock` は `.mise/locks/`。配布先の `~/.config/mise/mise.lock` は `~/.config/mise/locks/` だが、repo の `dot_config/mise/mise.lock` は親が `dot_config` なので `.mise/locks/` になる
- mise は lockfile の保存時、置き場の外にある sidecar を置き場へ写してパスを書き換える（読み込み時には拒否しない）。repo の置き場のまま配ると、配布先の `mise install` が保存のたびに `locks/` へ写して `~/.config/mise/mise.lock` を書き換え、`chezmoi update` が `has changed since chezmoi last wrote it?` を出す。そのため `dot_config/mise` は lock の直後に `.github/scripts/relocate-mise-sidecars.sh` で sidecar を `dot_config/mise/locks/` に移し、mise.lock のパスを `locks/...` に書き換える（digest は sidecar の中身から計算されるので変わらない）。`locks` は `.` 始まりでないので chezmoi がそのまま `~/.config/mise/locks/` に配布する。スクリプトは置換漏れ（mise.lock の書式が変わった場合）と参照先の欠けを検出して失敗する
- 以前（#958）は `dot_config/mise/.mise` を `dot_mise` への symlink にして `~/.config/mise/.mise/locks/` に配布していた。この古い置き場は `.chezmoiremove` で消している
- 配布先で古いバージョンの sidecar ディレクトリは消えない。chezmoi はソースから消えたファイルを配布先から消さず、mise も merge モード（既定）の保存では参照されなくなった sidecar を消さない。mise.lock が参照するパスしか読まないので実害は無い
- ワークフローは sidecar ディレクトリも `FILES` に入れて commit する（`commit-via-graphql.sh` はディレクトリ配下の追加・削除を拾う）
- pipx の依存グラフは uv で解決するので、ワークフローは `mise lock` の前に uv を入れる。config の `python` も入れる。mise 2026.10.21 からの `mise lock` は、解決した依存グラフが `uv sync --frozen --no-build --dry-run` で入るかを試し（jdx/mise#15031）、mise の `python` が入っていなければ PATH 上の `python`（ubuntu-26.04 のランナーでは 3.14）で試す。後述の pyyaml 6.0.2 に cp314 の wheel が無いので試しに失敗し、mise は警告だけ出して依存グラフの無いエントリを書く。ワークフローは成功し、CI の `mise install` が `has no uv dependency graph; run mise lock` で落ちる（#1044 で起きた）。既存の依存グラフは再利用されるので、表に出るのは snowflake-cli の版が変わったときだけ
- 依存グラフの install（`uv sync --frozen --no-python-downloads --python <パス>`）で使う Python は、mise の config の `python`、無ければ PATH 上の `python` に固定される（mise の `src/backend/pipx/lock.rs` の `bind_uv_python`）。`install_env` の `UV_PYTHON_PREFERENCE` では変えられず、放っておくと Homebrew 等の素の python を拾う。そのため `dot_config/mise/config.toml` に `python`（3.13。snowflake-cli が固定している `pyyaml==6.0.2` に cp314 の wheel が無いため。Renovate も `allowedVersions: "<3.14"` で留めている）を置いている
- その python は `[settings]` の `shims.exclude` で python 系のコマンド名を全部外し、shims だけを PATH に入れるシェル（`.zprofile` の `--shims`）からは見えないようにしている。対話シェルの `mise activate` は bin ディレクトリを丸ごと PATH に足すので、対話シェルと、それを引き継ぐ Claude Code の Bash では見える。名前は完全一致なので、バージョン付きの名前も並べる。漏れは CI の `Verify python is not exposed via shims` が python の bin と shims を突き合わせて検出する
- sidecar の `package.json` / `pyproject.toml` / `uv.lock` は Renovate の `ignorePaths` で除外している。通常の `mise lock` は既存の依存グラフを再利用し、ツールのバージョンやオプションが変わったときだけ再解決する。同じバージョンのまま推移的依存を更新するときは、対象を指定して `mise lock --bump pipx:snowflake-cli` などを実行し、`dot_config/mise` では続けて sidecar の移設スクリプトを実行する

## Architecture

### ツール管理の構成

```
Homebrew
  └─ 基本パッケージ

~/.local/bin/mise (bootstrap スクリプト)
  └─ mise (統合ツール管理)
       ├─ ランタイム管理: go, node, pnpm (core backend)
       ├─ CLI ツール管理: fzf, ripgrep, starship, etc. (aqua backend)
       ├─ 独自ホスティング配布のツール: grok, opencode v2, 1Password CLI (http backend)
       ├─ Python 製 CLI: snowflake-cli (pipx backend / 内部で uv。Python は mise の python 3.13、shims からは除外)
       ├─ conda-forge のビルドを使う CLI: rsync, mysql-client (conda backend)
       ├─ npm グローバルパッケージ
       └─ aqua CLI (github backend。repo ごとの aqua.yaml 用)
```

- **mise** (`dot_config/mise/`, `dot_local/bin/executable_mise`): ランタイム、CLI ツール、npm パッケージの統合管理。bootstrap 方式でインストール
- **aqua**: グローバルのツールには使わない。仕事の repo などにある repo ごとの aqua.yaml のために、aqua CLI を mise で入れ、`AQUA_ROOT_DIR` と aqua の bin を PATH に置いている（zsh は `.zshenv`、bash のログインシェルと run_ スクリプトは `path-setup.tmpl`）。aqua の bin には過去に aqua で入れたツールの aqua-proxy が残り、定義する aqua.yaml が無い場所では落ちるので、どちらも mise の shims を aqua の bin より前に置く。`.zshenv` は入れ子のシェル（`zsh -c` 等）で親の並びを崩さないよう、PATH にまだ無いときだけ足す。以前はグローバルの aqua.yaml（`dot_config/aquaproj-aqua/`）で aws-cli / 1password/cli / zoxide を入れていた。当時は mise lock でこれらの checksum が取れなかったが、今は zoxide は mise lock で取れ、aws-cli と 1Password CLI は `fill-lockfile-checksums.sh` が埋めるので、mise に移した。配布先に残るグローバルの設定は `.chezmoiremove` で消す

### mise の lazy tools（初回の実行で入れる）

`dot_config/mise/config.toml` のツールの多くは `lazy = true` にしてあり、`mise install` では入らず、そのコマンドを初めて実行したときに入る（aqua の `aqua i -l` に当たる。mise 2026.9.0 で入った機能。公式 docs の dev-tools/shims "Lazy tools"）。`chezmoi update` で Renovate の更新がまとめて来ても、使っていないツールはダウンロードしない。

- 明示 backend（`aqua:` / `github:` / `npm:` / `go:` / `pipx:` / `http:`）では mise の registry にある bin 名を使えない（mise の `src/args/backend_arg.rs` の `registry_tool` が明示 backend に `None` を返す）ので、初回の実行で入れるきっかけにするコマンド名を `lazy_bins` に書く。`lazy_bins` に無いコマンドを実行しても入らない。`lazy_bins` の無い宣言を mise は警告だけで飛ばし、apply は成功する
- CI の `Verify lazy tool shims` が、`mise reshim` の警告（`lazy_bins` の書き忘れ）と、実行ファイルに解決できない shim（`lazy_bins` の名前の誤り）を検出する。CI の `mise install` は `--include-lazy` で全部入れ、Renovate の更新でも全ツールが両 OS で入ることを確かめている。`zsh-startup.yaml` は `ci.yaml` と同じ `cache_key` を使うので、`--include-lazy` を揃えている
- lazy にしないものと理由は config.toml の lazy tools の節に書いてある。要点は「chezmoi の apply で呼ぶもの」「シェルの起動で呼ぶもの」「ほかのプログラムが裏で呼ぶもの（hook・git の credential helper・起動を短時間しか待たないもの）」「ほかのツールの実行や install に使うランタイム」の 4 つ。新しいツールは、どれにも当たらなければ lazy にする
- 初回の実行は mise の shim を経由する。`auto_install = false`（`not_found_auto_install` も false になる）でも lazy の install は動く（mise の `src/cli/shim.rs`。隔離環境で確認した）
- 対話シェルの PATH も変わる。lazy の宣言が 1 つでもあると、`mise activate` は shims ディレクトリを PATH に残す（mise の `src/cli/hook_env.rs` の `retain_shims`）。位置は mise が入れたツールの bin の後ろ、Homebrew やシステムの前。lazy の宣言が無かったころは、`auto_install = false` のため対話シェルの PATH に shims ディレクトリは無かった。shim がツールに解決できないとき（lazy の install の失敗、config に無いツールの古い shim）は `not_found_system_fallback`（既定 true）で PATH の後ろにある同名のコマンドが黙って使われる
- `mise install` は lazy のツールを入れないが、lazy の宣言から shim は作る。`run_onchange_after_10` は公式 docs の「config を手で書き換えたら `mise reshim`」に従い、続けて `mise reshim` も実行する
- `mise lock` は lazy のツールも lock する。初回の実行での install は、すべてのツールが入った lockfile を書き換えない。pipx の snowflake-cli と npm のツールも、初回の実行での install で mise の python / node を使う（いずれも隔離環境で確認した）
- Renovate がバージョンを上げると、新しいバージョンは次に実行したときに入る。古いバージョンが残るのは以前と同じ
- mise 2026.10.21 より前の `mise doctor` は、入っていない lazy のツールを問題として出す

### AI が作る worktree と起動時の permission mode

以前は AI による worktree の作成を全部 deny していた（`Bash(git worktree*)` #550、`Agent(isolation:worktree)` #835、`EnterWorktree` #836）。理由は「worktree の持ち主は gwc（Linear issue と 1:1）」「AI が切った worktree には環境（ローカルファイル・依存）が無い」で、どれも人のタスクの単位を守る話だった。個人の開発は gwc 前提ではなくなり、より AI に任せる方向になったので、subagent の並行・試作（`isolation: worktree`）や `EnterWorktree` を使えるようにした。worktree をどう使うか・どこまで丁寧に進めるかはリポジトリによるので、必要なリポジトリはその CLAUDE.md や設定で決める。

- AI が worktree を作るのは `EnterWorktree` と subagent の `isolation: worktree` だけ。Claude Code が git で作る worktree（`<repo>/.claude/worktrees/<name>`、ブランチ `worktree-<name>`）には `.worktreeinclude`（gitignore されたファイルのコピー、リポジトリごとに置く）と後片付けが効く。変更の無い subagent の worktree は終了時に消え、`claude -w` / `EnterWorktree` のセッションは抜けるときに消すか聞かれる。Bash の `git worktree add` で作ったものには効かないので、`git worktree add` / `remove` / `move` / `prune` は deny のまま（`remove` などはユーザーが作った worktree を守るため）。`git worktree list` は通す
- `worktree.baseRef: 'head'`（`settings.jsonnet`）。既定の `fresh` は `origin/<既定ブランチ>` から切るので、feature ブランチで進めた commit が subagent に渡らない。未 commit の変更はどちらでも渡らない
- `cleanupPeriodDays: 3650` が定期 sweep の期限も兼ねるので、変更を持って残った worktree は実質ずっと残る。`gwr` は `git worktree list` を見るので `.claude/worktrees/` の下も消せるが、ブランチ `worktree-<name>` は残るので完全に掃除するならブランチも消す
- `WorktreeCreate` hook は使わない。作成を丸ごと置き換えるので、`.worktreeinclude` が効かなくなり、subagent の worktree が終了時に消されず、sweep の対象からも外れ、ブランチも残る（公式 docs hooks の WorktreeCreate / WorktreeRemove）。兄弟に並べたい・準備まで自動にしたいリポジトリが出たら、そのリポジトリの設定で opt-in する
- ccgate の `Sibling Checkout Access` は、`repo_root`（今いる worktree）配下を対象外にしてある。`.claude/worktrees/<name>` は本体の中にあり、ccgate の `primary_checkout_root` は本体を指すので、書き分けないと自分の worktree まで deny に読める
- `.claude/worktrees/` は `dot_config/git/ignore` で全リポジトリで ignore している
- 起動時の permission mode は `acceptEdits`（`defaultMode` を消すと 2.1.284 からの既定の auto mode に倒れるので明示している）。計画が要るときは `/plan` か Shift+Tab で入る。丁寧に計画させたいリポジトリは、そのリポジトリの `.claude/settings.local.json`（または `.claude/settings.json`）で `permissions.defaultMode` を `plan` にする（Local / Project は User より優先される）。gwc からは `-- --permission-mode plan` でも渡せる

### claudex（Claude Code を Codex のモデルで駆動する）

`dot_zsh/functions/claudex.zsh` が提供する `claudex` コマンドは、Claude Code のハーネス（ツールループ・サブエージェント・hooks・MCP）をそのままに、推論するモデルだけを GPT-6.1 Sol / GPT-6 Astra に差し替える。CLIProxyAPI（`router-for-me/CLIProxyAPI`、mise の `github:` backend で導入、バイナリ名は `cli-proxy-api`）が Anthropic Messages API 互換のプロキシとして `127.0.0.1:8317` に立ち、ChatGPT サブスクの OAuth 経由で Codex backend に転送する。設定は `dot_config/cli-proxy-api/config.yaml.tmpl`（`$XDG_CONFIG_HOME/cli-proxy-api/config.yaml`）。初回のみ `cli-proxy-api --config "$XDG_CONFIG_HOME/cli-proxy-api/config.yaml" --codex-login` が必要で、トークンとログは `$XDG_STATE_HOME/cli-proxy-api/` に置かれる。CLIProxyAPI は設定内で環境変数を展開しない（`~` のみ）ため、auth-dir は chezmoi apply 時の `XDG_STATE_HOME` をテンプレートで焼き込んでいる。`XDG_STATE_HOME` は `dot_zshenv.tmpl` で他の XDG 変数と同様に export している。

- 素の `claude` は従来通り Claude サブスク / Opus 5.5 で動く。`claudex` 使用中は Anthropic にリクエストが飛ばないため Claude の quota は減らず、代わりに ChatGPT 側の quota を消費する
- プロキシはマシン単位で 1 プロセス。worktree ごとには立たず、全 worktree・全セッションが 1 つを共有する（`claudex` が未起動時のみ自動起動する）。listen ポートは config.yaml の `port` が唯一の情報源で、`claudex` はそれを読む
- Anthropic は非 Claude モデルへの gateway ルーティングを公式サポートしていない。壊れても直らない前提で使う
- Claude 側の 4 スロット（fable / opus / sonnet / haiku）はそれぞれ `ANTHROPIC_DEFAULT_*_MODEL` で Codex モデルに向ける。GPT-6 世代だけで fable を `gpt-6-astra`、opus を `gpt-6.1-sol`、sonnet を `gpt-6.1-sol`、haiku を `gpt-6-luna` に割り当てる。primary（`--model`）は素の Claude の既定が Opus であるのに合わせて sol。sol は 2026-09-29 に出た `gpt-6.1-sol` で、Codex 0.159.1 の既定モデル。Codex のカタログ（`router-for-me/models` の `codex_client_models.json`）の priority 順は 6.1-sol(1) > astra(2) > 6-sol(3) > luna(4) > 5.6-sol(5) > 5.6-terra(8) > 5.6-luna(9) で 6.1-sol が astra より上に並ぶが、カタログの紹介文が "near-Astra performance at a lower cost" なので fable スロットは astra のままにしている。**GPT-6 世代に terra は無い**（terra は 5.6 のみ）ため sonnet スロットにも sol を当てており、`gpt-6-luna` ですら `gpt-5.6-terra` より上位に置かれているので世代を跨いで下げていない。subagent も、定義側で model を明示しているものはこのスロット経由で解決される。上書きは `CLAUDEX_MODEL` / `CLAUDEX_FABLE_MODEL` / `CLAUDEX_MID_MODEL` / `CLAUDEX_SMALL_MODEL`
- Claude Code は model ID のパターンで effort / thinking の対応を判定するため、`gpt-*` ではどちらも無効になる。`claudex` は各スロットの `ANTHROPIC_DEFAULT_*_MODEL_SUPPORTED_CAPABILITIES` で `effort,xhigh_effort,thinking,adaptive_thinking,interleaved_thinking` を宣言する。`adaptive_thinking` が無いと Claude Code は thinking を `budget_tokens` 付きで送り、CLIProxyAPI は budget から effort を逆算して `/effort` の値を無視する
- CLIProxyAPI はモデルカタログを起動時と 3 時間ごとに `router-for-me/models`（GitHub）から取り直すので、Codex に新モデルが出てもバイナリ更新を待たずに使える。以前使っていた raine/claude-code-proxy はバイナリ内の allowlist でモデルを弾く方式で、`gpt-6-astra` が使えるようになるまでリリースを待つ必要があったため乗り換えた（#807 の選定理由だった effort マッピングと thinking ブロック変換は CLIProxyAPI 側にも入った）
- 認証状態は `/v1/models` に `gpt-*` が出るかで判定する。CLIProxyAPI は認証済みプロバイダのモデルしか一覧に出さないので、空なら未認証かトークン失効。ログイン後は auth-dir の file watcher が拾うのでプロキシの再起動は要らない
- `claudexf` は 4 スロットとも `<model>-fast`（config.yaml の `oauth-model-alias` で `fork: true` の別名。既定のスロットは 3 モデルなので `gpt-6-astra-fast` / `gpt-6.1-sol-fast` / `gpt-6-luna-fast` の 3 本）に向け、CLIProxyAPI の `payload.override`（`gpt-*-fast` に `service_tier: priority`）で Codex の priority tier に送る。以前は Claude Code の fast mode（`fastMode: true` + `CLAUDE_CODE_SKIP_FAST_MODE_ORG_CHECK=1`）で `speed: fast` を送らせる作りだったが、fast mode は Opus 専用で、`gpt-*` の primary では `speed` がそもそも付かないことを Codex の代わりに立てた捕捉サーバーで確認したため作り直した。別名方式で上流 payload に `"service_tier":"priority"` が入ることは CLIProxyAPI の `request-log` で確認済み（素の名前では null）。`payload.override` の `name` はクライアント指定名と解決後の上流名の両方に照合されるので、別名側のパターンで書いてある
- `claudex` は `CLAUDE_CODE_MAX_CONTEXT_TOKENS` で Codex モデルの実 context 長（872K）を宣言する。値の根拠は ChatGPT アカウントに配られる Codex の live カタログの `max_context_window` で、`codex debug models` で確認できる。カタログは過去に 272K ↔ 372K と揺れているため、巻き戻ったら `CLAUDEX_CONTEXT_TOKENS` で下げる
- tool search は既定どおり有効にしている（`ENABLE_TOOL_SEARCH` を設定しない）。#807 から `ENABLE_TOOL_SEARCH=false` を付けていたが、理由は残っておらず、当時の Claude Code は `ANTHROPIC_BASE_URL` の先では tool search を既定で切っていたので意味の無い設定だった。2.1.304 で gateway の先でも既定で有効になり（changelog）、`gpt-*` のような認識できない model ID でも有効になる（2.1.314 を捕捉サーバーに向けて確認。MCP ツールや WebFetch などは最初の `tools` に載らず `DeferredToolPlaceholder` と `ToolSearch` が載る）。読み込んだツールは次のリクエストから `tools[]` に定義ごと `defer_loading: true` 付きで載り、CLIProxyAPI（v8.0.47 の `internal/translator/codex/claude/codex_claude_request.go`）が `defer_loading` を消して普通の function として Codex に渡す。`tool_reference` だけの `tool_result` は JSON 文字列のまま `function_call_output` になる。CLIProxyAPI は拒否せずに変換するので、2.1.314 の「gateway が拒否したら tool search なしで送り直す」は働かない。ツールを読み込むたびに `tools[]` の途中が変わるので Codex のプロンプトキャッシュはそのたびに外れうる。問題が出たら `ENABLE_TOOL_SEARCH=false` を戻す
- `CLAUDE_CODE_AUTO_COMPACT_WINDOW` は設定しておらず（`dot_zshenv.tmpl` でコメントアウト）、compaction は Claude Code の既定の閾値で走る。コメントを外して model context より小さい値（例: 750000）にすれば、素の Claude（Opus 5.5[1m]）でも `claudex`（872K）でも閾値として効く

これは既に有効化されている `codex@openai-codex` プラグイン（Claude Code から Codex CLI に作業を委譲する）とは別物で、両立する。

### claudep（1 セッションで Claude と Codex のモデルを混ぜる）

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
- `claudex` が付ける `ANTHROPIC_DEFAULT_*_MODEL` / `CLAUDE_CODE_SUBAGENT_MODEL` 等は「primary が gpt-*」前提の調整なので `claudep` は付けない。付けるのは `ANTHROPIC_CUSTOM_MODEL_OPTION=gpt-6-astra`（`/model` の候補に 1 件足す）とその `_SUPPORTED_CAPABILITIES`、`CLAUDE_CODE_MAX_CONTEXT_TOKENS=872000` だけ。後者は `claude-*` を名乗る ID には `DISABLE_COMPACT` を併用しない限り効かず、認識できない ID（`gpt-*`）にだけ効く（model-config "Correct the window for a gateway or custom model ID"）ので、Claude 側の context 判定は変わらない
- 実機で確認済み: `claudep -p` の Claude 経路がサブスクの OAuth で通ること、`--model gpt-6-astra` が Codex に届くこと、primary が Claude のセッションから `model: gpt-6-astra` の subagent（`--agents` で定義）を起動すると Claude Code が frontmatter の model ID をそのまま送り、router が Codex に振り分けて応答が返ること
- subagent の effort / thinking は `ANTHROPIC_CUSTOM_MODEL_OPTION_SUPPORTED_CAPABILITIES` に関係なく送られる（Codex の代わりに立てた捕捉サーバーで観測。変数の有無にかかわらず `thinking: {type: adaptive}` と `output_config.effort` が付き、frontmatter の `effort:` がそのまま `output_config.effort` になる。無指定なら settings の `modelSettings[<model ID>]`、それも無ければ `effortLevel`）。`modelSettings` のキーには `gpt-6-astra` のような未認識 ID も書けて primary / subagent の両方に効くが、未認識 ID には alias 展開が無いので `gpt-6-astra-fast` は別エントリになる（いずれも捕捉サーバーで確認済み）。subagent は main の thinking 設定を継承する仕様（sub-agents "Choose a model"）で、model ID のパターン判定は通らないらしい。この変数が効くのは `/model gpt-6-astra` で primary を切り替えたときだけ

### gpt-review（GPT-6 Astra で動くレビュー専用 subagent）

`dot_claude/agents/gpt-review.md`。`model: gpt-6-astra` の frontmatter を持つので `claudep` / `claudex` の下でしか動かない（素の `claude` では Anthropic に弾かれる）。`codex-review` agent（Codex CLI を `codex exec` で叩くラッパー）とは別物で、こちらは Claude Code のネイティブな subagent として Read / Grep / Glob / Bash / WebFetch / WebSearch などを自分で使ってレビューする。修正はしない。

- `codex-review` の thread_id 方式に当たるものは Claude Code の subagent resume で、修正後の再レビューは同じ agent に `SendMessage` で修正内容を送る（会話が残るので前回指摘と突き合わせられる）。確証バイアスを避ける最終確認は、前回の指摘を渡さずに新しいインスタンスを起動する
- effort は frontmatter に書かず、`settings.jsonnet` の `modelSettings['gpt-6-astra']`（high）に従う。frontmatter の `effort:` は modelSettings より優先されるので、agent 側で固定したいときだけ書く。Codex の reasoning.effort は low / medium / high / xhigh / max / ultra（astra のカタログ `supported_reasoning_levels`。sol も同じで、luna だけ ultra が無い）
- `tools` は読み取り系に絞っているが Bash は含める（テスト・lint・`git diff` を根拠にさせるため）。ファイルを変える操作は本文で禁止している
- 出力形式（結論 / 重要度付きの指摘 / 問題なしと判断した点 / 参照ファイル / 未確認事項）は本文で固定し、呼び出し元が全文を読む前提
- Claude への通信は素の `claude` と同じなので Claude の quota を消費する。`gpt-*` の分だけ ChatGPT 側の quota。上書きは `CLAUDEP_GPT_MODEL` / `CLAUDEP_CONTEXT_TOKENS` / `CLAUDEP_ROUTER_PORT`
- `gwc` の `--cc` / `--ccp` / `--ccf` / `--cco` / `--ccs` は `claude` ではなく `claudep` を起動する（`--model` はそのまま渡る）。claudep は素の claude に gpt-* の subagent を足すだけで Claude 側の挙動は変わらないため。Codex 未認証のマシンでは claudep がエラーで止まる。`--ccap` は `claudeap`。`--ccco` は従来通り素の `claude`。`--` 以降の引数は起動するエージェントにそのまま渡る（`--model` の後、プロンプトの前に置く。`--ccco` では claude と codexp の両方に渡る）- `claudeap` は claudep の fable スロットだけを GPT-6 Astra に向けた版。`ANTHROPIC_DEFAULT_FABLE_MODEL=gpt-6-astra` と `--model fable` で起動し、opus / sonnet / haiku のスロットは触らない。`--model fable` を明示するのは、`ANTHROPIC_DEFAULT_FABLE_MODEL` が効くのが `fable` エイリアスだけで、settings.json の `model` に入っている `claude-fable-5-2[1m]` のような full ID には効かないため。`"$@"` より前に置いてあるので、呼び出し側の `--model opus` が勝つ。実機で確認済み: primary が `gpt-6-astra` になる、`claudeap --model opus` は Claude の opus エイリアスに解決される（確認時は `claude-opus-5`。2.1.280 で `claude-opus-5-5` が既定の Opus になったので現在はそちらになるはずだが未再確認）、`model: sonnet` の subagent は `claude-sonnet-5`（確認時。2.1.284 で `claude-sonnet-5-5` が既定の Sonnet になったので現在はそちらになるはずだが未再確認）、`model: fable` の subagent は `gpt-6-astra` に振り分けられる。上書きは `CLAUDEP_FABLE_MODEL`
- `claudeapf` は claudeap の fable スロットを `gpt-6-astra-fast`（Codex の priority tier。claudexf と同じ別名方式）に向けた版。`gwc --ccapf` から起動できる。Claude 側は通常速度のまま。実機で `gpt-6-astra-fast` として router を通り、CLIProxyAPI の request-log で上流に `service_tier: priority` が付くことを確認済み

### codexp（Codex を profile 付きで起動する）

`dot_zsh/functions/codexp.zsh` が提供する `codexp` コマンドは、環境変数 `CODEX_PROFILE` を読んで `codex --profile <name>` に変換する薄いラッパー。Codex CLI の `--profile` は `$CODEX_HOME/<name>.config.toml` を base config の上にレイヤーする仕組みだが、Codex 自身には profile を選ぶ環境変数が無いため、repo ごとの切り替えをこの関数で補う。`CODEX_PROFILE` 未設定なら素の `codex` と完全に同じ挙動になる。

- `--profile` が使えるのは runtime サブコマンド（サブコマンド無し / `exec` / `review` / `resume` / `archive` / `delete` / `unarchive` / `fork` / `mcp` / `sandbox` / `debug prompt-input`）だけで、`login` や `doctor` に付けると Codex はエラーで即終了する。そのため非対応サブコマンドを denylist で除外している
- Codex は存在しない profile 名を黙って無視するため、`codexp` 側で profile ファイルの存在を確認して警告を出す
- profile 定義ファイル（`$CODEX_HOME/<name>.config.toml`）は chezmoi 管理外。`dot_codex/modify_config.toml` に残る legacy な `[profiles.*]`（現在は `fast` と `xhigh` の 2 つ。どちらも `gpt-6.1-sol`）と同名の profile 名を指定すると Codex がエラーになるため、名前を衝突させないこと。`gpt-5.3-codex` を指していた `codex` / `codex-fast` / `codex-xhigh` は、このモデルが live カタログ（`codex debug models`）から消えたため削除した
- `gwc` の `--co` / `--ccco` は `codex` ではなく `codexp` を起動する

### snowx（Snowflake CLI を PYTHONPATH 無しで起動する）

`dot_local/bin/executable_snowx` が提供する `snowx` コマンドは、`env -u PYTHONPATH snow` を実行するだけの薄いラッパー。`snow` は起動時に `google.protobuf` を import するが、`google` は名前空間パッケージなので、`PYTHONPATH` 側に `__init__.py` を持つ通常パッケージとしての `google/` があると、Python はそこで解決を打ち切って venv 側の `google/protobuf` に到達できず `ModuleNotFoundError` で落ちる。protoc / gRPC の生成コード置き場を `.envrc` で `PYTHONPATH` に入れている repo で踏む。

- `PYTHONPATH=`（空文字）では直らない。空エントリは cwd に解決されうるので unset する必要がある
- 呼び出し元の `PYTHONPATH` は触らない。repo 側の Python 作業を壊さないため
- `claudex` / `codexp` と違って zsh 関数ではなくスクリプトなのは、非対話シェル（Claude Code / Codex のシェルツール、スクリプト、cron）から使いたいため。zsh 関数は対話シェルでしか読まれない。`~/.local/bin` は `dot_zshenv.tmpl` で PATH に入るので非対話でも通る
- `snowx` という名前は mise が提供しないので、`mise activate` が installs を PATH 先頭に足しても衝突しない。`snow` を上書きする形の shim だとこの PATH 争いに負ける
- `snow` の実体は「PATH → `mise/shims/snow` → `mise which snow`」の順で解決する。非対話シェルには mise の PATH が通っていないことがあるため
- 素の `snow` は残してあり、`PYTHONPATH` を汚していない場所ではそのまま使える

### PR artifact（gh pr-artifact）

PR の Artifacts タブに Markdown / HTML の文書を添付する GitHub の機能（2026-12-15 に public preview）。エージェントが自分の PR に何を確かめたかなどを出すよう、`dot_claude/CLAUDE.md` と `dot_codex/AGENTS.md` に書いてある。どちらも全 repo に効くので、方針（何を出すか・HTML を基本にする・本文からリンクする・public の repo の注意・repo 独自のやり方を優先する）だけを書き、名前や commit の紐付けなどの細かい決めごとは書かない。API・gh の拡張・GitHub MCP の 3 つの経路があり、公式 docs は "Adding artifacts to a pull request" と "Pull request artifacts"（reference）。

- gh の拡張 `github/gh-pr-artifact` は mise の `github:` backend で入れる（`dot_config/mise/config.toml`）。`gh extension install` は使わない。gh 2.107.0 の `pkg/cmd/extension/manager.go` には checksum・attestation の検証が無く、版の固定も Renovate での追跡もできないため。リリースのファイル名が `darwin-arm64` のように OS とアーキテクチャだけで、mise はそこから OS とアーキテクチャを外して `darwin` という名前で入れるので、`bin = "gh-pr-artifact"` で名前を付ける（mise の docs の github backend の `bin`）
- gh は PATH 上の `gh-*` を拡張として読まず、`$XDG_DATA_HOME/gh/extensions/` の中だけを見る。そこにある symlink は local extension として扱われ、`<symlink 先>/gh-pr-artifact` が実行される（gh 2.107.0 の `pkg/cmd/extension/manager.go` の `Dispatch` と `list`）。そこで `dot_local/share/gh/extensions/symlink_gh-pr-artifact.tmpl` で `~/.local/share/gh/extensions/gh-pr-artifact` を mise の shims ディレクトリへの symlink にしている。shim は lazy の install も兼ねるので、初回の `gh pr-artifact` で入る。隔離した mise と gh の extensions ディレクトリで、`gh extension list` に出ることと、入っていない状態からの `gh pr-artifact list` が入れてから exit 0 で終わることを確かめた。`gh extension upgrade` は local extension を更新しない（同じファイルの `upgradeExtension` が `local extensions can not be upgraded` を返す）ので、版は Renovate で上げる
- `gh pr-artifact` は edit / delete も含めて、Claude は `permissions.allow`（`Bash(gh pr-artifact *)`）、Codex は rules で確認なしにしている。PR artifact はエージェントが好きに扱ってよい、というユーザーの判断。publish は自分の artifact を名前で作る・置き換えるだけで、ほかの人の同名の artifact には触れないが、番号を指定した edit / delete はほかの人の artifact にも効き、delete は戻せない（`gh-pr-artifact` の README）
- Codex のリモートの GitHub MCP は `X-MCP-Features: pull_request_artifacts` のヘッダ（`dot_codex/modify_config.toml` の `http_headers`）で `pull_request_artifact_read` / `pull_request_artifact_write` が出る（github-mcp-server v2.3.0 の docs の feature-flags。`tools/list` で確認した）。どちらも自動承認にしている。write の delete は、サーバーが MCP の form elicitation でユーザーの確認を求め、対応していないクライアントからは消せない（同じ docs）
- API と `gh pr-artifact list` の既定の一覧は、PR の head の commit に紐付いた版と、紐付けの無い版だけを出す（Artifacts タブの見え方が同じかは未確認）。紐付けて出した artifact は、bot の commit（lock の再生成など）でも head が進めば既定の一覧から外れる（#1115 で確認。`--commit all` で見える）。`gh pr-artifact publish` は既定で head に紐付け、`--commit ''` で紐付けずに出せる。Artifacts タブは preview の機能で、見る人が Feature Preview で有効にする必要がある。publish しても PR の timeline に出来事は残らない（例の PR の timeline API で確認）ので、PR 本文やコメントからリンクする
- PR artifact の API は `PUT /repos/{owner}/{repo}/pulls/{n}/artifacts/{name}`（本文は `type`・`body`・`commit_oid`）。`commit_oid` を省くと紐付けの無い版になる。GitHub Actions の GITHUB_TOKEN でも publish でき、`zsh-startup.yaml` は `contents: read` と `pull-requests: write` で出している。`type` は Markdown が `generic`、HTML が `embedded_html` で、同じ名前のまま変えられない

### cmux の Feed の hook（cmux-hook-cli）

cmux のターミナルで `claude` を起動すると、cmux の Claude wrapper（cmux.app 同梱の `cmux-claude-wrapper`）が `--settings` で hook を十数個足す（状態表示・通知・セッションの復元・workspace の自動命名など）。その中の PermissionRequest の hook `cmux hooks feed --source claude`（timeout 125 秒）は、確認を cmux の Feed（右サイドバー）に送り、Allow / Deny が押されるまで最大 120 秒待つ（cmux の `docs/feed.md`）。Claude Code は同じイベントの hook を並列に走らせる（公式 docs hooks）。ccgate は 2〜3 秒で判定しているのに、確認ダイアログが残り、しばらくして消えた後に「Allowed by PermissionRequest hook」と出ていたので、Feed の hook が返るまで判定が反映されていないと読める（全 hook の終了を待つことは docs に明記が無い）。2026-11 のセッションでは、Feed に送られた確認 131 件が 1 件も答えられずに期限切れになっていた（`~/.cmuxterm/workstream.jsonl`、期限切れまでの中央値 115 秒）。

cmux には Feed の hook だけを止める設定が無い。`CMUX_CLAUDE_HOOKS_DISABLED=1` は wrapper を丸ごと素通しにするので、Feed 以外の連携も止まる。そこで次の形で Feed の hook だけを即答させている。

- wrapper は hook から呼ぶ cmux のパスを `CMUX_BUNDLED_CLI_PATH` から決める（wrapper の `resolve_hook_cmux_bin`）。`dot_zshenv.tmpl` がこの値を `CMUX_REAL_BUNDLED_CLI_PATH` に退避し、`CMUX_BUNDLED_CLI_PATH` を `~/.local/bin/cmux-hook-cli`（`dot_local/bin/executable_cmux-hook-cli`）に向ける。入れ子のシェルで shim のパスを退避し直さないよう、shim を指していないときだけ置き換える
- shim は引数がちょうど `hooks feed --source claude` のときだけ stdin を読み捨てて `{}`（判定なし）を返し、それ以外は本物の cmux に `exec` で渡す。引数の形が変わったら（`--socket` が前に付くなど）一致しなくなり、元の待つ動きに戻るだけで壊れはしない
- cmux の外（クラウドの環境を含む）では `CMUX_BUNDLED_CLI_PATH` が無いので何もしない。既に起動している claude には効かず、新しく開いたターミナルから効く
- Codex の Feed の hook（`--source codex`）は cmux 側で非同期なので触らない

### statusline（cc-statusline）と subagent の行（agent-row の mod）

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

- 見た目は以前のコマンドと同じ（モデル・effort・使用率のバー・名前・進捗）。色と幅の扱いは `go/internal/colors` / `go/internal/render` を TypeScript に移したもの（`hooks/body.ts`）。本体の文字列（`body`）は SGR と OSC 8 だけ描かれ、行の端で切られる
- props の `effort` は agent の定義や呼び出しで決めたときだけ来て、session の値を使う subagent では来ない（実機でも来なかった）。そのときは `lastRequest.effort`（直近のリクエストが実際に送った effort）を出すので、最初のリクエストが返るまでは effort が付かない
- ターミナルの行だけ差し替える。デスクトップや VS Code の行は 1 行に詰めて描かれるので、既定の表示のままにしている
- 入れ子の行は連結線が 1 段 2 セル使うが、何段目かは props から分からないので 1 段分だけ引く。溢れた分は Claude Code が切る
- テストは `claude plugin test claude-plugins/agent-row`（CI の `Test Claude Code mods`）。`ui.render` の chain の下に置いたテストの hook で、mod が `next` に渡した `body` を受け取って確かめている。空の `CLAUDE_CONFIG_DIR`（未ログイン）でも通る
- 実際の描画は、目印を付けた複製を `--plugin-dir` で読み込ませた tmux の中の Claude Code 2.1.346 で、subagent の行が差し替わり、使用率と effort と進捗が更新されることを確かめた。marketplace からの導入は、空の `CLAUDE_CONFIG_DIR` で worktree を marketplace として add し、`claude plugin install` と `claude plugin list`（enabled）まで確かめた。marketplace から入れたものが描かれるところ、入れ子の行、ターミナル以外の surface は確かめていない

### Stop ゲート（cc-stop-gate / cc-push-guard）

`go/cmd/cc-stop-gate` は同期の Stop hook。主眼は「plan があれば今開き直し、ユーザーの依頼を全項目実装・検証したか、勝手な先送りがないか」を確認させること。最終行の `完了誓約: <要約>` / `調査完了: <要約>` と本文の離脱宣言を照合する。質問のための `質問予告: <要約>` と、背景作業を待つ `作業待機: <対象>` も受け付ける。署名は自己確認であり、意味的な完遂の証明ではない。編集センサー、PostToolUse のマーカー、内部 TODO の状態検査、transcript の走査は行わない。

- `last_assistant_message` を使用し、取得できないときに古い transcript の文章で代用しない。`stop_hook_active` による自動解除はしない。例外は `CC_STOP_GATE_EXTERNAL_WAIT` が有効なときの、`background_tasks` / `session_crons` に稼働中の仕事が無い `作業待機: <待つ対象>`（後述）で、`stop_hook_active` が true なら通す。今まで無条件に通していた作業待機に 1 回の確認を足すだけで、通す条件は前より緩くならないため
- 差し戻し文は、その文面だけで「何を確認し、何が分かり、何をすべきか」が分かるように書く。Git / PR の問題にはブランチ・remote 名・ref・短い SHA・PR 番号と base を入れる。push URL は認証情報を含み得るので出さない。離脱表現での差し戻しには、一致した語と同じ行の前後 30 文字を引用する
- 入力の異常（読み取り失敗・形式不正・イベント違い・モード不明・報告文なし）と出力失敗は、AI の作業では直せないので無出力・exit 0 で通す。Stop の exit 2 は block になり、stderr が AI に渡る
- push.default が simple（未設定を含む）で upstream の名前がブランチ名と異なる設定は、照会失敗ではなく設定から決まる状態として扱う。HEAD が upstream の送信先に含まれていれば何も返さず、含まれていなければ具体的に差し戻す
- `作業待機: <対象>` は Stop 入力の `background_tasks` / `session_crons` に ID のある要素が存在するときだけ許可する（`CC_STOP_GATE_EXTERNAL_WAIT` が有効なときは次の項目）。これは稼働中の仕事の存在の確認で、依頼との関連性の証明ではない
- `CC_STOP_GATE_EXTERNAL_WAIT` は、turn の外で起きたこと（別のエージェントに任せた作業の結果、承認を求める tool の結果、購読した CI やレビューの通知など）を、ホストが後から新しい turn として届ける環境のための設定。`1` / `true` / `on` / `yes`（前後の空白を除き、大文字小文字を区別しない）で有効になり、未設定・空・それ以外の値では無効（既定）。こうした待ちは `background_tasks` / `session_crons` に出ないので、無効のままだと `作業待機` が差し戻され続ける。turn が終わらないので、任された側はいつまでも動き出さない。有効なときは、両方が空でも最終行が `作業待機: <待つ対象>` なら、`stop_hook_active` が false のときだけ 1 回差し戻して（`waitCheck`）、待つ前に次を確かめさせる。待つ相手が turn の外から結果を届けてくれるものか、人の承認やレビューを待つならそれが本当に必須か、待たずに進められる作業が残っていないか。書き直した作業待機は `stop_hook_active` が true で届くので通す。plan mode でも同じ。確認を足したのは、待つ必要の無いものを待って止まる例が出たため。あるエージェントは、自分が任せた作業の結果・CI・コードレビュー・人の承認を並べて作業待機と書き、何度も止まった。そのうちの 1 つの PR は承認が無くても merge できるブランチ向けで、エージェントはレビュアーが自動で割り当てられたのを見て承認が必須だと思い込んでいた。ユーザーは merge するよう頼んでいた。任せた作業の結果のような本物の待ちも混ざっていたので、待つ相手が実在するかどうかでは見分けられない。Git / PR の照会は今までの作業待機と同じく行わない。待つ対象が空の `作業待機:` は署名として認めず、通常の完遂確認で差し戻す。差し戻し文にはこの変数の名前を出さない（モデルが自分で設定を書き換えることを誘わないため）。値は使う環境の側で設定する
- `CC_STOP_GATE_EXTERNAL_WAIT` の割り切り: 待つ相手が実在するかは確かめない。書き直せば通るので、待つ相手がいない作業待機も、確認を 1 回受けた後には通る。ユーザーには、何も届かないことで見える。同じ turn で別の理由（完遂確認・Git の問題など）で既に差し戻されていれば、`stop_hook_active` が true なので確認なしで通る。そこでも同じ注意が届くよう、完遂確認（`completionCheck`）の作業待機の案内に「人の承認やレビューを待つ前に、それが本当に必須かを確かめろ」を足している。待つたびにモデルの呼び出しが 1 回増える。PostToolUse で「待ちを作った」印を残して Stop で照合する案は採らなかった。任せた相手の結果が 1 件届いた turn で印が消え、他の相手がまだ動いていても通らなくなるため。差し戻しが続いたときは、Claude Code が Stop hook による継続を既定で 8 回続けた後の block を無視して turn を終える（`CLAUDE_CODE_STOP_HOOK_BLOCK_CAP` で変更でき、tool を呼ぶと数え直す。公式 docs hooks の Stop input）
- 完遂確認と、署名を書けている場合の短い差し戻し（`resign`）は、照合の過程や一覧を最後の text に書かせず、最後の text を読み手（人、または作業を頼んだエージェント）に渡す報告そのものにさせ、署名をその最終行に書かせる。ホストによっては、呼んだ側のエージェントに最後の text だけを渡す。tool 呼び出しの前の text は要約されて届かないことがあり（後述の cc-narration-check）、差し戻しより前に書いた報告も最後の text ではなくなる。以前は、差し戻しを受けたモデルが照合の手順に従って最後の text を照合の一覧にし、任された側のエージェントでも同じ hook が効くので、呼んだ側に届く報告が「全項目を実施した」という要約だけになっていた
- Stop の入力（`last_assistant_message` / `stop_hook_active` / `background_tasks` / `session_crons`）は公式 docs hooks の Stop input で確かめた。`stop_hook_active` は、Claude Code が既に Stop hook による継続中のとき true になる。Claude Code 2.1.318 の `claude -p`（Stop hook はこのゲートだけ）で、背景タスクの無い `作業待機: <対象>` が、`CC_STOP_GATE_EXTERNAL_WAIT` 未設定では差し戻され続けることを確かめた。同じ版で、`1` のときは 1 回目（`stop_hook_active` が false）が `waitCheck` で差し戻されてその文がモデルに届き、書き直した作業待機（true）が通ることを確かめた（確認を足す前は 1 回目で通っていた）。差し戻しの後に tool を呼んでも、同じ turn の次の Stop 入力の `stop_hook_active` は true のままだった。完遂確認で差し戻された後に tool を呼んで作業待機で終えた場合も、`waitCheck` の後に tool を呼んで書き直した場合も、確認なしで通った。どの場合も入力の `background_tasks` / `session_crons` は空の配列だった
- `質問予告: <問いの要約>` は、判断材料を text で見せてから AskUserQuestion で質問するための署名。モードや Git の状態、離脱表現に関係なく必ず差し戻し、text を書かずに AskUserQuestion だけを呼ばせる。tool 呼び出しの前に書いた text はサーバー側で要約されてユーザーに届かないことがある（後述の cc-narration-check）が、ターン最後の text は届くので、判断材料はそこに書かせる。必ず差し戻すので、text の質問でターンが終わることは無い。質問後は通常どおり完遂・署名の判定を受ける。`CC_STOP_GATE=0` で無効化しているときは差し戻しが起きず、質問予告の text でターンが終わる。仕組みは [jorgenswiderski/fable-message-drop-fix](https://github.com/jorgenswiderski/fable-message-drop-fix)（Unlicense）の Stop hook と同じで、コードは流用していない。Claude Code 2.1.284 の対話セッション（Opus 5.5）で、表を含む判断材料の下に AskUserQuestion の選択肢が出ることを確認した
- `permission_mode: plan` では git の照会をしない。計画・説明 HTML の差分に commit / push / PR を要求せず、計画なら ExitPlanMode、判断が必要なら AskUserQuestion を促す。plan mode での完了誓約は無効
- 通常モードでは `go/internal/gitstate` で未 commit・送信先への未 push・既定ブランチの先行・必要な PR の不足を補助検査する。署名で確認済みの問題を覆せない。照会失敗・タイムアウト・照会対象 cwd の取得不能は停止理由にせず、通常の完遂・署名確認へ進む。これは Git / PR が正常と確認できたという意味ではない。既存 WIP を勝手に commit / 削除して検査を通してはならない
- `main` / `master` と名前で判定できる経路は GitHub の repo 情報・PR 一覧を照会しない。送信先との一致・祖先関係は検査する。`git status` の `origin/main` はローカルの tracking ref なので、実リモートが進んでも未 fetch なら一致して見える。比較用 commit が手元に無い場合は、解決済み送信先から対象 SHA だけを hook 内で fetch して再判定する。refmap・タグ追従・submodule・maintenance・commit-graph 書き出しを無効にし、作業ツリー・refs・`FETCH_HEAD` は変更しない。成功時はこの取得について何も返さない。取得失敗時だけ `[fetch-object]` を返す
- 検査失敗は内部で `【確認不能】 [検査ID]` として分類し、Stop の判定時に除外する。照会の復旧要求や失敗文は agent に返さない。detached HEAD・複数の open PR base・PR head と送信先の不一致は取得した情報から確認できた要確認状態であり、この失敗分類に含めない。`symbolic-ref` の exit 1 と、それ以外の実行失敗も区別する。確認済みの問題と失敗が混在する場合は、確認済みの問題だけで差し戻す。失敗だけで、有効な署名があり離脱宣言も無ければ無出力で終了する。署名不足・離脱宣言・plan mode・作業待機の判定は省略しない。情報の取得失敗を PR 不在や plan 未完了とみなさず、PR の base 変更やブランチ統合も要求しない
- `CC_STOP_GATE_REQUIRE_PR_OWNERS` は **PR が無いので作成しろという指示だけ**の対象 owner 一覧。未設定なら `tak848`、設定時はカンマ区切りの一覧で置き換え、空文字は作成要求なし。前後の空白を除き大文字小文字を区別しない。fork は origin の owner だけで判断しない。他の停止チェックと push ガードには適用しない
- `CC_STOP_GATE=0` / `false` / `off` / `no` で Stop 全体を明示的に無効化できる（最優先）。環境変数の配置はユーザーが決める。モデルが検査を回避するために設定を書き換えてはならない
- `CC_STOP_GATE_PAUSE_TOOLS` は、ツール呼び出しで turn を終え、その後の再開を外部（ホスト側の確認 UI や別セッションの応答）が担う環境のための設定。カンマ区切りのツール名一覧で、前後の空白を除いて完全一致（大文字小文字も区別）で比較する。main agent がこの一覧のツールを呼ぶと、`cc-stop-gate pause-tool`（PostToolUse、matcher は全ツール）が `{"continue": false}` を返し、次のモデル呼び出しの前に turn を終える。この終わり方では Stop hook が発火しないので、Stop ゲートは判定せず、モデルがツールの後に文章を書き足すことも無い。状態は持たない。未設定・空なら stdin も読まずに終わる（サブコマンドで分けているのはこのため）。`CC_STOP_GATE=0` はこちらより優先する。具体的なツール名はこの repo に入れず、値は使う環境の側で設定する
- `CC_STOP_GATE_PAUSE_REJECT_KEYS` は、一覧のツールが成功として返した結果の中身で「断られた」を見分けるためのキー名の一覧（カンマ区切り、前後の空白を除いて完全一致。例: `ok,accepted`）。既定は空で、空なら結果の中身を見ずに今までどおり止める。「断られたら直して呼び直す」ツールを一覧に入れても、断られた結果で turn が終わってモデルが直せなくならないようにする。`tool_response` が JSON の object なら、列挙したキーのどれかがトップレベルで JSON の `false` のときは止めない。content block の配列（`[{"type":"text","text":"{\"accepted\":false}"}]`）なら最初の text block の本文を、JSON の文字列なら文字列の中身を JSON として読み、同じ条件で判定する。読めない・形が違う・キーが無い・値が `false` 以外（`"false"`、`null`、`0` を含む）のときは今までどおり止める。ツールの呼び出し自体の失敗（PostToolUseFailure）は、もともと止めない
- PostToolUse の `tool_response` の形は、公式 docs hooks の PostToolUse input には「tool による」としか書かれていない。Claude Code 2.1.318 の `claude -p` で、仮の stdio MCP server を立てて観測した。MCP のツールは、`structuredContent` が無ければ content block の配列（text block が複数のこともある）で届き、あれば `structuredContent` を JSON にした文字列で届いて、text block は捨てられる（content が空でも、outputSchema が無くても同じ）。`isError: true` の結果では PostToolUseFailure が発火し、`tool_response` は無く、`error` に text block を改行で繋いだ文字列が入る。組み込みのツール（ToolSearch など）は object だった。同じ版で、`CC_STOP_GATE_PAUSE_REJECT_KEYS=ok,accepted` のとき、`accepted: false` の結果（配列の形・文字列の形とも）では turn が続いてモデルが返答し、最初の text block が `accepted: true` の結果と、キーの一覧が未設定のときは `-p` の result が空で turn が終わることを確かめた。image などの text 以外の block や、object 以外の `structuredContent` は試していない
- Stop 側で見分けない理由: Stop は matcher に対応せず、hook の `if` もツール系イベント以外では実行されない。Stop 入力には直前のツールも含まれない（いずれも公式 docs の hooks）。Stop 時点で見分けるには PostToolUse でマーカーを書いて覚えておくしかなく、寿命の管理（失敗したツール、プロンプト、中断された turn）が要るので採らなかった
- 挙動: 一覧のツールを呼んだ時点で turn が終わるので、同じ turn で一覧のツールを順に複数回呼ぶことはできない。同じバッチの並列呼び出しはすべて実行されてから終わる。ツールの後の締めの文章は出ず、`-p` の result は `subtype: success` で本文が空になる。`stopReason` は付けない（付けるとユーザーに表示され、会話にも残る）。`agent_id` のある入力（subagent 内のツール）には何も返さないので、subagent は止めず、main の turn は通常どおり Stop ゲートの判定を受ける。以上は Claude Code 2.1.283 の `claude -p` で確認した。`continue: false` で turn が終わり、`-p` の result が空になることは 2.1.318 でも確かめた
- `go/cmd/cc-push-guard` は同期の PreToolUse(Bash)。push 前に実送信先と ref、マージ済み PR の履歴を確認し、削除されたマージ済みブランチの復活を確認できた場合だけ `ErrMergedBranch` を根拠に deny を返す。コマンドは `mvdan.cc/sh/v3/syntax` で構文解析し（cc-deny-hint と同じ。bash で読めなければ zsh）、連結・pipeline・redirect・コマンド置換・複合コマンドの中の `git push` も 1 つずつ確認する。引用された文字列や heredoc の本文はコマンドにならない。bash -c と eval の中身は改めて解析し、リテラルな `cd` と `git -C` は出てきた順に作業ディレクトリへ反映する。以前は手書きの字句解析で、`git push` 単独（と `cd <dir> && git push`）以外は無出力で通していたので、`git add … && git commit … && git push origin <branch>` や `git push … | tail` の形で削除済みのマージ済みブランチを作り直していた。push 先を確かめられない push（remote・ブランチ名・cd 先の変数やコマンド置換、glob、`git -c` などの大域オプション、`GIT_` で始まる環境変数、展開されるコマンド名）は deny し、リテラルで書き直させる。サブコマンドの位置が展開される git（`git "$@"` を含むシェル関数など）も、push かどうか分からないので同じ理由で deny する。差し戻し文は push と決めつけず、push かどうか・push 先を確かめられないと書く。probe はコマンドを実行する前の状態で走るので、同じコマンドの前段で `git switch` してから引数無しで `git push` すると、切り替える前のブランチを確認する。解析できないコマンド（シェルも実行できない）・入力不正・読み取り失敗・照会失敗・タイムアウトでは無出力で通常の処理へ戻す。明示的な allow は返さず、既存の permission 判定を迂回しない。`CC_PUSH_GUARD=0` / `false` / `off` / `no` がこのガード専用の opt-out
- push 対象の probe は dry-run。probe にだけ `--verbose` を付ける（`--quiet` のままだと Git が porcelain の更新行を省き、送信先を検査できない）。成功した probe の更新ゼロ件は正常扱い。probe 用の `--no-verify` も含め、本番の push の引数は変更しない。既知の Git 拒否（送信元 ref 不在、upstream 未設定、non-fast-forward）も hook からは返さず、本来の Git の実行結果に任せる。照会失敗やタイムアウトを通す best-effort の確認であり、すべての push を防ぐものではない（Bash ツール以外の経路の push は見ない）
- push 前の確認は `gitstate.PushTimeout`（30秒）の制限時間内に、すべての照会を行う。期限内に確認できなければ無出力で通常の処理へ戻す。外側の hook は終了処理と返答の猶予を含め40秒。呼び出し元がより短い期限を指定した場合はそちらを守る。本来の git push の制限時間、Stop 側の制限時間と失敗時の停止判定は変更しない
- 既存 `cc-stop` は非同期の読み上げで別機能。Stop ゲートに `async` を付けると停止制御できない。ローカル設定に旧ゲートが残っていてもグローバル版で上書きされないので、展開時は二重登録を確認する

### 読み上げ（cc-stop / cc-notification / codex-notification）

`cc-stop`（Claude Code の Stop、async）、`cc-notification`（Notification、async）、`codex-notification`（Codex の `notify`）は、`go/internal/tts` で Google Cloud TTS（`GOOGLE_API_KEY` が無い・失敗したときは macOS の `say`）を使って読み上げる。既定では読み上げず、`AGENT_TTS` が `1` / `true` / `on` / `yes`（前後の空白を除き、大文字小文字を区別しない）のときだけ読み上げる。

- 以前は常に読み上げていた。エージェントが自分で長く動くようになって読み上げの役目が薄れ、会議中などにも鳴るのに止める手段が無かったので、明示的に有効にしたときだけにした
- hook は Claude Code / Codex の環境変数を引き継ぐ。判定は hook の実行のたびに行うので、バイナリを入れ替えれば起動済みのセッションにも効く。逆に、起動済みのセッションで有効にすることはできない
- 判定は各コマンドの入口で行い、無効なら stdin も読まずに終わる
- `CODEX_NOTIFICATION_DISABLED=1` は、`AGENT_TTS` を有効にしていても裏で回す `codex exec` だけを黙らせるために残している（#1048）
- 環境変数の置き場所はユーザーが決める

### 途中の text の要約検出（cc-narration-check）

`go/cmd/cc-narration-check` は PostToolBatch hook。Opus 5.5 / Sonnet 5.5 / Fable 5 / Fable 5.1 など（Opus 5 でも観測）では、tool の結果を受けた後、次の tool を呼ぶ前に書いた text がサーバー側で要約され、thinking ブロックに置き換わる（[anthropics/claude-code#74558](https://github.com/anthropics/claude-code/issues/74558)、公式 docs [Progress updates between tool calls](https://platform.claude.com/docs/en/build-with-claude/thinking#progress-updates)）。原文は画面にも transcript にも残らないが、モデル側の context には残るので、モデルは伝えたつもりでいる。この hook はそれを検出し、`additionalContext` で「読む必要のある内容ならターン最後の text で書き直せ」と伝える。

- 要約されたブロックは、signature を base64 デコードした先頭付近に `narration` という種別が入る（通常の推論は `thinking`）。形（thinking が 2 つ並ぶ等）で推測するより誤検知が無い。この判別方法は [#74558 の aultra 氏のコメント](https://github.com/anthropics/claude-code/issues/74558#issuecomment-5388846744) による。手元の transcript でも Opus 5.5 の要約ブロックがこの種別を持つことを確認した
- 対象は batch の `tool_use_id` を含む assistant メッセージだけ。状態ファイルを持たずに 1 回だけ知らせられる。transcript は非同期に書かれるので、該当メッセージがまだ書かれていなければ何も出さない（取りこぼしは許容する）。transcript は末尾 16 MB だけを読む
- 要約ブロックの `thinking` に画面に出た要約文が入っていれば、それも添える（thinking の display が `updates` のとき。手元の Opus 5.5 の対話セッションでは入っていた）。`omitted` なら空で、画面には何も出ていない
- subagent（`agent_id` あり）の途中の text はもともとユーザーに見せる場所ではないので対象外。`CC_NARRATION_CHECK=0` / `false` / `off` / `no` で無効化できる
- 入力・transcript の異常は無出力・exit 0 で通す。モデルの作業では直せないため
- PostToolBatch で検出して書き直させる構成は [podlayer/message-drop-sentinel](https://github.com/podlayer/message-drop-sentinel)（MIT）を参考にしたが、コードは流用していない
- 検証: 記録済みの transcript（Opus 5.5 の要約ブロックを含む）を入力に与えると検出できる。2.1.284 の対話セッションと `-p` で、要約が起きなかった batch に何も出さないことも確認した。対話セッションで要約が起きたその場で PostToolBatch が該当メッセージを読めるか（transcript の書き込みが間に合うか）は、試行中に要約が起きなかったため未確認
- 質問の判断材料はこの hook では救えない（ユーザーが答えるまで最後の text が来ない）。そちらは Stop ゲートの `質問予告` で扱う
- `dot_claude/CLAUDE.md` には、全 agent が守る振る舞い（大事なことはターン最後の text に書く、質問は `質問予告` を経て AskUserQuestion で行う等）だけを書く。背景・対象モデル・hook の名前や仕組み・出典は書かない。全 agent に不要な情報であり、hook の存在を知らせると、何か起きたときにモデルが本来の作業から離れて hook の調査に向かうため。これらはこのファイル・コードのコメント・PR に置く。hook の差し戻し文や additionalContext は、それ自体で何をすべきか分かるように書く

### deny hint（cc-deny-hint）

`go/cmd/cc-deny-hint` は PreToolUse(Bash) hook。`dot_claude/permission-rules.libsonnet` の Bash ルールのうち `reason` を持つものを引数の JSON で受け取り、コマンドが当たったルールの `reason` だけを `additionalContext` で返す。拒否そのものは `permissions.deny` が行い、この hook は理由をモデルに伝えるだけ。

- hooks の `if` で絞らないのは、コマンド名より先まで指定したパターン（`Bash(git commit*--amend*)` など）だと `$()`・バッククォート・`$VAR` を含むだけで常に hook が実行されるため（公式 docs hooks "How if patterns match Bash commands"。仕様でありリグレッションではない）。以前は `if` 付きの printf hook をルールごとに置いていて、`$` を含む Bash のたびに全ルール（21 件）の理由が注入されていた
- コマンドは `mvdan.cc/sh/v3/syntax`（shfmt のパーサ）で bash として構文解析し、構文木の単純コマンド（`CallExpr`）だけを照合する。bash として読めなければ zsh として試す（Bash ツールのコマンドはユーザーのシェルで実行されるため。mvdan.cc/sh の zsh 対応は実験的）。引用・コメント・heredoc・case のパターン・算術式・配列の要素・リダイレクト先は構文上コマンドにならず、コマンド置換・プロセス置換・展開される heredoc の本文の中は辿る。照合の前に `env` / `sudo` などのラッパー（値を取るオプションは値ごと）を外し、`bash -c`・`eval` の中身は改めて解析する。`command -v` の対象はコマンドとして扱わない。解析できない入力には何も返さない（`$((cmd); cmd)` のように `$(` と `(` をくっつけた書き方は算術式として読まれて失敗する。POSIX も空白で分けるよう求めている）
- 以前は手書きの字句解析だったが、bot のレビューのたびに bash の文法の隅（heredoc の中の括弧、行継続、算術式の `<<` など）の取りこぼしが見つかったので、パーサに置き換えた。この repo で唯一の外部依存で、45 のスクリプトがビルドするときにモジュールを取得する（`go.sum` で checksum を固定）
- Bash 以外のルールに `reason` を付けたときは、`if` で正しく絞れるので `if` と printf で返す

### ccgate の切り替え（CCGATE_CROSS_REPO / CCGATE）

ccgate（`ccgate.libsonnet`）の判定は自然文のルールを LLM が読む方式で、決定的な照合はできない。ただし設定の評価時に環境変数を読める（`std.native('env')`、未設定なら空文字）ので、セッションの起動時の環境変数でルールを切り替えている。

- 既定では、別リポジトリの読み取りは通し、書き込みはユーザーが頼んだときだけ通す（`Unrelated Repository Access`）。ccgate は `--add-dir` の一覧を受け取らない（ccgate の docs rule-tuning）ので、add-dir で許可を伝えることはできない。`~/.claude`・`~/.codex`・`~/.cmuxterm`・`~/.config`・`~/.local/state`・`~/.local/share` はツールの状態・設定の置き場で、`.git` があってもリポジトリとして扱わない
- 「頼んだ」は ccgate が渡す `recent_transcript`（直近のユーザー発言 3 件、各 200 文字まで）で判定する。ルールには、頼まれていればルール自体が当たらないと書いてある。ccgate の system prompt は「明示的な依頼でも deny は fallthrough に上げるだけ」と指示するので、`unless` だけでは、会話の中で頼んでも deny か fallthrough（Claude Code の確認）になっていた。以前のセッションの transcript を切り出して ccgate に与え、文言を変えると allow になり、頼まれていない場面や別のリポジトリへの書き込みは deny のままになることを確かめた
- ccgate v0.11.1 は、AskUserQuestion の回答を `recent_transcript` に入れない（回答は `tool_result` と行の `toolUseResult` に入り、ccgate はユーザー発言の text block しか読まない）。そのため、deny の後に AskUserQuestion で確かめて承認を得ても、同じ操作がまた deny になる。回答を入れる修正は ccgate 側で行う
- `Bash(git -C*)` は `permissions.deny` で止めている（今のリポジトリで不要な `-C` を付けるのを止めるため。#400）。ccgate より前に Claude Code が止めるので、ccgate のログには残らない。理由を返さないと、別のリポジトリで読むだけの git まで止まったのを見て、リポジトリをまたぐ作業そのものが禁止されていると読み違えるので、cc-deny-hint で `cd <repo> && git …` を使うよう伝えている
- `CCGATE_CROSS_REPO=1` で起動したセッションは、このルールを外し、ソース置き場（`~/repos/*` など）のリポジトリへの読み書きを今のリポジトリと同じに扱う。ほかの deny（Git Destructive、Out-of-Repo Deletion など）は残る
- `CCGATE=0` で起動したセッションは ccgate を呼ばず、Claude Code の通常の確認に戻る（`settings.jsonnet` の PermissionRequest の hook）
- Git Destructive は、ユーザーがその操作を明示的に頼んだと recent_transcript から分かれば allow（Claude のみ。Codex は transcript が無いので fallthrough のまま）
- 素の jsonnet（CI の評価）には `env` の native が無く `std.native` が null を返すので、そのときは無効として評価する。切り替えの確認は、一時 HOME に設定を置いて本物の ccgate に読ませ、ログのシステムプロンプトでルールの有無を見る

### book-to-skill（第三者 skill の uv 加工版）

`dot_claude/skills/book-to-skill/` は [virgiliojr94/book-to-skill](https://github.com/virgiliojr94/book-to-skill)（MIT）を固定 commit で取り込んだもの。本や文書（PDF / EPUB / DOCX / HTML / Markdown など）からテキストを抽出し、章ごとのファイルを持つ skill を生成する。chezmoi が `~/.claude/skills/book-to-skill/` に配り、`/book-to-skill <path>` で呼ぶ。取り込んだ commit・取得日・改変点は SKILL.md の frontmatter のコメントにある。

- 取り込んだのは実行に要るファイル（SKILL.md、LICENSE.md、`scripts/extract.py`、`book_to_skill/`、`tools/scan_generated_skill.py`）だけ。tests・docs・`pyproject.toml` は入れていない。`pyproject.toml` を置くと Renovate の pep621 manager（既定で `pyproject.toml` に一致）が拾う
- Python のコードは未改変。SKILL.md だけ、Python の入口を `uv run --no-project --no-config --python 3.13 … python3 -I` に、`extract.py` の探索を `${CLAUDE_SKILL_DIR}` に置き換えた。上流は `python3` を直接呼び、足りない抽出器を実行中の Python に `pip install` で入れようとするため。`--install-missing no` を渡して、スクリプト自身にも pip を呼ばせない。`${CLAUDE_SKILL_DIR}` は Claude Code の置換変数なので、この版は Claude Code 専用
- 抽出器の依存は `--with` で渡す。上流の extras の `all` から docling を除いたもの（pypdf / pdfminer.six / pdf-inspector / ebooklib / beautifulsoup4 / python-docx / striprtf / trafilatura）で、docling は PyTorch を引くので technical mode のときだけ足す。版は固定せず、`--exclude-newer "24 hours"` で直近 24 時間に上がったファイルを候補から外す（Renovate の `minimumReleaseAge` と同じ 24 時間）。Python 3.13 で Linux x86_64 / macOS arm64 とも wheel だけで解決できることは `uv pip compile --only-binary :all:` で確認した
- `-I` は `PYTHONPATH` とカレントディレクトリを `sys.path` から外すため（snowx と同じ問題を避ける）。スクリプトは自分の置き場を `sys.path` に足すので `book_to_skill` は import できる。`-I` の下でも `--with` の依存が import できることは確認した
- 生成された skill は上流の既定どおり `~/.agents/skills/<slug>/` に書かれ、`~/.claude/skills/<slug>` に symlink が張られる。`dot_claude/skills` は `exact_` ではないので chezmoi はこれらを消さない。生成物は chezmoi の管理外
- 更新は手動。上流の新しい commit から同じファイルを取り直し、frontmatter のコメントにある改変を当て直して、commit SHA と取得日を書き換える。上流には悪意ある再アップロード（`Leutenegger/book-to-skill`）が出たことがある（上流の SECURITY-NOTICE.md）ので、取得元は `virgiliojr94/book-to-skill` に限り、Python の差分は読んでから取り込む

### Go の JSON 処理

コード・テストとも `encoding/json/v2` を使用する。raw JSON は `encoding/json/jsontext.Value`、JSONL は `jsontext.Encoder` と `json.MarshalEncode` を使う。Go 1.27.1 で利用でき、追加の外部依存は持たない。v1 import への戻りは `go/cmd/cc-statusline/jsonv2_test.go` が検出する。既存プロトコルの入力・出力の互換性は局所的な option とテストで確認し、新規コードへ一律の寛容な option を付けない。

### 自動生成ファイル一覧

| ファイル | 生成元 | 生成方法 |
|---------|--------|---------|
| `mise.lock` | `.mise.toml` | `task mise:lock` |
| `dot_config/mise/mise.lock` | `dot_config/mise/config.toml` | `task mise:lock` |
| `dot_local/bin/executable_mise` | `.mise-bootstrap-version` | `task mise:bootstrap` |
| `.github/workflows/actions.lock` | `.github/workflows/*.yaml` の `uses:` | `gh-actions-lock`（Renovate の PR では Renovate が実行する） |

### chezmoi apply 時の自動管理ファイル

| ターゲットファイル | 生成元 | 方式 |
|------------------|--------|------|
| `~/.claude/settings.json` | `dot_claude/settings.jsonnet` | jsonnet 全体生成（run_onchange） |
| `~/ccgate.libsonnet` | `ccgate.libsonnet` | Claude/Codex 共通の ccgate ルール |
| `~/.gemini/antigravity-cli/settings.json` | `dot_gemini/antigravity-cli/settings.jsonnet` | jsonnet 全体生成（run_onchange） |
| `~/.gemini/antigravity-cli/mcp_config.json` | `dot_gemini/antigravity-cli/mcp_config.jsonnet` | jsonnet 全体生成（run_onchange） |
| `~/.claude.json` | `modify_dot_claude.json` | chezmoi modify テンプレート（差分適用） |
| `~/.codex/config.toml` | `dot_codex/modify_config.toml` | chezmoi modify テンプレート（差分適用） |
| `~/.codex/ccgate.jsonnet` | `dot_codex/ccgate.jsonnet` | Codex PermissionRequest 補助判定ルール |
| `~/.config/gh/config.yml` | `dot_config/private_gh/modify_private_config.yml` | chezmoi modify テンプレート（`expiring_credentials` の行だけ書き換え） |

`~/.claude.json`・`~/.codex/config.toml`・`~/.config/gh/config.yml` はツールが自動的に書き込むため、jsonnet で全体生成せず modify テンプレートで管理対象キーのみ差分適用する。

`~/.config/gh/config.yml` は `expiring_credentials: enabled` だけを管理する。gh（2.103.0 から）の期限付きのトークン（手元ではアクセストークンが 8 時間で、refresh トークンで自動更新される）を、`gh auth login` に `--expiring` を付けなくても求めるため。既定は `disabled` で、付け忘れると期限の無いトークンを求める。`gh auth login --help` のとおり要求であって保証ではなく、実際に期限付きになるかは `gh auth status` の `Expiring token that gh refreshes automatically` で確かめる。refresh トークンがサーバーに拒否されると gh は保存したトークンを消すので、ログインが消えたら `gh auth login` をやり直す。gh が書いたコメントと並びを残すため、YAML として読み直さずにトップレベルの `expiring_credentials:` の行を書き換え、無ければ末尾に足す。`hosts.yml` など同じディレクトリのほかのファイルは管理しない。ディレクトリは `private_` で 0700、ファイルは 0600（gh が作ったときは 0751 / 0600）。

確認なしで実行してよい MCP のツールは `.chezmoidata/mcp-auto-approve.yaml` にまとめてある。`dot_claude/settings.jsonnet` は `std.parseYaml(importstr ...)` で読んで `permissions.allow` を作り、`dot_codex/modify_config.toml` は chezmoi のテンプレートデータとして読んで `tools.<name>.approval_mode = "approve"` を作る。MCP サーバーがツールを改名すると古い名前は黙って効かなくなるので、ツール名は実際のサーバーが公開している名前に合わせる。

### Claude Code カスタムマーケットプレイス

dotfiles リポジトリ自体がカスタムマーケットプレイス (`tak848-plugins`) として機能する。MCP サーバーと mod（`hooks/hooks.json` の `modules` で読み込む TypeScript のプラグイン。`agent-row` が例）は `claude-plugins/` 配下にプラグインとして定義。

| ファイル | 役割 |
|---------|------|
| `.claude-plugin/marketplace.json` | マーケットプレイス定義 |
| `claude-plugins/{name}/.claude-plugin/plugin.json` | プラグインメタデータ |
| `claude-plugins/{name}/.mcp.json` | MCP サーバー設定 |
| `claude-plugins/{name}/hooks/hooks.json` | mod の hooks module（`modules`）。テストは同じプラグインの `*.test.ts` |
| `dot_claude/settings.jsonnet` の `extraKnownMarketplaces` | マーケットプレイス登録 |
| `dot_claude/settings.jsonnet` の `enabledPlugins` | プラグイン有効化 |

`marketplace.json` のエントリと各 `plugin.json` には `version` を書かない。書くとその値で固定され、中身を変えても `claude plugin update` が更新しない（公式 docs plugins/loading "Versions and updates"）。書かなければ install 時点のマーケットプレイス（このリポジトリ）の HEAD の commit SHA が version になり（plugin ディレクトリを最後に変えた commit ではない。隔離した `CLAUDE_CONFIG_DIR` で確認）、50 のスクリプトの `claude plugin update` が変更を取り込む。このマーケットプレイスは auto-update が既定で無効なので、update が走るのは 50 が実行されたときだけ。`claude plugin validate` は version が無いと warning を出すので、CI は `--strict` を付けずにエラーだけで落とす（`--strict` は icon や privacy policy URL の欠如でも落ちる）。

#### Claude Security（uv 専用のローカル加工版）

`security-uv@tak848-plugins` だけを使い、公式版とは二重導入しない。`claude-` は第三者プラグインの予約プレフィックスなので、生成 manifest と内部の namespace も `security-uv` に揃える。本体は公開 repo に vendor せず、`go/cmd/cc-claude-security-source` が `anthropics/claude-plugins-official` の固定 SHA `ea10b213686c90bb1984b2016937310e05336cf3` から `plugins/claude-security/` を取得・加工する。取得したコード・setup・hooks は生成時には実行せず、LICENSE/NOTICE は保持する。

- command source は `"$HOME/.claude/bin/cc-claude-security-source"`（timeout 180 秒、mode `copy`）。`run_onchange_after_45-build-statusline.sh.tmpl` がバイナリをビルドし、50 のスクリプトが user scope にインストールする。両スクリプトは生成処理のソース変更も検知する
- command source の version は生成物の内容のハッシュで決まる（manifest に version があれば `<version>-<ハッシュ>`。marketplace エントリの version は無視される。公式 docs plugins/loading "How Claude Code computes the version"）。生成 manifest に上流の version を残しても更新は止まらない。導入済みへの install は command を実行せず、セッションごとの再実行は有効なプラグインにしか走らないので、既定で無効な security-uv を更新するのは 50 の `claude plugin update security-uv@tak848-plugins` だけ
- catalog と生成 manifest の `defaultEnabled: false` で初回無効にする。settings に強制的な false は追加せず、必要なときだけ明示的に有効化する
- プラグインが管理する Python の入口は `uv run --no-project --no-config --python 3.13 python3` に統一し、直呼びへの fallback はしない。保証範囲はプラグイン内の入口であり、スキャン先の任意 repo の make/shell 内部まで保証するものではない
- pin や変換処理を更新するときは `go test ./go/...` に加え、専用一時ディレクトリで固定 SHA の実データの取得・変換だけを検証する。hook/manifest の JSON、Python 直呼びの残存、初回無効を確認し、スキャン・実環境への install/enable や chezmoi update/apply は検証として実行しない

### chezmoi apply 時の自動実行スクリプト

`chezmoi apply` 時にターゲットディレクトリで実行されるスクリプト。リポジトリ内にはファイルを生成しない。

| スクリプト | トリガー | 処理 |
|-----------|---------|------|
| `run_once_before_00-install-essentials.sh.tmpl` | 初回のみ | Homebrew, zinit, cursor-agent インストール |
| `run_onchange_after_10-mise-install.sh.tmpl` | `config.toml` 変更時 | `mise install --locked`（lock を書き換えない） |
| `run_onchange_after_12-zsh-completions.sh.tmpl` | pup / task / temporal / gh / mise のバージョン変更時（stdin が端末の apply のみ） | 各ツールの zsh 補完を `~/.local/share/zsh/completions/` に書き出して zcompile |
| `run_onchange_after_15-azure-cli-python.sh.tmpl` | azure-cli / uv のバージョン変更時 | Azure CLI のランチャー（`libexec/bin/az`）の `PY_VER` が示す Python を uv で入れ、`AZ_PYTHON` が指すリンク `az-python` を張り替える |
| `run_onchange_after_30-install-packages.sh.tmpl` | `packages.yaml` 変更時 | `brew install`（macOS） |
| `run_onchange_after_40-generate-jsonnet.sh.tmpl` | jsonnet ファイル変更時 | jsonnet → JSON 生成（`~/.claude/settings.json`, `~/.gemini/antigravity-cli/{settings,mcp_config}.json`） |
| `run_onchange_after_45-build-statusline.sh.tmpl` | Go ソース変更時 | `~/.claude/bin/` と `~/.codex/bin/` へ Go バイナリをビルド |
| `run_onchange_after_50-claude-plugins.sh.tmpl` | プラグイン定義変更時 | `claude plugin marketplace update` + `install` + `update` |
| `run_once_after_61-remove-misdeployed-files.sh.tmpl` | 初回のみ | `.chezmoiignore` の誤りで配布されていたファイル（`~/REVIEW.md`、配布先の jsonnet ソース等）を削除 |

run_ スクリプトは、必要なツールが見つからないときや処理に失敗したときに非ゼロで終える。警告だけ出して exit 0 で抜けると chezmoi は成功として記録し、スクリプトの内容が変わるまで再実行しない。非ゼロで終えれば次の apply で再試行される。

条件によって飛ばしたい run_ スクリプトも、同じ理由でスクリプトの中で判定して exit 0 しない。`.chezmoiignore` のテンプレートで外せば、その回は実行も state の記録もされず、条件が満たされた次の apply で実行される（chezmoi 2.74.0 の隔離環境で確認）。12 の zsh 補完は対話シェルでしか使わないので、stdin が端末でない apply（リモート環境で install.sh を流すとき等）では `stdinIsATTY` で外している。pup の補完の生成と zcompile に時間がかかり、リモート環境のセットアップがタイムアウトしていたため。CI の `chezmoi execute-template < <file>` では stdin がファイルなので `stdinIsATTY` は常に false で、`--stdinisatty` も 2.74.0 では効かない。そのため run_ スクリプトの中身を `stdinIsATTY` で分岐すると、CI の shellcheck と `zsh-startup.yaml` の補完生成が空の描画結果を相手にすることになる。

### Chezmoi ファイル命名規則

| プレフィックス | 展開先 | 例 |
|--------------|--------|-----|
| `dot_` | `~/.` | `dot_zshrc.tmpl` → `~/.zshrc` |
| `executable_` | 実行権限付与 | `executable_mise` → `mise` (+x) |
| `.tmpl` | テンプレート展開 | OS/アーキテクチャ分岐 |
| `modify_` | 既存ファイルを差分適用 | `modify_dot_claude.json` → `~/.claude.json` |
| `run_once_before_*` | 初回のみ実行 | Homebrew インストール |
| `run_onchange_after_*` | ファイル変更時実行 | mise install |

### 自動更新ワークフロー（Renovate + GitHub Actions）

| ワークフロー | トリガー | 処理 |
|-------------|---------|------|
| `ci.yaml` | push | ツールの導入確認、mise の lock が今の mise の `mise lock` の結果と一致するか（Ubuntu のみ）、Go のテストと lint（gofmt / golangci-lint、設定は `.golangci.yml`）、シェルスクリプト・描画した run_ スクリプト・workflow の lint（shellcheck / actionlint）、zsh の構文（macOS のみ）、jsonnet の評価、`task check`（自動生成ファイルの diff）、`actions.lock` の検証（`gh-actions-lock --verify`、Ubuntu のみ）、chezmoi テンプレートの描画 |
| `lockfiles-and-checksums.yaml` | push（`.mise.toml` / `.mise-bootstrap-version` / `dot_config/mise/config.toml` 変更時、`main` / `lazy-lock-update` ブランチを除く） | `mise lock`（ルート + `dot_config/mise/`）→ `fill-lockfile-checksums.sh` を Renovate PR ブランチへ commit |
| `mise-bootstrap.yaml` | push（`.mise-bootstrap-version` 変更時） | `mise generate bootstrap` |
| `lazy-lock.yaml` | nvim 設定変更 / 週次 cron | Lazy.nvim lockfile 更新（PR 作成 or Renovate PR へコミット） |
| `zsh-startup.yaml` | PR（zsh の設定・mise の設定の変更時）/ 手動 | macOS と Linux で zsh の起動時間を測り、時間のかかっている箇所とあわせて job summary（Markdown）と PR artifact（「zsh の起動時間」。HTML）に出し、PR のコメントからリンクする（合否は判定しない。コメントは 1 件を書き換える） |

`fill-lockfile-checksums.sh` は、`mise lock` では checksum が埋まらないツールを補う。mise は backend が checksum を供給できる場合しか lockfile に書き込まないため、`http` backend のツールや aqua-registry 側に checksum 定義が無いパッケージ（`anthropics/claude-code`, `tamasfe/taplo`, `aws/aws-cli`, `http:grok`, `http:opencode`, `http:op`）は url だけが残り、install 時の整合性検証が働かない。そこで実アーティファクトを取得して sha256 を計算し、lockfile に追記する。checksum のあるエントリは触らないので冪等。アーティファクトを丸ごとダウンロードする都合上、対象が増えるほど CI 時間は延びる（現状で合計 2 GB 強）。

lockfile / bootstrap / lazy-lock の再生成は外部のコード（mise lock の依存解決、Lazy のプラグインの build hook など）を動かすので、書き込みできる GitHub App token を作る前の step で行い、commit の step でだけ App token を使う。GITHUB_TOKEN は読み取りに絞る（lazy-lock の週次 PR の作成だけ書き込みを付ける）。checkout は push 時点の SHA ではなくブランチの先頭を取り、token を `.git/config` に残さない。`commit-via-graphql.sh` は再生成をしない。生成中に別の commit でブランチの先頭が進んで commit が拒否されたら、新しい先頭を取り直し、その間に `FILES` が変わっていなければ生成物を新しい先頭に載せ直して commit する。`FILES` が変わっていれば上書きせずに異常終了する。生成の入力を変える push は paths に当たってその workflow を起動し、古い run を止めて新しい先頭から作り直す。concurrency の group は workflow ごとに分ける。group を共有すると待機できる run が 1 件だけなので、別 workflow の待機中の run が取り消され、生成物だけの commit では起動し直さない。待機枠を増やす `concurrency.queue: max` は actionlint（1.7.12）が未知のキーとして弾くので使わない。週次の lazy-lock PR はブランチの push だけを App token で行う（GITHUB_TOKEN の push では `ci.yaml` が起動せず、必須チェックが付かない）。

### GitHub Actions の workflow lockfile（actions.lock）

`.github/workflows/actions.lock` は GitHub の workflow dependency lockfile（2026-10 から public preview）で、[gh-actions-lock](https://github.com/github/gh-actions-lock) が生成する。この repo の workflow は全部 lockfile に入れてある（onboard 済み）。onboard した workflow では、GitHub Actions が lockfile に記録した commit で action を実行し、タグが付け替えられても記録した commit を使う。lockfile に無い action を使うと job が起動時に落ちる（公式 docs concepts/security/workflow-dependency-lockfiles）。

- `uses:` は full semver のタグ（`actions/checkout@v7.0.1`）で書く。gh-actions-lock は SHA で固定した `uses:` をタグに書き換えるので、Renovate の `helpers:pinGitHubActionDigestsToSemver` は外した（残すと digest に固定する PR が立ち、その PR の中で Renovate が実行する gh-actions-lock が digest をタグに戻す）。commit SHA と元の repo の ID（`owner_id` / `repo_id`）は lockfile に残る。repo の "Require actions to be pinned to a full-length commit SHA" policy を有効にしても、onboard した workflow は lockfile で満たす（Renovate の docs の github-actions manager）。この repo では無効のまま。`v7` や `main` のような動くタグ・ブランチを古い commit に戻す変更は gh-actions-lock が検出しないので、使わない（gh-actions-lock の README の Limitations）
- Renovate が action を上げる PR では、Renovate が自分で gh-actions-lock を実行し、同じ commit で lockfile も書き換える（Renovate の github-actions manager の "GitHub Actions lockfile"。experimental）。lockfile が既に追っている workflow と action だけを書き換え（`--no-onboard`）、新しい workflow は onboard しない。Mend Cloud の Renovate（`renovate[bot]`）でも動くことは、他の repo の PR で確かめた（2026-11-06 の swallowarc/porker2#144 など）
- Renovate は branch に入る更新が全部 `skipArtifactsUpdate` のときだけ artifact を作らず、1 つでも外れると branch の全部の package file で作る（docs の `skipArtifactsUpdate` の note）。github-actions の更新は actions.lock の artifact が要るので skip できない。`group:allNonMajor` の一括 PR に mise の config の更新と同居すると mise の artifact（`mise lock`）まで作られて落ちるので、github-actions の minor / patch は `github-actions` の group で別の PR にしている。`jdx/mise-action` だけは `mise` の group で `.mise-bootstrap-version`（regex manager。artifact を持たない）と同じ PR に入る
- Renovate が使う gh-actions-lock の版は `.github/renovate.json5` の `constraints.ghActionsLock` で `.mise.toml` の版にそろえている。書かないと Renovate の既定の版（Renovate の release で上がる）が使われる。`constraints.ghActionsLock` は regex manager で拾い、`.mise.toml` の `aqua:github/gh-actions-lock` と同じ `gh-actions-lock` の group で上げる（どちらも `skipArtifactsUpdate`。mise.lock は lockfiles-and-checksums.yaml が作る）
- workflow を足したときや `uses:` を手で変えたときは、repo の root で `gh-actions-lock` を実行して、書き換わった workflow と lockfile をまとめて commit する。lockfile は手で編集しない。`--accept-moved`（upstream の履歴が書き換わって、記録した commit がタグから辿れなくなったときに使う）は、upstream を確かめてから手で使う
- gh-actions-lock は `.mise.toml` の `aqua:github/gh-actions-lock` で入れる（gh の extension としては入れていないので、`gh actions-lock` ではなく `gh-actions-lock` と打つ）。上流の手順は `gh extension install github/gh-actions-lock --pin <tag>` だが、mise で入れると mise.lock に checksum と provenance（GitHub の artifact attestation）が残り、Renovate の mise manager で版を追える。aqua-registry の定義が asset（`darwin-arm64` のような OS 名と arch だけの名前）を `gh-actions-lock` という名前で入れる
- ci.yaml の `Verify actions.lock`（Ubuntu のみ）が `gh-actions-lock --verify` を実行する。lockfile に入っていない workflow や action、使われていないエントリ、記録した commit がタグから辿れなくなったもの（タグの付け替え）で落ちる。workflow を足して `gh-actions-lock` を忘れると、ここで落ちる（一時的な workflow を足して確かめた）
- gh-actions-lock はリリースから日の浅いタグに、Dependabot の `cooldown` が無いという warning を出す（Dependabot の設定を読む。v0.2.0 のリリースノート）。Renovate の `minimumReleaseAge`（24 時間）を設定していても出るが、warning では落ちない
- lockfile は reusable workflow の呼び出し（`jobs.<id>.uses`）・container image・ローカルの action（`uses: ./…`）を固定しない。今の workflow はどれも使っていない。public preview なので、lockfile の書式・gh-actions-lock の挙動・Renovate の対応は変わりうる

### zsh 設定の読み込み順序

```
~/.zshenv      # PATH, 環境変数（非インタラクティブ含む）
~/.zprofile    # mise shims（IDE 連携用）
/etc/zshrc     # macOS のシステム設定。HISTFILE / HISTSIZE=2000 / SAVEHIST=1000 を代入する
~/.zshrc       # インタラクティブ設定、プラグイン、エイリアス
~/.zshrc.local # マシン固有設定（Git 管理外）
```

- 履歴の変数（`HISTFILE` / `HISTSIZE` / `SAVEHIST`）は `.zshrc` に置く。`.zshenv` に置くと macOS の `/etc/zshrc` に上書きされ、履歴が 1000 件に切り詰められる（#309 で `.zshenv` に移して実際に起きた）
- 出力の大きいコマンドを `.zshrc` で `eval` しない。出力は起動のたびに構文解析される（pup の補完 3.7MB の eval で起動に 10 秒かかっていた）。補完なら `run_onchange_after_12-zsh-completions.sh.tmpl` のように apply 時にファイルへ書き出して zcompile し、`.zshrc` では `compdef` で登録する
- `.zshrc` で `eval "$(<コマンド>)"` を増やさない。小さい出力でもコマンドの起動だけで 1 つあたり数〜60 ms かかる。補完は上と同じく apply 時に書き出す。init 系（direnv / starship / fzf / zoxide）は `.zshrc` の `_zshrc_cached_init` が `$XDG_CACHE_HOME/zsh/init/` にキャッシュし、キー（PATH 上のパス・実体のパスと mtime・引数・呼び出し側が足す文字列）が変わったときだけ作り直す。出力を左右する環境変数や設定ファイルは必ずキーに入れる（zoxide は `_ZO_ECHO` / `_ZO_RESOLVE_SYMLINKS`）。`mise activate` は出力にその時点の PATH が焼き込まれるのでキャッシュしない
- `brew shellenv` は `.zprofile` に apply 時の出力を埋め込む。brew は PATH が `<prefix>/bin:<prefix>/sbin` で始まっていると何も出さないので、テンプレートでは PATH を固定して呼ぶ
- `compinit` の再構築判定は glob qualifier を配列への代入で評価する。`[[ ]]` の中ではファイル名生成が起きない（`(#q...)` は extended_glob が要る）。full の `compinit` は fpath が変わらなければ `.zcompdump` を書き直さないので、成功したら `touch -c` で mtime を更新する（compaudit が安全でないディレクトリを見つけて中断したときに touch で空の dump を作ると、以降の `compinit -C` で compdef すら定義されなくなる）
- 起動時間は `zsh-startup.yaml`（計測専用で合否を判定しないワークフロー。required ではない）が macOS と Linux で測り、時間のかかっている箇所とあわせて job summary（Markdown）と PR artifact（「zsh の起動時間」。HTML で、commit には紐付けない）に出し、PR のコメントからリンクする。HTML は `measure-zsh-startup.zsh --html` が OS ごとに書いた断片を `.github/scripts/render-zsh-startup-report.sh` が 1 つにまとめる。PR のコメントは 1 件だけで、push のたびに書き換える（編集は通知されない）。手元では `.github/scripts/measure-zsh-startup.zsh` で同じ計測ができる

## Conventions

- コミットメッセージは日本語、`feat:`, `fix:`, `chore:` などのプレフィックス必須
- PR タイトルも日本語、`feat:`, `fix:`, `chore:` などの Conventional Commits プレフィックス必須。`[codex]` / `[claude]` のような agent 名プレフィックスは付けない
- Renovate PR への push には GitHub App Token が必要（GITHUB_TOKEN では不可）
- 自動生成ファイルは手動編集しない（`task` または Renovate ワークフローで自動更新）

### このリポジトリで作業するエージェントへの厳守事項

- **変更が一段落したら、確認を待たず commit → push → draft PR まで一気に完遂する**（commit で止めない）。PR は draft で作成する
- `git commit` の前に必ず現在のブランチを確認する（`git branch --show-current`）。plan mode から戻った後や PR マージ後は main に戻っている可能性が高い
- main に直接 commit しない。main から新しいブランチを切る。push の前にリモートブランチの状態を確認する（`git ls-remote` 等）。マージ済みブランチには push しない・不要なリモートブランチを散らかさない
- ユーザーが別 repo / 機構を参照したら、default branch だけで「無い」と判断せず `git branch -a` / `git log --all` で他ブランチも確認してから答える
- **要求スコープを厳守する。** ユーザーが「A の代替として B を作る」等と明示したら、その範囲だけに絞る。隣接レイヤー（前段・後段・類似機能）の改修を勝手に計画へ足さない。関連改善は本線の計画を立てた上で別途質問する
- **環境を直接変更しない。** 変更は必ずこの repo のソース（`dot_` プレフィックス付きファイル等）を編集し、PR 経由で行う。`~/.local/share/chezmoi` 等の repo 外パスや、`~/.claude/` `~/.codex/` `~/.config/` 等のターゲットファイルを直接書き換えてはならない。環境への適用は `chezmoi update` に委ねる（remote main が single source of truth）
- **chezmoi ソースを編集する。** `~/.claude/CLAUDE.md` 等のターゲットではなく `dot_claude/CLAUDE.md` 等のソースを編集する。ターゲットを直接編集しても `chezmoi update` で上書きされ、PR にも含められない
- **ツール導入手段として Homebrew を提案しない**（`packages.yaml` への追加・`brew install` を選択肢に挙げない）。mise（aqua / github / go / npm / pipx / conda / http backend）で完結させる。aqua CLI は repo ごとの aqua.yaml 用で、グローバルのツールを aqua で入れない
- Python 製 CLI でバイナリ配布が無いものは mise の `pipx` backend で入れる（uv が入っていれば mise は内部で uv を使う）。Renovate の mise manager が PyPI datasource として追える。lockfile revision 2 では依存グラフの install に mise の `python` が使われるので、`install_env` で Python を選ぼうとしない（効かない）。対応する Python の版は、そのツールの依存に wheel があるかで確かめる
- mise にツールを追加する際、`mise search` / `mise registry` で見つからなくても [aqua-registry](https://github.com/aquaproj/aqua-registry/tree/main/pkgs) に定義があれば `"aqua:<registry path>" = "<version>"` で追加できる（Renovate 自動更新・checksum 検証に乗る）。`http` backend で URL を手書きするのは aqua-registry にも無い最終手段のみ
- 上流がバイナリを配らず（ソースの tarball だけ）、aqua-registry にも無いツールは、conda-forge にビルドがあれば `"conda:<package>"` で入れる（`conda:rsync` が例）。mise がパッケージと依存を解決し、`mise lock` が依存ごと URL と checksum を書く。Renovate の mise manager も conda datasource で追える。conda-forge に無いプラットフォーム（`mise lock` の `-p` にある windows-x64 など）は `os` で外す。上流がバイナリを配っていても、サーバー込みで大きく http backend での維持（Renovate の regex manager、`fill-lockfile-checksums.sh` での全ダウンロード）が重いもの（`conda:mysql-client`）も conda で入れる
- mise に追加するツールは、config.toml の lazy tools の節にある例外に当たらなければ `lazy = true` にし、`lazy_bins` に直接実行するコマンド名を全部書く（プラットフォーム名の付いた別名は除く）。名前はツールを入れた後に `mise bin-paths <backend>:<tool>` の中身で確かめる
- 例外として、aqua-registry 側の定義が `type: http`（GitHub リリースではなく独自ホスティング配布）で `repo_owner` / `repo_name` を持たないパッケージは `aqua:` で追加しない。mise の aqua backend が lockfile 生成のたびに GitHub のタグ取得を試みて必ず失敗し警告を出すうえ、[Renovate の mise manager も aqua の http パッケージを抽出対象外にしている](https://docs.renovatebot.com/modules/manager/mise/#limitations)ため更新も効かない。この場合は mise の `http` backend で URL を直接指定する（`dot_config/mise/config.toml` の `[tools."http:grok"]` / `[tools."http:op"]` が例）。`repo_owner` / `repo_name` を持つ `type: http` のパッケージ（aws/aws-cli）は警告が出ず、http backend では扱えない macOS の .pkg も aqua backend なら展開できるので `aqua:` で入れ、Renovate 用に regex manager を足す（`.github/renovate.json5`）
- 環境変数（API key 等）の置き場所を勝手に特定ファイル（`.zshrc.local` 等）に指定しない。置き場所はユーザーに委ねる（エラーメッセージやコメントにも特定ファイル名を書かない）
- `~/.codex/config.toml` 等の modify テンプレート（`dot_codex/modify_config.toml`）は、出力で再出力しないキーを `chezmoi apply` 時に削除する。ツールが書き込む既存キー（`projects` / `notice` / `hooks.state` 等）は保持ブロックに追加すること
