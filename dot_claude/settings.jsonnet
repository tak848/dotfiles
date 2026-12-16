local permissionRules = import 'permission-rules.libsonnet';
local autoModeRules = import 'auto-mode.libsonnet';
// 確認なしで実行してよい MCP のツールは Codex（dot_codex/modify_config.toml）と共通のデータから作る。
local mcpAutoApprove = std.parseYaml(importstr '../.chezmoidata/mcp-auto-approve.yaml').mcpAutoApprove;
local mcpAllow = [
  'mcp__%s__%s' % [mcpAutoApprove[server].claude, tool]
  for server in std.objectFields(mcpAutoApprove)
  for tool in mcpAutoApprove[server].tools
];

{
  language: 'japanese',
  plansDirectory: '.claude/plans',
  // AI が作る worktree（subagent の isolation: worktree / EnterWorktree）を、今いる commit から切る。
  // 既定の fresh は origin/<既定ブランチ> から切る（fetch は最後の fetch から 24 時間を過ぎたときだけ）ので、
  // feature ブランチで進めた commit が subagent に渡らない。未 commit の変更はどちらでも渡らない。
  // 新しいタスクを最新の main から始めるのは gwc でやる。
  // ref: https://code.claude.com/docs/en/worktrees#choose-the-base-branch
  worktree: {
    baseRef: 'head',
  },
  // ccusage が読む ~/.claude/projects/**/*.jsonl の自動削除を実質無効化（デフォルト30日 → 10年）。
  // 過去の利用量集計が日々消えないようにするため。0 は無効値なので大きい値を指定する。
  cleanupPeriodDays: 3650,
  // teammateMode は Agent Teams 用の設定。Agent Teams 無効化に伴い不要（下記 env 参照）。
  // teammateMode: 'tmux',
  // Claude Code がコミット・PR に付ける attribution を全て消す。
  // かつて使っていた includeCoAuthoredBy は v2.0.62 で attribution に置き換えられた deprecated 設定で、
  // Co-Authored-By trailer と PR 本文の文言は消せるが session link は消せない。そのため remote session
  // （Claude Code on the web / Remote Control）から commit すると
  // `Claude-Session: https://claude.ai/code/session_...` trailer が、PR を立てるとそのリンクが残る。
  // 消すには attribution.sessionUrl: false が要る。
  // ref: https://zenn.dev/khasegawa/articles/985d970d6cc4a2
  // なお attribution.commit / attribution.pr のどちらかを設定した時点で includeCoAuthoredBy は
  // 無視されるため、併記せず attribution に一本化する。
  attribution: {
    commit: '',
    pr: '',
    sessionUrl: false,
  },
  // ツール出力・コマンド出力を省略せずフル表示する。表示が省略されて情報が欠けるのを避ける。
  // thinking の常時フル表示設定は存在しない（transcript viewer の Ctrl+E で全表示は可能）。
  verbose: true,
  // fullscreen rendering（research preview）。classic renderer は再描画のたびに scrollback を
  // 破壊する既知バグがあり、上スクロールで表示が崩れるため fullscreen に切り替える。
  // 履歴検索は Ctrl+O（transcript mode）→ `[` で native scrollback に書き出して Cmd+F。
  // ref: https://code.claude.com/docs/en/fullscreen
  tui: 'fullscreen',
  // auto-memory を全プロジェクトで一律無効化。false で読み書き・memory ディレクトリ生成を停止する。
  // 規約・コンテキストは CLAUDE.md / AGENTS.md / CLAUDE.local.md に集約する方針。
  // ref: https://code.claude.com/docs/en/memory#enable-or-disable-auto-memory
  autoMemoryEnabled: false,
  // 2.1.247 で入った SendFeedback ツール（セッション中に問題が起きると Claude が
  // フィードバック下書きを作り、/feedback からレビューして送れる）を無効化する。
  // enum は notify（既定・下書きを作って通知）/ quiet（通知なしで作る）/ off（作らない）。
  feedbackDrafts: 'off',
  extraKnownMarketplaces: {
    'tak848-plugins': {
      source: {
        source: 'github',
        repo: 'tak848/dotfiles',
      },
    },
    'openai-codex': {
      source: {
        source: 'github',
        repo: 'openai/codex-plugin-cc',
      },
    },
  },
  enabledPlugins: {
    // GitHub の操作は gh で行う（公式 docs best-practices も CLI があるならそれが一番簡単な入り口としている）。
    // 公式の GitHub MCP は Authorization ヘッダが不正な形で接続に失敗していたうえ、リモートの MCP は Claude Code からの
    // OAuth に対応していない。.chezmoidata/mcp-auto-approve.yaml の github は Codex が使うので残す。
    // 導入済みのプラグインは enabledPlugins に無いと defaultEnabled（既定 true）で有効になるので、false を明示する。
    'github@claude-plugins-official': false,
    // Claude Security は uv 専用の自前版だけを使う。初回無効で、必要なときだけ有効化する。
    // 'security-uv@tak848-plugins': true,
    // context7 の公式プラグインは `npx -y @upstash/context7-mcp` を起動する。registry からの
    // 都度取得は permission-rules.libsonnet の deny 方針（npx / pnpm dlx 禁止）と衝突するため、
    // remote MCP（https://mcp.context7.com/mcp）を指す自前プラグインへ差し替える。
    // プラグイン名・サーバー名とも context7 のままなので、ツール名は
    // mcp__plugin_context7_context7__* で変わらない。
    // 'context7@claude-plugins-official': true,
    'context7@tak848-plugins': true,
    // gopls-lsp は重いため一律有効化しない。必要なプロジェクトで個別に有効化する。
    // 'gopls-lsp@claude-plugins-official': true,
    // gopls-lazy は大規模 Go モノレポ向けの軽量 LSP プロキシ（mise: github:sivchari/gopls-lazy）。
    // 公式 gopls-lsp と同様、一律有効化せず必要なプロジェクトで個別に有効化する。
    // 'gopls-lazy@tak848-plugins': true,
    // golance は gopls-lazy の後継（mise: github:sivchari/golance）。gopls に依存しない自前実装の
    // LSP サーバー。gopls-lazy と同じ 'go' サーバー名なので、有効化するのはどちらか一方だけにする。
    // 'golance@tak848-plugins': true,
    'aws-knowledge@tak848-plugins': true,
    // freee Remote MCP (https://mcp.freee.co.jp/mcp)。OAuth 認証が必要なため一律有効化せず、
    // 使うときだけ個別に有効化する。
    // 'freee@tak848-plugins': true,
    'codex@openai-codex': true,
  },
  statusLine: {
    type: 'command',
    command: '~/.claude/bin/cc-statusline',
    padding: 2,
  },
  // subagent パネル（subagent 実行中だけプロンプト下に出る行）の本体を差し替える。
  // 既定の `name · description · token count` に代えて、モデル・effort・
  // コンテキスト使用率を出す。statusLine とは別コマンドで、未設定なら既定描画。
  // ref: https://code.claude.com/docs/en/statusline#subagent-status-lines
  subagentStatusLine: {
    type: 'command',
    command: '~/.claude/bin/cc-subagent-statusline',
  },
  permissions: {
    // 起動は acceptEdits。計画が要るときは /plan か Shift+Tab で plan mode に入る。丁寧に計画させたいリポジトリは、
    // そのリポジトリの .claude/settings.local.json（または .claude/settings.json）で permissions.defaultMode を plan にする
    // （Local / Project は User より優先される）。
    // 消すと 2.1.284 からの既定（auto mode）に倒れるので値は明示する。
    defaultMode: 'acceptEdits',
    // auto mode を全面無効化する。許可判定は ccgate（PermissionRequest hook）に一本化しており、
    // auto mode 中は hook が発火せず classifier が代わりに判定してしまうため、classifier を
    // 一切走らせない。CC 2.1.233 で確認した挙動として、この設定を入れると:
    //   - Shift+Tab のサイクルから auto が外れる（手動で入れなくなる）
    //   - permission prompt の「Yes, and switch to auto mode」提案が出なくなる
    //   - 「Auto mode is now Claude Code's default permission mode.」の案内も出なくなる
    // 値は boolean ではなく文字列 'disable'。top-level の disableAutoMode でも同じ効果だが、
    // 設定スキーマ上の定義位置に合わせて permissions 配下に置く。
    disableAutoMode: 'disable',
    allow: [
      'List(*)',
      'Bash(ls *)',
      'Bash(cp *)',
      'Bash(mkdir *)',
      'Bash(curl *)',
      'Bash(touch *)',
      'Bash(mktemp *)',
      'Bash(codex exec *)',
      'Bash(codex-review-exec *)',
      'Read(.codex-reviews/*)',
      'Edit(.codex-reviews/*)',
      'Bash(lsof *)',
      'Bash(awk *)',
      'Bash(sed *)',
      'Bash(wget *)',
      'Bash(ps *)',
      'Bash(top *)',
      'Bash(which *)',
      'Bash(uuidgen)',
      'Bash(find *)',
      'Bash(grep *)',
      'Bash(rg *)',
      // Web ページ本文を WebFetch のモデル要約を挟まず clean な Markdown で取得（読み取り専用）
      'Bash(defuddle parse:*)',
      'Fetch(https://*)',
      // 'WebFetch(https://*)',
      'Bash(pnpm *)',
      'Bash(make *)',
      'Bash(true)',
      'Bash(echo *)',
      'Bash(printf *)',
      'Bash(head *)',
      'Bash(wc *)',
      'Bash(diff *)',
      'Bash(file *)',
      'Bash(date *)',
      'Bash(mise where *)',
      'Bash(mise registry *)',
      'Bash(mise settings *)',
      'Bash(mise doctor *)',
      'Bash(mise latest *)',
      'Bash(mise search *)',
      'Bash(mise --version)',
      'Bash(mise ls *)',
      'Bash(mise current *)',
      'Bash(mise plugins ls *)',
      // rmは都度確認
      // "Bash(rm *)",
      'Bash(go test *)',
      'Bash(go build *)',
      'Bash(go fmt *)',
      'Bash(go doc *)',
      'Bash(go vet *)',
      'Bash(gofmt *)',
      'Bash(gh pr list *)',
      'Bash(gh pr view *)',
      'Bash(gh pr diff *)',
      'Bash(gh pr status *)',
      'Bash(gh repo view *)',
      'Bash(gh issue list *)',
      'Bash(gh issue view *)',
      'Bash(gh issue create *)',
      'Bash(gh issue edit *)',
      'Bash(gh search *)',
      'Bash(gh release view *)',
      'Bash(gh pr checks *)',
      'Bash(gh run view *)',
      // PR artifact は、読む操作と、自分の artifact を名前で作る・置き換える publish を許可する。
      // edit / delete はここに入れず ccgate の判定に回す（番号を指定するとほかの人の artifact も書き換え・削除でき、delete は戻せない）
      'Bash(gh pr-artifact list *)',
      'Bash(gh pr-artifact ls *)',
      'Bash(gh pr-artifact view *)',
      'Bash(gh pr-artifact publish *)',
      'Bash(git status *)',
      'Bash(git switch *)',
      'Bash(git restore *)',
      'Bash(git add *)',
      'Bash(git commit *)',
      'Bash(git push *)',
      'Bash(git log *)',
      'Bash(git show *)',
      'Bash(git describe *)',
      // checkoutは都度確認
      // "Bash(git checkout *)",
      'Bash(git remote set-url *)',
      'Bash(git pull *)',
      'Bash(git fetch *)',
      'Bash(git reset *)',
      'Bash(git cherry-pick *)',
      // docker composeは都度確認
      // "Bash(docker compose *)",
      'Bash(docker compose ps *)',
      //   'mcp__puppeteer__puppeteer_screenshot',
      //   'mcp__puppeteer__puppeteer_navigate',
      //   'mcp__puppeteer__puppeteer_click',
      //   'mcp__puppeteer__puppeteer_type',
      //   'mcp__puppeteer__puppeteer_evaluate',
      //   'mcp__puppeteer__puppeteer_fill',
      // 'mcp__playwright__browser_navigate',
      // 'mcp__playwright__browser_type',
      // 'mcp__playwright__browser_click',
      // 'mcp__playwright__browser_wait_for',
      // 'mcp__playwright__browser_take_screenshot',
      // 'mcp__playwright__browser_press_key',
      // 'mcp__playwright__browser_console_messages',
      // 'mcp__playwright__browser_snapshot',
      // // ブラウザの終了は、自動で行いはしてもらうが確認を必要とする
      // //   'mcp__playwright__browser_close',
      // 'mcp__playwright__browser_tab_list',
      // 'mcp__playwright__browser_resize',

      // 'mcp__gemini-cli__googleSearch',  // gemini-cli は廃止し agy へ移行

      'WebSearch',
      'WebFetch(domain:docs.anthropic.com)',
      'WebFetch(domain:docs.devin.ai)',
      'WebFetch(domain:devin.ai)',
      'WebFetch(domain:developers.openai.com)',
      // MCP のツール（context7 / Devin / AWS Knowledge。GitHub は Codex 用）は .chezmoidata/mcp-auto-approve.yaml から作る。
    ] + mcpAllow,
    deny: permissionRules.permissionsDeny,
  },
  // permissions.disableAutoMode により auto mode 自体が無効なので、以下の autoMode
  // classifier ルールは現状どこからも参照されない。auto mode を再有効化したくなったときに
  // すぐ戻せるよう温存してある。
  autoMode: {
    environment: autoModeRules.environment,
    allow: autoModeRules.allow,
    soft_deny: autoModeRules.soft_deny,
  },
  // plan mode 中に auto mode classifier が read-only tool を auto-allow し、
  // ccgate（PermissionRequest hook）をバイパスするのを止める。許可判定は ccgate に一本化する。
  // CC 2.1.186 で入った plan-mode read-only auto-allow 挙動への対処。
  // 未設定（デフォルト）は true 扱い（cBr() の `!== false` 判定）のため、明示的に false にする必要がある。
  // permissions.disableAutoMode 追加後は冗長だが、二重の保険として残す。
  useAutoModeDuringPlan: false,
  model: 'claude-opus-5-5[1m]',
  // model: 'opus',

  // 無効らしい
  // toolPermissions: {
  //   // Puppeteer
  //   mcp__puppeteer: 'session',
  //   mcp__puppeteer__puppeteer_navigate: 'allow',
  //   mcp__puppeteer__puppeteer_screenshot: 'allow',
  //   mcp__puppeteer__puppeteer_click: 'session',
  //   mcp__puppeteer__puppeteer_type: 'session',
  //   mcp__puppeteer__puppeteer_evaluate: 'session',

  //   // Playwright
  //   mcp__playwright: 'session',
  //   mcp__playwright__playwright_navigate: 'allow',
  //   mcp__playwright__playwright_screenshot: 'allow',
  //   mcp__playwright__playwright_click: 'session',
  //   mcp__playwright__playwright_fill: 'session',
  //   mcp__playwright__playwright_select: 'session',
  //   mcp__playwright__playwright_evaluate: 'session',
  // },

  // https://docs.anthropic.com/en/docs/claude-code/settings#environment-variables
  env: {
    USE_BUILTIN_RIPGREP: '1',
    BASH_DEFAULT_TIMEOUT_MS: '600000',
    DISABLE_AUTOUPDATER: '1',
    // remote-control の eligibility チェック等がブロックされるため無効化
    // CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC: '1',
    MCP_TIMEOUT: '600000',
    MCP_TOOL_TIMEOUT: '600000',
    MAX_MCP_OUTPUT_TOKENS: '100000',  // default: 25000
    // CLAUDE_CODE_AUTO_COMPACT_WINDOW は設定しない（Claude Code の既定に任せる。dot_zshenv.tmpl でコメントアウト）。
    // 戻すときも、claudex（proxy 経由で GPT-6.1 Sol を使う）が context 長に合わせて上書きできるよう、
    // settings.json 側ではなく dot_zshenv.tmpl に置く
    // adaptive thinking (effortLevel) が有効な場合、以下は不要
    // MAX_THINKING_TOKENS: '31199',
    // CLAUDE_CODE_DISABLE_ADAPTIVE_THINKING: '1',  // これを設定すると MAX_THINKING_TOKENS に戻る

    // fullscreen rendering のマウスクリック機能（select メニューのクリック選択・click-to-expand 等）
    // を無効化する。ダイアログ表示直後の意図しないクリックで選択肢が勝手に確定する事故を防ぐ。
    // ホイールスクロールは維持される（CLAUDE_CODE_DISABLE_MOUSE と違いキャプチャ自体は残る）。
    // ref: https://code.claude.com/docs/en/fullscreen#keep-native-text-selection
    CLAUDE_CODE_DISABLE_MOUSE_CLICKS: '1',
    CLAUDE_CODE_DISABLE_FEEDBACK_SURVEY: '1',
    // DISABLE_TELEMETRY はフィーチャーフラグ(Statsig)の取得も停止してしまうため無効化
    // ref: https://zenn.dev/m0370/articles/d7e77adebd0ba8
    // DISABLE_TELEMETRY: '1',
    DISABLE_ERROR_REPORTING: '1',
    DISABLE_NON_ESSENTIAL_MODEL_CALLS: '1',
    CLAUDE_BASH_MAINTAIN_PROJECT_WORKING_DIR: '1',
    // 2.1.217 で subagent に 2 つの上限が入った。
    // - 同時実行数の上限（既定 20）。既定のまま明示（暴走防止のため上げすぎない）
    // - subagent からの nested spawn 禁止（既定は深さ 1 相当）。1 段だけネスト委譲を許可する。
    //   claudex（GPT-6.1 Sol）利用時に subagent が無限に生成されることがあるため深くしない
    CLAUDE_CODE_MAX_CONCURRENT_SUBAGENTS: '20',
    CLAUDE_CODE_MAX_SUBAGENT_SPAWN_DEPTH: '2',
    // 実験的 Agent Teams は無効化する。teammate（subagent）の permission request が
    // PermissionRequest hook を経由せず端末の手動プロンプトに直行し、ccgate による許可判定が
    // バイパスされる既知バグ（anthropics/claude-code#23983, open）があるため。
    // 許可制御を ccgate に一本化している運用と両立しない。upstream 修正後に再検討する。
    // CLAUDE_CODE_EXPERIMENTAL_AGENT_TEAMS: '1',
  },
  // server-side advisor tool（実験的）。方針を決める前・同じエラーが繰り返すとき・完了を宣言する前などに
  // Claude が第二のモデルへ会話全体を渡して意見を求める。呼ぶタイミングはモデル側が決める。
  // advisor は main model 以上の能力が要求され、main が Opus 5.5 だと Fable か同等以上しか受け付けない
  // （Sonnet を指定しても pairing 検証で落ちて advisor 無しで飛ぶ）。
  // プランによっては Fable advisor に usage credits への請求の同意が要る。未同意だと advisor が付かないので、
  // その場合は /model fable で同意する。claudex では advisor は効かない（server tool が proxy を通らず、
  // 未認識モデルにはそもそも attach されない）。
  advisorModel: 'fable',
  // 値は low / medium / high / xhigh のみで、max は effortLevel でも modelSettings でも受け付けない
  // （--effort max / /effort max のセッション単位のみ）。
  // ユーザー設定（~/.claude/settings.json）の top-level effortLevel は、/effort がモデル別になる前の旧形式として
  // 扱われ、CC のバイナリに埋め込まれた既存モデルの一覧（claude-opus-5 / claude-sonnet-5 / claude-fable-5-1 まで）
  // と未認識 ID（gpt-* など）にしか効かない。以降に出たモデルは各モデルの既定 effort で起動する
  // （2.1.280 の "no longer apply to newly released models" の実体。2.1.284 のバイナリで確認）。
  // 新しいモデルは下の modelSettings に明示すること。
  effortLevel: 'xhigh',
  // モデル別の effort（CC 2.1.251+）。上の effortLevel より優先され、/effort もここに書き込む。
  // キーは canonical name で書けば、その alias・日付サフィックス付き・[1m] 付きの ID も同じエントリにマッチする。
  // Fable 5.2 / 5.1 と GPT-6 Astra（claudex / claudeap / gpt-review が使う）は high に下げる。
  // Fable 5.2（2.1.321 で fable エイリアスの既定になった）は上の一覧より後に出たので effortLevel が効かない。
  // モデルの既定も high（API docs の models overview）だが、他のモデルと揃えて明示する。
  // Fable 5.1 は /model claude-fable-5-1 で戻したとき用に残す。
  // Opus 5.5 / Sonnet 5.5 は上の effortLevel が効かず、モデルの既定の medium で起動していたので xhigh を明示する。
  // Haiku 4.5 は effort 自体に非対応なので書かない。
  // gpt-* のような未認識 ID もキーに書けば primary / subagent の両方で output_config.effort に反映される
  // （捕捉サーバーで確認済み）。ただし未認識 ID には alias 展開が無いので、-fast 別名は別エントリが要る。
  modelSettings: {
    'claude-opus-5-5': { effortLevel: 'xhigh' },
    'claude-sonnet-5-5': { effortLevel: 'xhigh' },
    'claude-fable-5-2': { effortLevel: 'high' },
    'claude-fable-5-1': { effortLevel: 'high' },
    'gpt-6-astra': { effortLevel: 'high' },
    'gpt-6-astra-fast': { effortLevel: 'high' },
  },
  // alwaysThinkingEnabled は adaptive thinking (effortLevel) により不要
  // alwaysThinkingEnabled: true,  // https://github.com/anthropics/claude-code/issues/8780
  hooks: {
    PostToolUse: [
      {
        matcher: 'Write|Edit|MultiEdit',
        hooks: [
          // {
          //   type: 'command',
          //   command: "jq -r '.tool_input.file_path | select(endswith(\".js\") or endswith(\".ts\") or endswith(\".jsx\") or endswith(\".tsx\"))' | xargs -r npx prettier --write",
          // },
          {
            type: 'command',
            command: "jq -r '.tool_input.file_path | select(endswith(\".go\"))' | xargs -r gofmt -w",
          },
        ],
      },
      {
        matcher: '',
        hooks: [
          {
            type: 'command',
            command: '~/.claude/bin/cc-post-tool-use',
          },
          {
            // CC_STOP_GATE_PAUSE_TOOLS のツールを main agent が呼んだら continue: false で turn を終える。
            // CC_STOP_GATE_PAUSE_REJECT_KEYS のキーが false の結果では止めない。
            // この終わり方では Stop hook が発火しない。変数が未設定なら stdin も読まずに終わる。
            type: 'command',
            command: '~/.claude/bin/cc-stop-gate pause-tool',
            timeout: 5,
          },
        ],
      },
    ],
    // tool 呼び出しの前に書いた text がサーバー側で要約され、原文がユーザーに届かなかったことを
    // 検出して、ターン最後の text で書き直すようモデルに伝える（anthropics/claude-code#74558）。
    // PostToolBatch は matcher を持たず、並列の tool 呼び出しでも 1 回だけ発火する。
    PostToolBatch: [
      {
        hooks: [
          {
            type: 'command',
            command: '~/.claude/bin/cc-narration-check',
            timeout: 10,
          },
        ],
      },
    ],
    PreToolUse: permissionRules.preToolUseHooks + [
      {
        matcher: 'Write|Edit|MultiEdit',
        hooks: [
          {
            type: 'command',
            command: '~/.claude/bin/cc-check-mojibake',
          },
        ],
      },
      {
        matcher: 'Bash',
        hooks: [
          {
            type: 'command',
            command: '~/.claude/bin/cc-push-guard',
            // 確認処理の30秒に、子プロセス終了と結果返却の猶予を足す。
            timeout: 40,
            statusMessage: 'push 先とマージ済みブランチを確認中',
          },
        ],
      },
    ],
    PermissionRequest: [
      {
        matcher: '',
        hooks: [
          {
            type: 'command',
            // CCGATE=0 で起動したセッションは ccgate を呼ばず、Claude Code の通常の確認に戻す（何も出力しなければ判定なし）
            command: '[ "${CCGATE:-1}" = 0 ] || ccgate claude',
          },
        ],
      },
    ],
    Notification: [
      {
        matcher: '',
        hooks: [
          {
            type: 'command',
            command: '~/.claude/bin/cc-notification',
            async: true,
          },
        ],
      },
    ],
    Stop: [
      {
        matcher: '',
        hooks: [
          {
            type: 'command',
            command: '~/.claude/bin/cc-stop',
            async: true,
          },
          {
            // 完遂確認は同期。編集センサーや内部 TODO、transcript には依存しない。
            type: 'command',
            command: '~/.claude/bin/cc-stop-gate',
            timeout: 35,
            statusMessage: 'plan / 依頼の完遂と git / PR を確認中',
          },
        ],
      },
    ],
  },
}
