---
paths:
  - "dot_claude/settings.jsonnet"
  - "dot_claude/permission-rules.libsonnet"
  - "dot_config/git/ignore"
  - "dot_zsh/functions/git-worktree.zsh"
  - "ccgate.libsonnet"
---

# AI が作る worktree と起動時の permission mode

subagent の並行・試作（`isolation: worktree`）や `EnterWorktree` で、AI が worktree を作ってよい。worktree をどう使うか・どこまで丁寧に進めるかはリポジトリによるので、必要なリポジトリはその CLAUDE.md や設定で決める。

- AI が worktree を作るのは `EnterWorktree` と subagent の `isolation: worktree` だけ。Claude Code が git で作る worktree（`<repo>/.claude/worktrees/<name>`、ブランチ `worktree-<name>`）には `.worktreeinclude`（gitignore されたファイルのコピー、リポジトリごとに置く）と後片付けが効く。変更の無い subagent の worktree は終了時に消え、`claude -w` / `EnterWorktree` のセッションは抜けるときに消すか聞かれる。Bash の `git worktree add` で作ったものには効かないので、`git worktree add` / `remove` / `move` / `prune` は deny のまま（`remove` などはユーザーが作った worktree を守るため）。`git worktree list` は通す
- `worktree.baseRef: 'head'`（`settings.jsonnet`）。既定の `fresh` は `origin/<既定ブランチ>` から切るので、feature ブランチで進めた commit が subagent に渡らない。未 commit の変更はどちらでも渡らない
- `cleanupPeriodDays: 3650` が定期 sweep の期限も兼ねるので、変更を持って残った worktree は実質ずっと残る。`gwr` は `git worktree list` を見るので `.claude/worktrees/` の下も消せるが、ブランチ `worktree-<name>` は残るので完全に掃除するならブランチも消す
- `WorktreeCreate` hook は使わない。作成を丸ごと置き換えるので、`.worktreeinclude` が効かなくなり、subagent の worktree が終了時に消されず、sweep の対象からも外れ、ブランチも残る（公式 docs hooks の WorktreeCreate / WorktreeRemove）。兄弟に並べたい・準備まで自動にしたいリポジトリが出たら、そのリポジトリの設定で opt-in する
- ccgate の `Sibling Checkout Access` は、`repo_root`（今いる worktree）配下を対象外にしてある。`.claude/worktrees/<name>` は本体の中にあり、ccgate の `primary_checkout_root` は本体を指すので、書き分けないと自分の worktree まで deny に読める
- `.claude/worktrees/` は `dot_config/git/ignore` で全リポジトリで ignore している
- 起動時の permission mode は `acceptEdits`（`defaultMode` を消すと 2.1.284 からの既定の auto mode に倒れるので明示している）。計画が要るときは `/plan` か Shift+Tab で入る。丁寧に計画させたいリポジトリは、そのリポジトリの `.claude/settings.local.json`（または `.claude/settings.json`）で `permissions.defaultMode` を `plan` にする（Local / Project は User より優先される）。gwc からは `-- --permission-mode plan` でも渡せる
