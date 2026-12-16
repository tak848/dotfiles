# Global Guidelines

## Language

Always respond in Japanese(常に日本語で答えること).

# Repository Guidelines

## この repo の説明（`CLAUDE.md` と `.claude/rules/`）

この repo の詳しい説明は `CLAUDE.md` と `.claude/rules/*.md` にある。Claude Code はどちらも自動で読み込むが、Codex は読み込まないので、自分で読む。

- `CLAUDE.md` は repo 全体の説明（自動生成ファイル、chezmoi の run_ スクリプト、命名規則など）。作業を始める前に読む
- `.claude/rules/*.md` はサブシステムごとの設計の判断と確かめた結果。各ファイルの先頭の `paths` に当たるファイルを読む・変える前に、そのファイルを読む。`paths` は `grep -A12 '^paths:' .claude/rules/*.md` で一覧できる
- このファイルと食い違うときは、`CLAUDE.md` と `.claude/rules/` に従う

## Project Structure & Module Organization
- `dot_zsh/`: Zsh functions and helpers. Files use kebab-case (e.g., `git-worktree.zsh`).
- `dot_config/`: App configs managed via chezmoi (e.g., `nvim/`, `mise/`).
- `dot_zshrc.tmpl`, `*.tmpl`: Chezmoi templates rendered per host.
- `.mise.toml`, `dot_config/mise/config.toml`: Tool versions via mise; lockfiles alongside. aqua is installed by mise only for per-repo `aqua.yaml` files; no global tools are managed with aqua.
- `dot_claude/`: Jsonnet sources and generated settings for local AI tooling.
- `.github/workflows/`: CI to validate mise tools and chezmoi templates.
- `Taskfile.yaml`: Tasks to generate lockfiles, checksums, and bootstrap script.

## Build, Test, and Development Commands
- `mise install`: Install pinned CLI tools (run at repo root).
- `task`: Generate lockfiles and bootstrap script.
- `chezmoi --source . --dry-run --verbose apply`: Full local validation without mutating files. Plain `chezmoi diff` / `chezmoi apply` use the machine's own chezmoi source, not this checkout, so they say nothing about the changes here. Target machines apply the remote main with `chezmoi update`.

## Coding Style & Naming Conventions
- Shell/Zsh: 4-space indent, safe `set -euo pipefail` where appropriate, quote variables.
- Function names: short lowercase (e.g., `gwt`, `gwr`, `gwc`).
- File names: kebab-case under `dot_zsh/functions/` (e.g., `git-commit-ai.zsh`).
- Templates: keep logic minimal in `*.tmpl` (Go templates); prefer readable conditionals over cleverness.

## Testing Guidelines
- Validate templates: `chezmoi --source . --dry-run --verbose apply` before pushing.
- No unit test framework here; keep changes small and reversible.

## Commit & Pull Request Guidelines
- Commit style: Conventional Commits (e.g., `feat:`, `fix:`, `chore(deps):`, `docs:`). Example: `chore(deps): update neovim to v0.11.4`.
- PR titles must also use the same Conventional Commits prefix style (e.g., `feat:`, `fix:`, `chore:`). Do not add agent-name prefixes such as `[codex]` or `[claude]`.
- Include generated artifacts when relevant (e.g., `mise.lock`) and run `task` after changing tool configs.
- PRs: follow the PR template (Why / What) and note impacted paths (e.g., `dot_zsh/`, `dot_config/mise/`).
- **PR 作成時の注意**: GitHub MCP の `body` パラメータに改行を含める際、リテラル `\n` ではなく実際の改行文字を使うこと（リテラル `\n` はエスケープされて壊れる）。
- レビューコメントの指摘に対して修正を行った場合は、必ず該当コメントに reply すること。修正した commit へのリンク（`https://github.com/{owner}/{repo}/commit/{sha}` 形式）を含めること。
- issue/PR にコメント・返信する際は、本文末尾に `(by <agent name>)` を付与すること（例: `(by Codex)`, `(by Claude Code)`）。

## Security & Configuration Tips
- Do not commit secrets. Where secrets and environment variables live is up to the user (see the rule on environment variables below).
- On new worktrees, run `direnv allow .` (if using direnv) and `aqua policy allow` when prompted.

## このリポジトリで作業するエージェントへの厳守事項
- **変更が一段落したら、確認を待たず commit → push → draft PR まで一気に完遂する**（commit で止めない）。PR は draft で作成する。
- `git commit` の前に必ず現在のブランチを確認する（`git branch --show-current`）。plan mode から戻った後や PR マージ後は main に戻っている可能性が高い。
- main に直接 commit しない。main から新しいブランチを切る。push の前にリモートブランチの状態を確認する（`git ls-remote` 等）。マージ済みブランチには push しない・不要なリモートブランチを散らかさない。
- ユーザーが別 repo / 機構を参照したら、default branch だけで「無い」と判断せず `git branch -a` / `git log --all` で他ブランチも確認してから答える。
- **要求スコープを厳守する。** ユーザーが「A の代替として B を作る」等と明示したら、その範囲だけに絞る。隣接レイヤー（前段・後段・類似機能）の改修を勝手に計画へ足さない。関連改善は本線の計画を立てた上で別途質問する。
- **環境を直接変更しない。** 変更は必ずこの repo のソース（`dot_` プレフィックス付きファイル等）を編集し、PR 経由で行う。`~/.local/share/chezmoi` 等の repo 外パスや、`~/.claude/` `~/.codex/` `~/.config/` 等のターゲットファイルを直接書き換えてはならない。環境への適用は `chezmoi update` に委ねる（remote main が single source of truth）。
- **chezmoi ソースを編集する。** `~/.codex/AGENTS.md` 等のターゲットではなく `dot_codex/AGENTS.md` 等のソースを編集する。ターゲットを直接編集しても `chezmoi update` で上書きされ、PR にも含められない。
- **ツール導入手段として Homebrew を提案しない**（`brew install`、Homebrew 本体のインストールを選択肢に挙げない）。CLI ツールは mise の `[tools]`（aqua / github / go / npm / pipx / conda / http backend）で完結させる。`[tools]` で扱えない macOS のアプリや pkg、Homebrew にしか無い formula だけを `dot_config/mise/conf.d/macos.toml` の `[bootstrap.packages]`（`brew:` / `brew-cask:`）に書く。aqua CLI は repo ごとの aqua.yaml 用で、グローバルのツールを aqua で入れない。
- Python 製 CLI でバイナリ配布が無いものは mise の `pipx` backend で入れる（uv が入っていれば mise は内部で uv を使う）。Renovate の mise manager が PyPI datasource として追える。lockfile revision 2 では依存グラフの install に mise の `python` が使われるので、`install_env` で Python を選ぼうとしない（この設定では選べない）。対応する Python の版は、そのツールの依存に wheel があるかで確かめる。
- mise にツールを追加する際、`mise search` / `mise registry` で見つからなくても [aqua-registry](https://github.com/aquaproj/aqua-registry/tree/main/pkgs) に定義があれば `"aqua:<registry path>" = "<version>"` で追加できる（Renovate 自動更新・checksum 検証に乗る）。`http` backend で URL を手書きするのは aqua-registry にも無い最終手段のみ。
- 上流がバイナリを配らず（ソースの tarball だけ）、aqua-registry にも無いツールは、conda-forge にビルドがあれば `"conda:<package>"` で入れる（`conda:rsync` が例）。mise がパッケージと依存を解決し、`mise lock` が依存ごと URL と checksum を書く。Renovate の mise manager も conda datasource で追える。conda-forge に無いプラットフォーム（`mise lock` の `-p` にある windows-x64 など）は `os` で外す。上流がバイナリを配っていても、サーバー込みで大きく http backend での維持（Renovate の regex manager、`fill-lockfile-checksums.sh` での全ダウンロード）が重いもの（`conda:mysql-client`）も conda で入れる。
- 例外として、aqua-registry 側の定義が `type: http`（独自ホスティング配布）で `repo_owner` / `repo_name` を持たないパッケージは `aqua:` で追加せず、mise の `http` backend で URL を直接指定する（`dot_config/mise/config.toml` の `[tools."http:grok"]` / `[tools."http:op"]` が例）。mise の aqua backend が lockfile 生成のたびに GitHub のタグ取得に失敗して警告を出し、Renovate の mise manager も aqua の http パッケージを抽出しないため。`repo_owner` / `repo_name` を持つ `type: http` のパッケージ（aws/aws-cli）は警告が出ず、http backend では扱えない macOS の .pkg も aqua backend なら展開できるので `aqua:` で入れる。どちらも Renovate 用に `.github/renovate.json5` へ regex manager を足す。
- mise に追加するツールは、`dot_config/mise/config.toml` の lazy tools の節にある例外に当たらなければ `lazy = true` にし、`lazy_bins` に直接実行するコマンド名を全部書く（プラットフォーム名の付いた別名は除く）。明示 backend では mise がコマンド名を知らないので、`lazy_bins` に無いコマンドを実行しても入らない。名前はツールを入れた後に `mise bin-paths <backend>:<tool>` の中身で確かめる。
- 環境変数（API key 等）の置き場所を勝手に特定ファイル（`.zshrc.local` 等）に指定しない。置き場所はユーザーに委ねる（エラーメッセージやコメントにも特定ファイル名を書かない）。
- `~/.codex/config.toml` 等の modify テンプレート（`dot_codex/modify_config.toml`）は、出力で再出力しないキーを `chezmoi apply` 時に削除する。ツールが書き込む既存キー（`projects` / `notice` / `hooks.state` 等）は保持ブロックに追加すること。
