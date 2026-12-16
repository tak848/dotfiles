---
paths:
  - "dot_local/bin/executable_cmux-hook-cli"
  - "dot_zshenv.tmpl"
---

# cmux の Feed の hook（cmux-hook-cli）

cmux のターミナルで `claude` を起動すると、cmux の Claude wrapper（cmux.app 同梱の `cmux-claude-wrapper`）が `--settings` で hook を十数個足す（状態表示・通知・セッションの復元・workspace の自動命名など）。その中の PermissionRequest の hook `cmux hooks feed --source claude`（timeout 125 秒）は、確認を cmux の Feed（右サイドバー）に送り、Allow / Deny が押されるまで最大 120 秒待つ（cmux の `docs/feed.md`）。Claude Code は同じイベントの hook を並列に走らせる（公式 docs hooks）。ccgate は 2〜3 秒で判定しているのに、確認ダイアログが残り、しばらくして消えた後に「Allowed by PermissionRequest hook」と出ていたので、Feed の hook が返るまで判定が反映されていないと読める（全 hook の終了を待つことは docs に明記が無い）。2026-11 のセッションでは、Feed に送られた確認 131 件が 1 件も答えられずに期限切れになっていた（`~/.cmuxterm/workstream.jsonl`、期限切れまでの中央値 115 秒）。

cmux には Feed の hook だけを止める設定が無い。`CMUX_CLAUDE_HOOKS_DISABLED=1` は wrapper を丸ごと素通しにするので、Feed 以外の連携も止まる。そこで次の形で Feed の hook だけを即答させている。

- wrapper は hook から呼ぶ cmux のパスを `CMUX_BUNDLED_CLI_PATH` から決める（wrapper の `resolve_hook_cmux_bin`）。`dot_zshenv.tmpl` がこの値を `CMUX_REAL_BUNDLED_CLI_PATH` に退避し、`CMUX_BUNDLED_CLI_PATH` を `~/.local/bin/cmux-hook-cli`（`dot_local/bin/executable_cmux-hook-cli`）に向ける。入れ子のシェルで shim のパスを退避し直さないよう、shim を指していないときだけ置き換える
- shim は引数がちょうど `hooks feed --source claude` のときだけ stdin を読み捨てて `{}`（判定なし）を返し、それ以外は本物の cmux に `exec` で渡す。引数の形が変わったら（`--socket` が前に付くなど）一致しなくなり、元の待つ動きに戻るだけで壊れはしない
- cmux の外（クラウドの環境を含む）では `CMUX_BUNDLED_CLI_PATH` が無いので何もしない。既に起動している claude には効かず、新しく開いたターミナルから効く
- Codex の Feed の hook（`--source codex`）は cmux 側で非同期なので触らない
