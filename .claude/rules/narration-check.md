---
paths:
  - "go/cmd/cc-narration-check/**"
  - "dot_claude/CLAUDE.md"
---

# 途中の text の要約検出（cc-narration-check）

`go/cmd/cc-narration-check` は PostToolBatch hook。Opus 5.6 / Sonnet 5.6 / Opus 5.5 / Sonnet 5.5 / Fable 5 / Fable 5.1 など（Opus 5 でも観測）では、tool の結果を受けた後、次の tool を呼ぶ前に書いた text がサーバー側で要約され、thinking ブロックに置き換わる（[anthropics/claude-code#74558](https://github.com/anthropics/claude-code/issues/74558)、公式 docs [Progress updates between tool calls](https://platform.claude.com/docs/en/build-with-claude/thinking#progress-updates)）。原文は画面にも transcript にも残らないが、モデル側の context には残るので、モデルは伝えたつもりでいる。この hook はそれを検出し、`additionalContext` で「読む必要のある内容ならターン最後の text で書き直せ」と伝える。

- 要約されたブロックは、signature を base64 デコードした先頭付近に `narration` という種別が入る（通常の推論は `thinking`）。形（thinking が 2 つ並ぶ等）で推測するより誤検知が無い。この判別方法は [#74558 の aultra 氏のコメント](https://github.com/anthropics/claude-code/issues/74558#issuecomment-5388846744) による。手元の transcript でも Opus 5.5 の要約ブロックがこの種別を持つことを確認した
- 対象は batch の `tool_use_id` を含む assistant メッセージだけ。状態ファイルを持たずに 1 回だけ伝えられる。transcript は非同期に書かれるので、該当メッセージがまだ書かれていなければ何も出さない（取りこぼしは許容する）。transcript は末尾 16 MB だけを読む
- 要約ブロックの `thinking` に画面に出た要約文が入っていれば、それも添える（thinking の display が `updates` のとき。手元の Opus 5.5 の対話セッションでは入っていた）。`omitted` なら空で、画面には何も出ていない
- subagent（`agent_id` あり）の途中の text はもともとユーザーに見せる場所ではないので対象外。`CC_NARRATION_CHECK=0` / `false` / `off` / `no` で無効化できる
- 入力・transcript の異常は無出力・exit 0 で通す。モデルの作業では直せないため
- PostToolBatch で検出して書き直させる構成は [podlayer/message-drop-sentinel](https://github.com/podlayer/message-drop-sentinel)（MIT）を参考にしたが、コードは流用していない
- 検証: 記録済みの transcript（Opus 5.5 の要約ブロックを含む）を入力に与えると検出できる。2.1.284 の対話セッションと `-p` で、要約が起きなかった batch に何も出さないことも確認した。対話セッションで要約が起きたその場で PostToolBatch が該当メッセージを読めるか（transcript の書き込みが間に合うか）は、試行中に要約が起きなかったため未確認
- 質問の判断材料はこの hook では救えない（ユーザーが答えるまで最後の text が来ない）。そちらは Stop ゲートの `質問予告` で扱う
- `dot_claude/CLAUDE.md` には、全 agent が守る振る舞い（大事なことはターン最後の text に書く、質問は `質問予告` を経て AskUserQuestion で行う等）だけを書く。背景・対象モデル・hook の名前や仕組み・出典は書かない。全 agent に不要な情報であり、hook の存在を伝えると、何か起きたときにモデルが本来の作業から離れて hook の調査に向かうため。これらはこのファイル・コードのコメント・PR に置く。hook の差し戻し文や additionalContext は、それ自体で何をすべきか分かるように書く
