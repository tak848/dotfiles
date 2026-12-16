---
paths:
  - "dot_local/share/gh/extensions/**"
  - "dot_claude/CLAUDE.md"
  - "dot_codex/AGENTS.md"
  - ".github/workflows/zsh-startup.yaml"
---

# PR artifact（gh pr-artifact）

PR の Artifacts タブに Markdown / HTML の文書を添付する GitHub の機能（2026-12-15 に public preview）。エージェントが自分の PR に何を確かめたかなどを出すよう、`dot_claude/CLAUDE.md` と `dot_codex/AGENTS.md` に書いてある。どちらも全 repo に効くので、方針（何を出すか・HTML を基本にする・本文からリンクする・public の repo の注意・repo 独自のやり方を優先する）だけを書き、名前や commit の紐付けなどの細かい決めごとは書かない。API・gh の拡張・GitHub MCP の 3 つの経路があり、公式 docs は "Adding artifacts to a pull request" と "Pull request artifacts"（reference）。

- gh の拡張 `github/gh-pr-artifact` は mise の `github:` backend で入れる（`dot_config/mise/config.toml`）。`gh extension install` は使わない。gh 2.107.0 の `pkg/cmd/extension/manager.go` には checksum・attestation の検証が無く、版の固定も Renovate での追跡もできないため。リリースのファイル名が `darwin-arm64` のように OS とアーキテクチャだけで、mise はそこから OS とアーキテクチャを外して `darwin` という名前で入れるので、`bin = "gh-pr-artifact"` で名前を付ける（mise の docs の github backend の `bin`）
- gh は PATH 上の `gh-*` を拡張として読まず、`$XDG_DATA_HOME/gh/extensions/` の中だけを見る。そこにある symlink は local extension として扱われ、`<symlink 先>/gh-pr-artifact` が実行される（gh 2.107.0 の `pkg/cmd/extension/manager.go` の `Dispatch` と `list`）。そこで `dot_local/share/gh/extensions/symlink_gh-pr-artifact.tmpl` で `~/.local/share/gh/extensions/gh-pr-artifact` を mise の shims ディレクトリへの symlink にしている。shim は lazy の install も兼ねるので、初回の `gh pr-artifact` で入る。隔離した mise と gh の extensions ディレクトリで、`gh extension list` に出ることと、入っていない状態からの `gh pr-artifact list` が入れてから exit 0 で終わることを確かめた。`gh extension upgrade` は local extension を更新しない（同じファイルの `upgradeExtension` が `local extensions can not be upgraded` を返す）ので、版は Renovate で上げる
- `gh pr-artifact` は edit / delete も含めて、Claude は `permissions.allow`（`Bash(gh pr-artifact *)`）、Codex は rules で確認なしにしている。PR artifact はエージェントが好きに扱ってよい、というユーザーの判断。publish は自分の artifact を名前で作る・置き換えるだけで、ほかの人の同名の artifact には触れないが、番号を指定した edit / delete はほかの人の artifact にも効き、delete は戻せない（`gh-pr-artifact` の README）
- Codex のリモートの GitHub MCP は `X-MCP-Features: pull_request_artifacts` のヘッダ（`dot_codex/modify_config.toml` の `http_headers`）で `pull_request_artifact_read` / `pull_request_artifact_write` が出る（github-mcp-server v2.3.0 の docs の feature-flags。`tools/list` で確認した）。どちらも自動承認にしている。write の delete は、サーバーが MCP の form elicitation でユーザーの確認を求め、対応していないクライアントからは消せない（同じ docs）
- API と `gh pr-artifact list` の既定の一覧は、PR の head の commit に紐付いた版と、紐付けの無い版だけを出す（Artifacts タブの見え方が同じかは未確認）。紐付けて出した artifact は、bot の commit（lock の再生成など）でも head が進めば既定の一覧から外れる（#1115 で確認。`--commit all` で見える）。`gh pr-artifact publish` は既定で head に紐付け、`--commit ''` で紐付けずに出せる。Artifacts タブは preview の機能で、見る人が Feature Preview で有効にする必要がある。publish しても PR の timeline に出来事は残らない（例の PR の timeline API で確認）ので、PR 本文やコメントからリンクする
- PR artifact の API は `PUT /repos/{owner}/{repo}/pulls/{n}/artifacts/{name}`（本文は `type`・`body`・`commit_oid`）。`commit_oid` を省くと紐付けの無い版になる。GitHub Actions の GITHUB_TOKEN でも publish でき、`zsh-startup.yaml` は `contents: read` と `pull-requests: write` で出している。`type` は Markdown が `generic`、HTML が `embedded_html` で、同じ名前のまま変えられない
