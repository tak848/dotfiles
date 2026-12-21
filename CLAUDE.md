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

## Architecture

### サブシステムの説明（`.claude/rules/`）

サブシステムごとの設計の判断と、確かめた結果は `.claude/rules/` に分けてある。各ファイルは、frontmatter の `paths` に当たるファイルを Read / Edit / Write したときと、Bash で 1 ファイルを cat / head / tail / sed -n / grep したときに読み込まれる（Claude Code 2.1.288 / 2.1.293 から）。当たるファイルを開かずにそのサブシステムを扱うとき（設計の相談、この repo の PR に PR artifact を出すときなど）は、そのファイルを直接読む。新しいサブシステムの説明も、`paths` を付けてここに足す。このファイルには、どの作業でも要ることだけを書く。Codex はこのファイルも `.claude/rules/` も読み込まず `AGENTS.md` だけを読むので、`AGENTS.md` からこの 2 つを自分で読むよう案内している（Codex 0.178.0 には `paths` のような読み分けが無い）。

| ファイル | 扱うこと |
|---|---|
| `mise.md` | 配布先の `mise install --locked` と lock の鮮度、mise.lock の sidecar、lazy tools |
| `worktree.md` | AI が作る worktree と、起動時の permission mode |
| `codex-models.md` | claudex / claudep / gpt-review / codexp（Codex のモデルを使う起動の仕方） |
| `snowx.md` | snowx（Snowflake CLI を `PYTHONPATH` 無しで起動する） |
| `pr-artifact.md` | PR artifact（gh pr-artifact の入れ方、API、commit への紐付けと一覧の見え方） |
| `cmux-hook.md` | cmux の Feed の hook（cmux-hook-cli） |
| `statusline.md` | cc-statusline と、subagent の行を描く agent-row の mod |
| `stop-gate.md` | Stop ゲート（cc-stop-gate / cc-push-guard） |
| `tts.md` | 読み上げ（cc-stop / cc-notification / codex-notification） |
| `narration-check.md` | 途中の text の要約検出（cc-narration-check）と、`dot_claude/CLAUDE.md` に何を書くか |
| `phrase-check.md` | 避ける言い回し（比喩の動詞と直訳の語）の検出（cc-phrase-check と Stop ゲート） |
| `deny-hint.md` | cc-deny-hint |
| `ccgate.md` | ccgate の切り替え（`CCGATE_CROSS_REPO` / `CCGATE`） |
| `book-to-skill.md` | book-to-skill（第三者 skill の uv 加工版） |
| `yomiyasu.md` | yomiyasu（日本語を推敲する第三者 skill の uv 加工版） |
| `go.md` | Go の JSON 処理 |
| `plugins.md` | カスタムマーケットプレイスと Claude Security |
| `github-actions.md` | 自動更新ワークフロー（Renovate + GitHub Actions）と actions.lock |
| `zsh.md` | zsh の設定の読み込み順と起動時間 |
| `macos-bootstrap.md` | macOS のパッケージ（Homebrew の formula / cask）と設定を mise bootstrap で入れる仕組み |

### ツール管理の構成

```
~/.local/bin/mise (bootstrap スクリプト)
  └─ mise (統合ツール管理)
       ├─ ランタイム管理: go, node, pnpm (core backend)
       ├─ CLI ツール管理: fzf, ripgrep, starship, etc. (aqua backend)
       ├─ 独自ホスティング配布のツール: grok, opencode v2, 1Password CLI (http backend)
       ├─ Python 製 CLI: snowflake-cli (pipx backend / 内部で uv。Python は mise の python 3.13、shims からは除外)
       ├─ conda-forge のビルドを使う CLI: rsync, mysql-client, poppler / ffmpeg / libvips (macOS のみ) (conda backend)
       ├─ npm グローバルパッケージ
       ├─ aqua CLI (github backend。repo ごとの aqua.yaml 用)
       └─ mise bootstrap (macOS のみ): Homebrew の formula / cask と macOS の設定 (dot_config/mise/conf.d/macos.toml)
```

- **mise** (`dot_config/mise/`, `dot_local/bin/executable_mise`): ランタイム、CLI ツール、npm パッケージの統合管理。bootstrap 方式でインストール
- **Homebrew**: 本体（brew コマンド）は入れない。`[tools]` で入れられない macOS の formula / cask（GUI アプリ、pkg、Homebrew にしか無いもの）は `dot_config/mise/conf.d/macos.toml` の `[bootstrap.packages]` に `brew:` / `brew-cask:` で書き、mise bootstrap が /opt/homebrew と /Applications に入れる。macOS の設定（`defaults write` 相当）も同じファイルに書く。詳しくは `.claude/rules/macos-bootstrap.md`
- **aqua**: グローバルのツールには使わない。仕事の repo などにある repo ごとの aqua.yaml のために、aqua CLI を mise で入れ、`AQUA_ROOT_DIR` と aqua の bin を PATH に置いている（zsh は `.zshenv`、bash のログインシェルと run_ スクリプトは `path-setup.tmpl`）。aqua の bin には過去に aqua で入れたツールの aqua-proxy が残り、定義する aqua.yaml が無い場所では落ちるので、どちらも mise の shims を aqua の bin より前に置く。`.zshenv` は入れ子のシェル（`zsh -c` 等）で親の並びを崩さないよう、PATH にまだ無いときだけ足す。グローバルの aqua.yaml は置かず、配布先に残る `~/.config/aquaproj-aqua/` の設定は `.chezmoiremove` で消す

### 自動生成ファイル一覧

| ファイル | 生成元 | 生成方法 |
|---------|--------|---------|
| `mise.lock` | `.mise.toml` | `task mise:lock` |
| `dot_config/mise/mise.lock` | `dot_config/mise/config.toml` | `task mise:lock` |
| `dot_local/bin/executable_mise` | `.mise-bootstrap-version` | `task mise:bootstrap` |
| `.github/workflows/actions.lock` | `.github/workflows/*.yaml` の `uses:` | `gh-actions-lock`（Renovate の PR では Renovate が実行する） |
| `dot_claude/skills/yomiyasu/` | `go/cmd/yomiyasu-vendor/main.go` が固定した上流のタグと commit | `go run ./go/cmd/yomiyasu-vendor`（Renovate の PR では `vendor-yomiyasu.yaml` が実行する） |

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

### chezmoi apply 時の自動実行スクリプト

`chezmoi apply` 時にターゲットディレクトリで実行されるスクリプト。リポジトリ内にはファイルを生成しない。

| スクリプト | トリガー | 処理 |
|-----------|---------|------|
| `run_once_before_00-install-essentials.sh.tmpl` | 初回のみ | zinit のインストール（macOS は cursor-agent、Linux は zsh とログインシェルの変更も） |
| `run_onchange_after_10-mise-install.sh.tmpl` | `config.toml` 変更時 | `mise install --locked`（lock を書き換えない） |
| `run_onchange_after_12-zsh-completions.sh.tmpl` | pup / task / temporal / gh / mise のバージョン変更時（stdin が端末の apply のみ） | 各ツールの zsh 補完を `~/.local/share/zsh/completions/` に書き出して zcompile |
| `run_onchange_after_15-azure-cli-python.sh.tmpl` | azure-cli / uv のバージョン変更時 | Azure CLI のランチャー（`libexec/bin/az`）の `PY_VER` が示す Python を uv で入れ、`AZ_PYTHON` が指すリンク `az-python` を張り替える |
| `run_onchange_after_30-mise-bootstrap.sh.tmpl` | `dot_config/mise/conf.d/macos.toml` 変更時（macOS で stdin が端末の apply のみ） | `mise bootstrap --only packages,macos-defaults`（Command Line Tools、Homebrew の formula / cask、macOS の設定） |
| `run_onchange_after_40-generate-jsonnet.sh.tmpl` | jsonnet ファイル変更時 | jsonnet → JSON 生成（`~/.claude/settings.json`, `~/.gemini/antigravity-cli/{settings,mcp_config}.json`） |
| `run_onchange_after_45-build-statusline.sh.tmpl` | Go ソース変更時 | `~/.claude/bin/` と `~/.codex/bin/` へ Go バイナリをビルド |
| `run_onchange_after_50-claude-plugins.sh.tmpl` | プラグイン定義変更時 | `claude plugin marketplace update` + `install` + `update` |
| `run_once_after_61-remove-misdeployed-files.sh.tmpl` | 初回のみ | `.chezmoiignore` の誤りで配布されていたファイル（`~/REVIEW.md`、配布先の jsonnet ソース等）を削除 |

run_ スクリプトは、必要なツールが見つからないときや処理に失敗したときに非ゼロで終える。警告だけ出して exit 0 で抜けると chezmoi は成功として記録し、スクリプトの内容が変わるまで再実行しない。非ゼロで終えれば次の apply で再試行される。

条件によって飛ばしたい run_ スクリプトも、同じ理由でスクリプトの中で判定して exit 0 しない。`.chezmoiignore` のテンプレートで外せば、その回は実行も state の記録もされず、条件が満たされた次の apply で実行される（chezmoi 2.74.0 の隔離環境で確認）。12 の zsh 補完は対話シェルでしか使わないので、stdin が端末でない apply（リモート環境で install.sh を流すとき等）では `stdinIsATTY` で外している。pup の補完の生成と zcompile に時間がかかり、リモート環境のセットアップがタイムアウトしていたため。この除外が入った後も、リモート環境で install.sh を流すと 12 が走ってタイムアウトした。そのとき pup は main の 3.2.3 ではなく 2.6.1 で動いていて、前の実行で clone した古いソースがそのまま使われていた（chezmoi init はソースディレクトリに repo が既にあると clone も pull もしない。2.75.0 で確認）。そのため install.sh は、init では clone だけをし、`chezmoi update` で pull してから apply する。リモート環境の stdin が端末でないことは確かめていない。install.sh は apply の前に、使うソースの commit と stdin が端末かを出す。CI の `chezmoi execute-template < <file>` では stdin がファイルなので `stdinIsATTY` は常に false で、`--stdinisatty` も 2.74.0 では効かない。そのため run_ スクリプトの中身を `stdinIsATTY` で分岐すると、CI の shellcheck と `zsh-startup.yaml` の補完生成が空の描画結果を相手にすることになる。

### Chezmoi ファイル命名規則

| プレフィックス | 展開先 | 例 |
|--------------|--------|-----|
| `dot_` | `~/.` | `dot_zshrc.tmpl` → `~/.zshrc` |
| `executable_` | 実行権限付与 | `executable_mise` → `mise` (+x) |
| `.tmpl` | テンプレート展開 | OS/アーキテクチャ分岐 |
| `modify_` | 既存ファイルを差分適用 | `modify_dot_claude.json` → `~/.claude.json` |
| `run_once_before_*` | 初回のみ実行 | zinit インストール |
| `run_onchange_after_*` | ファイル変更時実行 | mise install |

## Conventions

- コミットメッセージは日本語、`feat:`, `fix:`, `chore:` などのプレフィックス必須
- PR タイトルも日本語、`feat:`, `fix:`, `chore:` などの Conventional Commits プレフィックス必須。`[codex]` / `[claude]` のような agent 名プレフィックスは付けない
- Renovate PR への push には GitHub App Token が必要（GITHUB_TOKEN では不可）
- 自動生成ファイルは手動編集しない（`task` または Renovate ワークフローで自動更新）

### このリポジトリで作業するエージェントへの指示

- **変更が一段落したら、確認を待たず commit → push → draft PR まで一気に完遂する**（commit で止めない）。PR は draft で作成する
- `git commit` の前に必ず現在のブランチを確認する（`git branch --show-current`）。plan mode から戻った後や PR マージ後は main に戻っている可能性が高い
- main に直接 commit しない。main から新しいブランチを切る。push の前にリモートブランチの状態を確認する（`git ls-remote` 等）。マージ済みブランチには push しない・不要なリモートブランチを散らかさない
- ユーザーが別 repo / 機構を参照したら、default branch だけで「無い」と判断せず `git branch -a` / `git log --all` で他ブランチも確認してから答える
- 要求スコープを厳守する。ユーザーが「A の代替として B を作る」等と明示したら、その範囲だけに絞る。隣接レイヤー（前段・後段・類似機能）の改修を勝手に計画へ足さない。関連改善は本線の計画を立てた上で別途質問する
- 環境を直接変更しない。変更は必ずこの repo のソース（`dot_` プレフィックス付きファイル等）を編集し、PR 経由で行う。`~/.local/share/chezmoi` 等の repo 外パスや、`~/.claude/` `~/.codex/` `~/.config/` 等のターゲットファイルを直接書き換えてはならない。環境への適用は `chezmoi update` に委ねる（remote main が single source of truth）
- chezmoi ソースを編集する。`~/.claude/CLAUDE.md` 等のターゲットではなく `dot_claude/CLAUDE.md` 等のソースを編集する。ターゲットを直接編集しても `chezmoi update` で上書きされ、PR にも含められない
- ツール導入手段として Homebrew（`brew install`、Homebrew 本体のインストール）を提案しない。CLI ツールは mise の `[tools]`（aqua / github / go / npm / pipx / conda / http backend）で完結させる。`[tools]` で扱えない macOS のアプリや pkg、Homebrew にしか無い formula だけを `dot_config/mise/conf.d/macos.toml` の `[bootstrap.packages]`（`brew:` / `brew-cask:`）に書く。aqua CLI は repo ごとの aqua.yaml 用で、グローバルのツールを aqua で入れない
- Python 製 CLI でバイナリ配布が無いものは mise の `pipx` backend で入れる（uv が入っていれば mise は内部で uv を使う）。Renovate の mise manager が PyPI datasource として追える。lockfile revision 2 では依存グラフの install に mise の `python` が使われるので、`install_env` で Python を選ぼうとしない（効かない）。対応する Python の版は、そのツールの依存に wheel があるかで確かめる
- mise にツールを追加する際、`mise search` / `mise registry` で見つからなくても [aqua-registry](https://github.com/aquaproj/aqua-registry/tree/main/pkgs) に定義があれば `"aqua:<registry path>" = "<version>"` で追加できる（Renovate 自動更新・checksum 検証に乗る）。`http` backend で URL を手書きするのは aqua-registry にも無い最終手段のみ
- 上流がバイナリを配らず（ソースの tarball だけ）、aqua-registry にも無いツールは、conda-forge にビルドがあれば `"conda:<package>"` で入れる（`conda:rsync` が例）。mise がパッケージと依存を解決し、`mise lock` が依存ごと URL と checksum を書く。Renovate の mise manager も conda datasource で追える。conda-forge に無いプラットフォーム（`mise lock` の `-p` にある windows-x64 など）は `os` で外す。上流がバイナリを配っていても、サーバー込みで大きく http backend での維持（Renovate の regex manager、`fill-lockfile-checksums.sh` での全ダウンロード）が重いもの（`conda:mysql-client`）も conda で入れる
- mise に追加するツールは、config.toml の lazy tools の節にある例外に当たらなければ `lazy = true` にし、`lazy_bins` に直接実行するコマンド名を全部書く（プラットフォーム名の付いた別名は除く）。名前はツールを入れた後に `mise bin-paths <backend>:<tool>` の中身で確かめる
- 例外として、aqua-registry 側の定義が `type: http`（GitHub リリースではなく独自ホスティング配布）で `repo_owner` / `repo_name` を持たないパッケージは `aqua:` で追加しない。mise の aqua backend が lockfile 生成のたびに GitHub のタグ取得を試みて必ず失敗し警告を出すうえ、[Renovate の mise manager も aqua の http パッケージを抽出対象外にしている](https://docs.renovatebot.com/modules/manager/mise/#limitations)ため更新も効かない。この場合は mise の `http` backend で URL を直接指定する（`dot_config/mise/config.toml` の `[tools."http:grok"]` / `[tools."http:op"]` が例）。`repo_owner` / `repo_name` を持つ `type: http` のパッケージ（aws/aws-cli）は警告が出ず、http backend では扱えない macOS の .pkg も aqua backend なら展開できるので `aqua:` で入れ、Renovate 用に regex manager を足す（`.github/renovate.json5`）
- 環境変数（API key 等）の置き場所を勝手に特定ファイル（`.zshrc.local` 等）に指定しない。置き場所はユーザーに委ねる（エラーメッセージやコメントにも特定ファイル名を書かない）
- `~/.codex/config.toml` 等の modify テンプレート（`dot_codex/modify_config.toml`）は、出力で再出力しないキーを `chezmoi apply` 時に削除する。ツールが書き込む既存キー（`projects` / `notice` / `hooks.state` 等）は保持ブロックに追加すること
