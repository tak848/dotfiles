---
paths:
  - "go/cmd/cc-stop/**"
  - "go/cmd/cc-notification/**"
  - "go/cmd/codex-notification/**"
  - "go/internal/tts/**"
---

# 読み上げ（cc-stop / cc-notification / codex-notification）

`cc-stop`（Claude Code の Stop、async）、`cc-notification`（Notification、async）、`codex-notification`（Codex の `notify`）は、`go/internal/tts` で Google Cloud TTS（`GOOGLE_API_KEY` が無い・失敗したときは macOS の `say`）を使って読み上げる。既定では読み上げず、`AGENT_TTS` が `1` / `true` / `on` / `yes`（前後の空白を除き、大文字小文字を区別しない）のときだけ読み上げる。

- 既定で読み上げないのは、エージェントが長く自分で動くので読み上げの役目が薄く、会議中などにも鳴るため
- hook は Claude Code / Codex の環境変数を引き継ぐ。判定は hook の実行のたびに行うので、バイナリを入れ替えれば起動済みのセッションにも効く。逆に、起動済みのセッションで有効にすることはできない
- 判定は各コマンドの入口で行い、無効なら stdin も読まずに終わる
- `CODEX_NOTIFICATION_DISABLED=1` は、`AGENT_TTS` を有効にしていても裏で回す `codex exec` だけを黙らせるために残している
- 環境変数の置き場所はユーザーが決める
