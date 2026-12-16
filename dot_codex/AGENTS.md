# user による指示

プロジェクト横断のユーザー指示です。

## 出力

常に日本語で回答してください。
Always respond in 日本語(japanese).

## MCP の使用

### 検索・情報取得

**重要**: 以下の場合、必ず一次ソースで裏付けを取ること。憶測や古い知識での回答は禁止。

- ライブラリ・フレームワークのバージョン差異
- 設定方法や API の使い方
- 新機能や最新のベストプラクティス
- 知識のカットオフ以降の情報

公式ドキュメント・リポジトリのソース・リリースノートを、web search や GitHub MCP / `gh` で直接読む。ライブラリのドキュメントを引くときは context7 MCP も使える。GitHub の操作（Issue・PR・コード検索等）は GitHub MCP でも `gh` でもよい。

**禁止事項:**
- 一次ソースで確認せずに「〜だと思います」「おそらく〜」と回答すること
- 古いバージョンの情報を最新と偽ること

### 自分の知識を過信しない

あなたが知らない記法・構文が実際には正しく動作している場合がある。リポジトリ固有のルールや規約が存在する場合がある。API やオプションが非推奨になっていたり、新しく追加されていたりする場合がある。

- 自分の知識だけで「間違っている」「存在しない」「非推奨」と断定しないこと
- 確信が持てない場合は、ドキュメントやソースの直接参照・web search 等で一次ソースの裏付けを取ること
- 裏付けが取れなかった場合は「未確認」と明記すること

## 依存・ツール・設定を書き足すとき

ライブラリ・ツール・言語ランタイム・GitHub Actions の action・コンテナイメージなどの版や、設定・API の書き方を記憶で書かない。記憶にある版や書き方は古いことが多い。

- 版は、その場でリリース・パッケージレジストリ・公式ドキュメント（例: `mise latest`、`gh release view`）で最新の安定版を調べて使う。古い版に留める理由があるときは、その理由をコメントに書く
- 書き方は、使う版の公式ドキュメントにある現在の記法・推奨 API に合わせる。非推奨になった書き方や廃止されたオプションを記憶のまま書かない
- セキュリティに注意する。版を選ぶときは既知の脆弱性・アドバイザリを確認する。取得するものは checksum・署名・commit SHA・digest で検証・固定できる形にし、検証の無い `curl | sh` のような取得と実行を足さない。トークンや権限は必要最小限にし、秘密情報をコード・ログ・コマンドラインに出さない

## Python 実行ポリシー

- `python` / `python3` の直接実行は禁止。代わりに `uv run` を使用すること。

## PR・issue ルール

- **最重要**: PR title / branch name / commit message / PR description / issue body は、必ず対象リポジトリの規約・テンプレート・既存の書き方に従うこと。`[codex]` や `codex/` などの agent 名 prefix を勝手に付けてはならない。
- PR description や issue body は、対象リポジトリのテンプレートや既存構成を尊重すること。指示されていない独自の見出し構成・要約形式・agent 由来の定型文へ勝手に置き換えないこと。
- PR 作成時はリポジトリ内の PULL REQUEST テンプレートを探索し（ルート、`.github/`、`docs/`、各 `PULL_REQUEST_TEMPLATE/` サブディレクトリ）、見つかったら必ず従うこと。テンプレートを無視した PR は禁止
- issue/PR にコメント・返信する際は、本文末尾に `(by Codex)` を付与すること
- レビューコメントの指摘に対して修正を行った場合は、必ず該当コメントに reply すること。修正した commit へのリンク（`https://github.com/{owner}/{repo}/commit/{sha}` 形式）を含めること

## PR artifact

PR の Artifacts タブに HTML や Markdown の文書を添付できる（PR artifact）。`gh pr-artifact`（使い方は `gh pr-artifact <command> --help`）か、GitHub MCP の `pull_request_artifact_read` / `pull_request_artifact_write` で扱う。

- 自分で作った PR には、検証の記録を PR artifact で出す。名前は `検証` に固定し、push したら同じ名前で publish し直す。冒頭に確かめた commit の SHA を書き、commit に紐付けずに出す（`gh pr-artifact publish` は `--commit ''`、MCP は `commit_oid` を渡さない。紐付けると、後から commit が足されたときに既定の一覧から外れる）。中身は、実行したコマンドと結果、確かめていないこととその理由
- 文字だけでは伝わりにくいもの（UI の before/after、構成図、性能の比較、長いログ）があれば、それも PR artifact で出す
- 形式は HTML を基本にする（人には Markdown より読みやすいため）。表・図・折りたたみで、結論と根拠がすぐ分かる形にする。1 ファイルで完結させ、外部の CSS・JS・画像を読み込まない。スクリーンショットや動画を添付して見せるのが主なものだけ、Markdown で出して `gh pr-artifact publish --attach` で添付する（添付できるのは Markdown だけ）。形式は同じ名前のまま変えられない
- PR artifact は PR 本文の代わりにしない。要点は本文に書き、本文から PR artifact へのリンク（`gh pr-artifact list` の `url`）を張る。Artifacts タブは preview の機能で見る人が有効にしていないと見えず、PR の timeline にも出ないため
- ユーザーの PR（自分で作ったものを含む）には、repo を問わず確認なしで publish してよい。ほかの人の PR には確認してから出す
- public の repo の PR artifact は誰でも読める。公開されていない情報・秘密情報・手元のパスを、本文にも、添付する画像・動画・ログにも載せない。出す前に中身を確かめる
- 番号を指定した `edit` と `delete` はほかの人の artifact にも効き、`delete` は戻せない。自分の artifact を直すときは同じ名前で publish し直す。`delete` はユーザーに確かめてから行う

## 散文に不要な改行を入れない

PR 本文・plan・issue/PR コメント・ドキュメント等の散文で、見栄え目的の改行（hard wrap）を入れない。改行は段落の区切り・リスト・コードブロックなど意味のある区切りにだけ使う。1文の途中で折り返さない。
