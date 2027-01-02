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
  // ツール呼び出しは短い要約で表示し、入出力の全文は Ctrl+O（transcript mode）で見る。既定も false だが、
  // どの settings にも無いと ~/.claude.json に残った古い値が使われるので明示する。
  // viewMode: 'default' でも同じ表示になるが、/focus で選んだ表示を起動のたびに上書きするので使わない。
  // ref: https://code.claude.com/docs/en/settings-reference#verbose
  verbose: false,
  // fullscreen rendering（research preview）。classic renderer は再描画のたびに scrollback を
  // 破壊する既知バグがあり、上スクロールで表示が崩れるため fullscreen に切り替える。
  // 履歴検索は Ctrl+O（transcript mode）→ `[` で native scrollback に書き出して Cmd+F。
  // ref: https://code.claude.com/docs/en/fullscreen
  tui: 'fullscreen',
  // auto-memory を全プロジェクトで一律無効化。false で読み書き・memory ディレクトリ生成を停止する。
  // 規約・コンテキストは CLAUDE.md / AGENTS.md / CLAUDE.local.md に集約する方針。
  // ref: https://code.claude.com/docs/en/memory#enable-or-disable-auto-memory
  autoMemoryEnabled: false,
  // ターン終わりの `done 6:05 PM` と transcript viewer の時刻を 24 時間表記にする（2.1.257+）。
  timeFormat: '24-hour',
  // Bash のコマンド出力を Claude がそのまま受け取る上限（文字数）。既定は 30,000 で、超えた分はファイルに
  // 保存されて Claude には先頭の一部とパスが渡る。MAX_MCP_OUTPUT_TOKENS（下の env）を上げているのと同じ理由で
  // 上げる。Claude Code は 4,000〜128,000 に丸める（2.1.261+）。
  bashOutputMaxChars: 100000,
  // 200K トークンを超える会話を約 54 分放置すると、prompt cache が切れる前に自動で compact する
  // idle compaction（2.1.299+）を止める。戻ったときに全体を読み直す代わりに、要約で細部を失わない。
  idleCompaction: false,
  // auto-compact の閾値を 1M にする（Opus 5.6 では約 967K で compact する）。2.1.334 から、1M のモデル
  // （Opus 5.6 / Sonnet 5.6 / Haiku 5.5 / Fable など）の既定 auto が 400K 付近（約 367K で compact）になった
  // （公式 docs model-config "Compaction near 400K on a 1M model"）。/autocompact や一度だけ出る
  // 「Autocompact now defaults to 400k tokens」への答えは ~/.claude/settings.json の modelSettings に保存されるが、
  // 次に jsonnet から作り直したときに消える。ここで全モデルに指定する。値は各モデルの context window で
  // 頭打ちになる（200K のモデルは 200K、claudex の gpt-* は CLAUDE_CODE_MAX_CONTEXT_TOKENS の 872K）。
  autoCompactWindow: 1000000,
  // Remote Control を各セッションの起動時に自動で繋ぐ。以前は settings.json では読まれず ~/.claude.json に
  // 書いていた（#488）が、今は user settings のキーとして読まれる（公式 docs remote-control
  // "Enable Remote Control for all sessions"）。~/.claude.json に残った古い値も読まれる。
  remoteControlAtStartup: true,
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
    // subagent の行（実行中だけプロンプトの下に出る行）に、モデル・effort・コンテキスト使用率を出す mod。
    // 以前の subagentStatusLine のコマンド（go/cmd/cc-subagent-statusline）の置き換え。2.1.346 で
    // subagentStatusLine は mods に移るよう非推奨になった。
    'agent-row@tak848-plugins': true,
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
      'Bash(ls *)',
      'Bash(cp *)',
      'Bash(mkdir *)',
      'Bash(curl *)',
      'Bash(touch *)',
      'Bash(mktemp *)',
      'Bash(codex exec *)',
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
      // PR artifact は edit / delete も含めて確認なしで扱わせる
      'Bash(gh pr-artifact *)',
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
      'WebSearch',
      // Claude Code の docs は code.claude.com、Claude API の docs は platform.claude.com に移った。
      // docs.anthropic.com は移転前の URL を開いたとき用に残す。
      'WebFetch(domain:code.claude.com)',
      'WebFetch(domain:platform.claude.com)',
      'WebFetch(domain:docs.anthropic.com)',
      'WebFetch(domain:docs.devin.ai)',
      'WebFetch(domain:devin.ai)',
      'WebFetch(domain:developers.openai.com)',
      // Claude Platform（2.1.349 で入った built-in プラグイン。Claude API の docs を検索する、読み取りだけの MCP）。
      // Codex には無いので、Codex と共用の .chezmoidata/mcp-auto-approve.yaml ではなくここに書く。
      'mcp__plugin_claude-platform_docs__search_docs',
      'mcp__plugin_claude-platform_docs__get_doc',
      'mcp__plugin_claude-platform_docs__get_navigation',
      'mcp__plugin_claude-platform_docs__get_api_endpoint',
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
  model: 'claude-opus-5-6[1m]',

  // https://code.claude.com/docs/en/env-vars
  env: {
    USE_BUILTIN_RIPGREP: '1',
    BASH_DEFAULT_TIMEOUT_MS: '600000',
    // Claude Code の版は mise（aqua backend）で固定しているので、自動更新に加えて手動の `claude update` /
    // `claude install` も止める（DISABLE_AUTOUPDATER より強い。`claude plugin install` / `update` は止まらない
    // ことを、隔離した CLAUDE_CONFIG_DIR で 2.1.353 を使って確かめた）。
    DISABLE_UPDATES: '1',
    // remote-control の eligibility チェック等がブロックされるため無効化
    // CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC: '1',
    MCP_TIMEOUT: '600000',
    MCP_TOOL_TIMEOUT: '600000',
    MAX_MCP_OUTPUT_TOKENS: '100000',  // default: 25000
    // CLAUDE_CODE_AUTO_COMPACT_WINDOW は設定しない（Claude Code の既定に任せる。dot_zshenv.tmpl でコメントアウト）。
    // 戻すときも、claudex（proxy 経由で GPT-6.1 Sol を使う）が context 長に合わせて上書きできるよう、
    // settings.json 側ではなく dot_zshenv.tmpl に置く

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
    CLAUDE_BASH_MAINTAIN_PROJECT_WORKING_DIR: '1',
    // subagent の 2 つの上限。今の Claude Code の既定と同じ値を明示しておき、既定がまた変わっても
    // 上限が気づかないうちに変わらないようにする。
    // - 同時実行数。既定は 2.1.349 から 64（メモリ 4GB 以下は 32）で、それ以前は 20
    // - main の会話の下に何段まで subagent を置けるか。既定は 2.1.219 から 3
    CLAUDE_CODE_MAX_CONCURRENT_SUBAGENTS: '64',
    CLAUDE_CODE_MAX_SUBAGENT_SPAWN_DEPTH: '3',
    // 実験的 Agent Teams は無効化する。teammate（subagent）の permission request が
    // PermissionRequest hook を経由せず端末の手動プロンプトに直行し、ccgate による許可判定が
    // バイパスされる既知バグ（anthropics/claude-code#23983, open）があるため。
    // 許可制御を ccgate に一本化している運用と両立しない。upstream 修正後に再検討する。
    // CLAUDE_CODE_EXPERIMENTAL_AGENT_TEAMS: '1',
  },
  // 値は low / medium / high / xhigh のみで、max は effortLevel でも modelSettings でも受け付けない
  // （--effort max / /effort max のセッション単位のみ）。
  // ユーザー設定（~/.claude/settings.json）の top-level effortLevel は、/effort がモデル別になる前の旧形式として
  // 扱われ、Opus 5.5・Sonnet 5.5・Haiku 5.5・Fable 5.2 と、それ以降に出たモデル（Opus 5.6・Sonnet 5.6 など）には
  // 反映されない（公式 docs settings-reference の effortLevel。2.1.280 の "no longer apply to newly released
  // models" の実体）。
  // 反映されるのはそれより前のモデル（claude-opus-5 / claude-sonnet-5 / claude-fable-5-1 など）と、
  // 未認識 ID（modelSettings に書いていない gpt-*。claudex の gpt-6.1-sol など）だけ。
  // 新しいモデルは下の modelSettings に明示すること。
  effortLevel: 'xhigh',
  // モデル別の effort（CC 2.1.251+）。上の effortLevel より優先され、/effort もここに書き込む。
  // キーは canonical name で書けば、その alias・日付サフィックス付き・[1m] 付きの ID も同じエントリにマッチする。
  // Fable 5.2 / 5.1 と GPT-6 Astra（claudex / claudeap / gpt-review が使う）は high に下げる。
  // Fable 5.2（2.1.321 で fable エイリアスの既定になった）はモデルの既定が medium（公式 docs model-config）なので、
  // 他のモデルと揃えて high を明示する。Fable 5.1 は /model claude-fable-5-1 で戻したとき用に残す。
  // Opus 5.6 / Sonnet 5.6（2.1.354 で opus / sonnet エイリアスの既定になった）と Haiku 5.5 はモデルの既定が medium で、
  // 上の effortLevel が反映されないので xhigh を明示する。5.5 のエントリは 5.6 に引き継がれない（2.1.354 の changelog）。
  // Opus 5.5 / Sonnet 5.5 は /model claude-opus-5-5 などで戻したとき用に残す。
  // Haiku 5.5 は 2.1.293 から haiku エイリアスの既定で、effort に対応している（Haiku 4.5 は非対応だった）。
  // 2.1.317 から、main と別のモデルの subagent は session の effort ではなくそのモデルの値を使うので、
  // model: haiku の subagent にはここの値が使われる。
  // gpt-* のような未認識 ID もキーに書けば primary / subagent の両方で output_config.effort に反映される
  // （捕捉サーバーで確認済み）。ただし未認識 ID には alias 展開が無いので、-fast 別名は別エントリが要る。
  modelSettings: {
    'claude-opus-5-6': { effortLevel: 'xhigh' },
    'claude-sonnet-5-6': { effortLevel: 'xhigh' },
    'claude-opus-5-5': { effortLevel: 'xhigh' },
    'claude-sonnet-5-5': { effortLevel: 'xhigh' },
    'claude-haiku-5-5': { effortLevel: 'xhigh' },
    'claude-fable-5-2': { effortLevel: 'high' },
    'claude-fable-5-1': { effortLevel: 'high' },
    'gpt-6-astra': { effortLevel: 'high' },
    'gpt-6-astra-fast': { effortLevel: 'high' },
  },
  hooks: {
    PostToolUse: [
      {
        matcher: 'Write|Edit',
        hooks: [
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
        matcher: 'Write|Edit',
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
          {
            // commit message・PR や issue の本文・コメントを書き込むコマンドから、
            // 出来事を比喩で言う動詞の言い回しを探し、見つかれば deny して書き直させる。
            type: 'command',
            command: '~/.claude/bin/cc-phrase-check',
            timeout: 10,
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
