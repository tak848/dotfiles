#!/usr/bin/env bash
# measure-zsh-startup.zsh --html が OS ごとに書いた HTML の断片を、1 つの HTML 文書にまとめて標準出力に書く。
# zsh-startup.yaml が PR artifact（embedded_html）として publish する。
#
# 使い方: render-zsh-startup-report.sh <断片のファイル>...
#   環境変数 HEAD_SHA（計測した commit）・RUN_URL（実行ログ）・MEASURE_RESULT（計測ジョブの結果）を読む。
# 1 ファイルで完結させる（外部の CSS・JS は読まない）。
set -euo pipefail

: "${HEAD_SHA:?}" "${RUN_URL:?}" "${MEASURE_RESULT:?}"

cat <<EOF
<!DOCTYPE html>
<html lang="ja">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>zsh の起動時間</title>
<style>
  :root { color-scheme: light dark; --fg:#1f2328; --muted:#59636e; --bg:#fff; --line:#d1d9e0; --chip:#f6f8fa; --warn:#9a6700; }
  @media (prefers-color-scheme: dark) { :root { --fg:#e6edf3; --muted:#9198a1; --bg:#0d1117; --line:#3d444d; --chip:#151b23; --warn:#d29922; } }
  body { margin:0; padding:24px; font:14px/1.6 -apple-system, BlinkMacSystemFont, "Segoe UI", "Hiragino Sans", "Noto Sans JP", sans-serif; color:var(--fg); background:var(--bg); }
  h1 { font-size:20px; margin:0 0 4px; }
  h2 { font-size:16px; margin:24px 0 4px; padding-bottom:4px; border-bottom:1px solid var(--line); }
  .meta, .runs { color:var(--muted); margin:0 0 8px; }
  .warn { color:var(--warn); font-weight:600; }
  .median { margin:4px 0; }
  .median strong { font-size:22px; }
  a { color:inherit; }
  code { font:12px/1.5 ui-monospace, SFMono-Regular, Menlo, monospace; background:var(--chip); padding:1px 4px; border-radius:4px; word-break:break-all; }
  details { margin:8px 0; border:1px solid var(--line); border-radius:8px; padding:6px 12px; }
  summary { cursor:pointer; font-weight:600; }
  table { border-collapse:collapse; width:100%; margin-top:8px; }
  th, td { text-align:left; vertical-align:top; padding:4px 8px; border-bottom:1px solid var(--line); }
  th { color:var(--muted); font-weight:600; white-space:nowrap; }
  td.sec { text-align:right; white-space:nowrap; font-variant-numeric:tabular-nums; }
</style>
</head>
<body>
<h1>zsh の起動時間</h1>
<p class="meta"><code>${HEAD_SHA:0:7}</code> で計測した（<a href="${RUN_URL}">実行ログ</a>）。計測だけで合否は判定しない。</p>
EOF

if [ "$MEASURE_RESULT" != "success" ]; then
  echo '<p class="warn">一部の OS で計測に失敗した。実行ログを参照。</p>'
fi

for f in "$@"; do
  [ -f "$f" ] || continue
  cat "$f"
done

cat <<'EOF'
</body>
</html>
EOF
