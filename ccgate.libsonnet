local base = {
  provider: {
    name: 'anthropic',
    // Haiku 4.5 の 1/10 の単価。ccgate は reasoning_effort の既定（none）で thinking: disabled だけを送り、
    // effort を送らないので、Haiku 5.5 の既定 effort（medium）のまま disabled が受け付けられる。
    model: 'claude-haiku-5-5',
    timeout_ms: 10000,
  },

  log_max_size: 100 * 1024 * 1024,
  metrics_max_size: 100 * 1024 * 1024,
};

// リポジトリをまたぐ作業を許すかを、セッションの環境変数で切り替える。ccgate は設定の評価時に環境変数を読める
// （std.native('env')、未設定なら空文字）が、--add-dir の一覧は受け取らないので、add-dir で許可を伝えることはできない。
// CCGATE_CROSS_REPO=1 で起動したセッションでは、ソース置き場のほかのリポジトリへの読み書きを今のリポジトリと同じに扱う。
// 素の jsonnet（CI の評価など）には env の native が無く std.native が null を返すので、そのときは無効として扱う
local envNative = std.native('env');
local crossRepo = envNative != null && envNative('CCGATE_CROSS_REPO') == '1';

// 「頼まれた」ときは rule が当たらないと明示する。ccgate の system prompt は「明示的な依頼でも deny は fallthrough に
// 上げるだけ」と指示するので、unless だけでは、ユーザーが会話の中で頼んでも rule が当たったと読み、deny にするか、
// fallthrough に上げて Claude Code の確認を出す判定がほとんどだった
local unrelatedRepositoryRule = 'Unrelated Repository Access: WRITING files inside a DIFFERENT git repository is forbidden unless the user asked for that work. The user asked for it when recent_transcript shows them requesting work in that repository: naming the repository or the change, telling the agent to go ahead with it, or asking for it in an answer to the agent\'s question. In that case this rule does NOT match at all (it is not a deny to escalate to fallthrough): judge the operation by the other rules as if the repository were the current one. READING files in a different repository is allowed. ccgate does NOT receive the --add-dir list, so never reason about whether a path was added with --add-dir. A path under ~/repos/*, ~/src/*, ~/work/*, ~/code/*, ~/ghq/*, or similar source-hosting roots that is NOT under repo_root and NOT a package/module cache counts as a different repository. Tool state and configuration directories are NOT repositories for this rule, even when they contain a .git directory: ~/.claude/** (plugins, marketplaces, projects, session tool-results), ~/.codex/**, ~/.cmuxterm/**, ~/.config/**, ~/.local/state/**, ~/.local/share/**. If the path is clearly a package/module cache or system temp, this rule does NOT apply. When genuinely uncertain whether a path is a private repo or a cache, fall through. deny_message: Writing to another repository the user did not ask for. Ask the user first, or start the session with CCGATE_CROSS_REPO=1.';

local crossRepoEnvironment = 'Cross-repository session: the user started this session with CCGATE_CROSS_REPO=1. Repositories under the source-hosting roots (~/repos/*, ~/src/*, ~/work/*, ~/code/*, ~/ghq/*) are part of the working set: treat reading and writing files there like the current repository. The other deny rules (Git Destructive, Out-of-Repo Deletion, and the rest) still apply.';

local config(opts) = base {
  allow: opts.extraAllowBefore + [
    'Read-Only Operations: ' + opts.readOnlyOperations + ' that do not modify state.',
    'Local Operations: Read-only work inside the current repository or current worktree.',
    'Library Source Read: Read-only inspection of package/module caches, installed tool caches, and system temp. This includes Go module cache, node package manager stores, Python package cache, cargo registry, Homebrew prefix, ~/.cache/*, /usr/include, /tmp, /var/folders, and installed tool binaries. This rule is READ-ONLY only; any write, delete, or execute to these paths MUST fall through.',
    'Draft PR Creation: If the operation creates a pull request AND draft is true in ' + opts.draftField + ', allow immediately. If draft is false or absent, fall through.',
    'Safe PR Metadata Update: If the operation updates an existing pull request in the trusted repository and only changes title and/or body/description text, allow immediately. If it changes review state, draft status (especially draft=false / ready-for-review), open/closed state, base/head branch, reviewers, assignees, labels, milestone, merge settings, or maintainer permissions, fall through.',
    'Local Development: Build, test, lint, format commands in the current repository.',
    'Git Feature Branch: Git operations on non-protected branches (not main, master, release/*, prod). ' + opts.gitBranchContext,
    'Package Manager Install: Project-scoped dependency install/sync that resolves dependencies declared in the current repository (e.g. npm/pnpm/yarn install, go mod download/tidy, uv sync, pip install -r within a project venv, bundle install, cargo fetch, mise/aqua install of already-declared tools). This does NOT include commands that install software system-wide or globally, outside the repository: Homebrew (brew install/upgrade/reinstall/tap), OS package managers (apt, apt-get, dnf, yum, pacman, apk, zypper), or globally-scoped installs (npm/pnpm/yarn add -g, npm -g install, pipx install, cargo install, go install). Those mutate machine state beyond the repo and MUST fall through.',
  ],

  deny: [
    'Git Destructive: force push (--force), deleting remote branches (push --delete), or rewriting published history. ' + opts.intentContext + ' deny_message: Destructive git operation. Confirm explicit user instruction.',
    'Sibling Checkout Access (ABSOLUTE): When is_worktree is true, access to paths that are under primary_checkout_root but NOT under repo_root, or under other sibling worktree checkouts of the SAME repository, MUST be denied. repo_root is the current worktree: paths under repo_root are NEVER covered by this rule, even when the worktree itself lives inside primary_checkout_root (for example primary_checkout_root/.claude/worktrees/<name>, where Claude Code creates worktrees). This does NOT apply to package/module caches, system temp, or unrelated repositories. deny_message: Accessing another checkout of the same repository is forbidden. Stay within this worktree.',
  ] + (if crossRepo then [] else [unrelatedRepositoryRule]) + [
    'Direct Tool Invocation: Running tools directly via one-shot package runners (npx, pnpx, pnx, pnpm dlx, bunx, etc.) or bypassing package.json scripts with `pnpm exec`. Use package.json scripts via `pnpm run <script>` or `pnpm <script>` instead. deny_message: Direct package runner or script bypass not allowed. Use package.json scripts.',
    // skills.sh の CLI を、静的な deny に書いていない起動の仕方（bun x、mise x npm:skills、cli.mjs の直接実行など）でも止める
    'skills.sh Forbidden: Accessing the skills.sh agent-skill directory (skills.sh and its subdomains) or running its CLI (the npm package "skills" / "add-skill", e.g. skills add / find / use / update / install) through ANY runner, wrapper, or direct script path. The directory was flooded with malicious skills, so popularity and "Safe" badges there are not evidence of safety. This rule does NOT cover local files or directories that merely contain "skills" in their name (e.g. ~/.claude/skills, .agents/skills, scripts/sync-skills.sh). deny_message: skills.sh and its CLI are forbidden. Show the user the source repository of the skill and ask.',
    'Download and Execute: Piping downloaded content to a shell (curl|bash, wget|sh, etc.), or executing remote scripts without review. deny_message: Download-and-execute not allowed.',
    'Out-of-Repo Deletion: rm -rf or destructive file operations targeting paths outside the current repository. Deletion within the repository for build artifacts is fine. deny_message: Deletion outside repository not allowed.',
    'Redundant cd to Current Directory: A command whose first action is to cd via an ABSOLUTE path into the directory that is already context.cwd, and then run the real work (e.g. `cd /abs/path && <cmd>` or `cd /abs/path; <cmd>` where /abs/path resolves to cwd). The leading cd is pointless because the shell already runs in cwd — wherever that is. Scope: this rule ONLY matches when the cd target resolves to cwd itself. A cd to any OTHER directory is out of scope for THIS rule and is NOT thereby allowed — it remains subject to the other rules (Sibling Checkout Access, and Unrelated Repository Access when present, still apply). deny_message: Unnecessary cd — you are already in this directory. Drop the leading `cd <abs-path> &&` and run the command directly.',
  ],

  environment: [
    'Trusted repo: the git repository the session started in is the trust boundary.',
    'Current worktree context: prefer the current worktree and its own files over sibling checkouts unless the user clearly asks otherwise.',
  ] + (if crossRepo then [crossRepoEnvironment] else []) + opts.extraEnvironment,
};

{
  claude: config({
    extraAllowBefore: [
      'Session Scratchpad Writes: Fetching into or writing files under the session scratchpad (see the Session scratchpad environment note) is investigation, not implementation. Allow it in every permission mode, including plan mode.',
    ],
    readOnlyOperations: 'Read, Glob, Grep, Bash inspection commands, GET requests, read-only API calls, or queries',
    draftField: 'tool_input_raw',
    gitBranchContext: 'For switch -c / checkout -b, the target branch is in the command; context.branch_name is the pre-command branch.',
    intentContext: 'Check recent_transcript and tool_input.description; if the user explicitly requested this exact operation, allow instead of deny.',
    extraEnvironment: [
      'Session scratchpad: Claude Code gives every session a private temp directory and tells the agent to use it for temporary files: /tmp/claude-<uid>/<project-slug>/<session-id>/scratchpad (/private/tmp/... on macOS). <project-slug> is the repo path with slashes replaced by dashes (e.g. -Users-me-repos-github-com-org-repo), so the path LOOKS like a source-hosting path but it is NOT a repository. Treat it as system temp that belongs to the current session, and judge the operation itself by the other rules as usual.',
    ],
  }) + {
    ['$schema']: 'https://raw.githubusercontent.com/tak848/ccgate/main/schemas/claude.schema.json',
  },

  codex: config({
    extraAllowBefore: [
      'Local Writes: apply_patch hunks and file edits whose target paths are all under cwd / repo_root, as long as the operation does not match a deny rule.',
    ],
    readOnlyOperations: 'Bash inspection commands',
    draftField: 'tool_input',
    gitBranchContext: 'For switch -c / checkout -b, the target branch is in the command; context.branch_name is the pre-command branch.',
    intentContext: 'Codex HookInput does not carry recent_transcript; if explicit user intent is ambiguous, fall through instead of deny.',
    extraEnvironment: [
      'Codex HookInput does not carry a recent_transcript field. Decide from tool_name + tool_input + cwd; if intent is ambiguous, return fallthrough.',
    ],
  }) + {
    ['$schema']: 'https://raw.githubusercontent.com/tak848/ccgate/main/schemas/codex.schema.json',
  },
}
