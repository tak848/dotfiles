# dotfiles

chezmoi で管理している個人用 dotfiles リポジトリです。macOS / Linux 対応。

## セットアップ

### 事前条件（macOS）

macOS では、Xcode Command Line Tools が必要です：

```bash
xcode-select --install
```

インストール完了を待ってから、次のステップに進んでください。

### 初回インストール

```bash
sh -c "$(curl -fsLS get.chezmoi.io)" -- init --apply tak848
```

### 既存環境での更新

```bash
chezmoi update
```

## ツール管理

### 構成

```
~/.local/bin/mise (bootstrap スクリプト)
  └─ mise (統合ツール管理)
       ├─ ランタイム: go, node, pnpm
       ├─ CLI ツール: fzf, ripgrep, starship, direnv, etc.
       ├─ npm グローバルパッケージ
       ├─ aqua CLI（repo ごとの aqua.yaml 用）
       └─ mise bootstrap（macOS のみ。Homebrew の formula / cask と macOS の設定。brew コマンドは使わない）
```

## 主な機能

### 自動セットアップ

初回起動時に以下を自動インストール：

- mise（統合ツール管理、bootstrap 方式）
- zinit（zsh プラグインマネージャー）
- macOS では、Homebrew の formula / cask と macOS の設定（`dot_config/mise/conf.d/macos.toml`。端末から apply したときだけ）

### Git Worktree 管理関数

- `gwt` - worktree 間の移動
- `gwc` - 新規 worktree の作成（`--pr <URL|番号>` で PR から作成可能）
- `gwr` - worktree の削除

### ローカル設定（Git 管理外）

- `~/.zshrc.local` - マシン固有の環境変数やエイリアス
- `~/.zsh/local/*.zsh` - ローカル関数

## ディレクトリ構造

```
~/
├── .local/bin/
│   └── mise              # mise bootstrap スクリプト
├── .config/
│   └── mise/             # mise 設定
│       ├── config.toml
│       ├── conf.d/macos.toml  # macOS のパッケージと設定（macOS のみ）
│       └── mise.lock
├── .zsh/
│   ├── functions/        # 共有関数（Git 管理）
│   └── local/            # ローカル関数（Git 管理外）
├── .zshenv               # PATH, 環境変数
├── .zprofile             # mise shims（IDE 連携）
├── .zshrc                # インタラクティブ設定
└── .zshrc.local          # マシン固有設定（Git 管理外）
```

## カスタマイズ

### ツールの追加

```bash
# dot_config/mise/config.toml に追加後
mise lock
mise install
```

## トラブルシューティング

```bash
# 管理ファイル一覧
chezmoi managed

# 変更差分を確認
chezmoi diff

# 設定をリセット
chezmoi init --apply tak848
```
