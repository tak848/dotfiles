---
paths:
  - ".claude-plugin/**"
  - "claude-plugins/**"
  - "claude-plugins/*/.claude-plugin/plugin.json"
  - "claude-plugins/*/.mcp.json"
  - "go/cmd/cc-claude-security-source/**"
  - "run_onchange_after_50-claude-plugins.sh.tmpl"
  - "dot_claude/settings.jsonnet"
  - ".github/workflows/ci.yaml"
---

# Claude Code カスタムマーケットプレイス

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

## Claude Security（uv 専用のローカル加工版）

`security-uv@tak848-plugins` だけを使い、公式版とは二重導入しない。`claude-` は第三者プラグインの予約プレフィックスなので、生成 manifest と内部の namespace も `security-uv` に揃える。本体は公開 repo に vendor せず、`go/cmd/cc-claude-security-source` が `anthropics/claude-plugins-official` の固定 SHA（`main.go` の `upstreamRevision`）から `plugins/claude-security/` を取得・加工する。取得したコード・setup・hooks は生成時には実行せず、LICENSE/NOTICE は保持する。

- command source は `"$HOME/.claude/bin/cc-claude-security-source"`（timeout 180 秒、mode `copy`）。`run_onchange_after_45-build-statusline.sh.tmpl` がバイナリをビルドし、50 のスクリプトが user scope にインストールする。両スクリプトは生成処理のソース変更も検知する
- command source の version は生成物の内容のハッシュで決まる（manifest に version があれば `<version>-<ハッシュ>`。marketplace エントリの version は無視される。公式 docs plugins/loading "How Claude Code computes the version"）。生成 manifest に上流の version を残しても更新は止まらない。導入済みへの install は command を実行せず、セッションごとの再実行は有効なプラグインにしか走らないので、既定で無効な security-uv を更新するのは 50 の `claude plugin update security-uv@tak848-plugins` だけ
- catalog と生成 manifest の `defaultEnabled: false` で初回無効にする。settings に強制的な false は追加せず、必要なときだけ明示的に有効化する
- プラグインが管理する Python の入口は `uv run --no-project --no-config --python 3.13 python3` に統一し、直呼びへの fallback はしない。保証範囲はプラグイン内の入口であり、スキャン先の任意 repo の make/shell 内部まで保証するものではない
- 入口の置き換えは `transform.go` の `entrypoints` に、ファイル・文字列・件数で 1 件ずつ書く。上流で件数が変わると変換がエラーになる。shebang と `claude-security:` という文字列の名前空間は、件数を数えずに全ファイルで置き換える。上流の `.py` には `plugin.NAME` から名前空間を組み立てる箇所（`{NAME}:scan` など）があり、文字列の置換では変わらないので、これも `entrypoints` に書く
- `hooks/hooks.sh` は丸ごと置き換えず、先頭に `python3` / `python` / `py` という名前の関数（`hookPrelude`）を足して uv に渡す。上流は hook の種類（`guard` / `turn` / `bound` など）や失敗したときの処理を hooks.sh の中に足していくので、置き換えると新しい hook が動かず、上流のコードを公開 repo に写すことにもなるため
- 上流の `guard`（PreToolUse）は、プラグインの agent が実行するコマンドを見て、インタープリターや `pip install` などを拒否する。上流は `uv run python3` の `python3` を見ないので、`hooks.py` の読み飛ばす語に `uv` / `uvx` / `run` を足している
- シェルから使う `claude-security` コマンド、`scripts/sandbox.py`、GitHub Action（`action.yml`）は対象外。コマンドは上流が macOS で動かないようにしていて、Linux の sandbox はホームに入れた uv を中に見せない（どちらも上流のコードを読んで確かめた。実行はしていない）
- 固定 SHA は Renovate が上げる（`.github/renovate.json5`）。上流にはタグが無く、main は別のプラグインの変更でも進むので、GitHub の API で `plugins/claude-security` を変えた commit の一覧を引く custom datasource（`claude-security`）で追う。version はその commit の committer の日時（`年.月日.時分秒`、UTC）で、`main.go` の `// renovate:` のコメントに書き、digest に SHA を入れる。groupName は `claude-security` で、ほかの更新と別の PR になる。PR の diff は SHA の 1 行だけなので、上流の変更は PR の release notes にある commit のリンクから読む
- CI（`ci.yaml` の `Verify Claude Security transform with the pinned upstream`、Ubuntu）は、`CC_SECURITY_UPSTREAM_FETCH=1` で `TestPinnedUpstream` を実行し、固定 SHA の上流を `fetch` と同じ方法で取得して変換できるかを確かめる。取得したコードは実行しない。上流の形が変わって変換が通らないと、Renovate の PR がここで落ちるので、`transform.go` を直してから merge する（merge してしまうと、配布先の `chezmoi update` で `run_onchange_after_50-claude-plugins.sh.tmpl` がプラグインを入れるときに生成が失敗する）
- pin や変換処理を更新するときは `go test ./go/...` に加え、専用一時ディレクトリで固定 SHA の実データの取得・変換だけを検証する。hook/manifest の JSON、Python 直呼びの残存、初回無効を確認し、スキャン・実環境への install/enable や chezmoi update/apply は検証として実行しない
