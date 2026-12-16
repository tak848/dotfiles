---
paths:
  - "dot_config/mise/conf.d/**"
  - "run_onchange_after_30-mise-bootstrap.sh.tmpl"
  - "run_once_before_00-install-essentials.sh.tmpl"
  - "dot_zprofile.tmpl"
  - ".chezmoiignore"
---

# macOS のパッケージと設定（mise bootstrap）

macOS の Homebrew の formula / cask と macOS の設定（`defaults write` 相当）は、`dot_config/mise/conf.d/macos.toml` に宣言し、mise の `mise bootstrap` で入れる。Homebrew 本体（brew コマンド）は入れない。mise は bottle や cask の配布物を自分で取得し、Homebrew の API にある sha256 と照合して /opt/homebrew と /Applications に入れる（公式 docs の bootstrap/packages/brew、brew-cask）。

## 仕組み

- `[bootstrap]` の宣言は `mise bootstrap`（や `mise bootstrap packages apply` 等）を実行したときだけ適用される。`mise install`、`mise activate`、shim は読まない（公式 docs の bootstrap の冒頭）
- 宣言は `~/.config/mise/conf.d/macos.toml` に置く。mise は `~/.config/mise/conf.d/*.toml` をグローバルの設定として `config.toml` より先に読む。`.chezmoiignore` で macOS 以外には配らないので、リモート環境（Linux）の mise の設定は変わらない。`config.toml` に書くと、`brew:` は Linux でも linuxbrew（/home/linuxbrew/.linuxbrew）に入れようとするので、全部に `os = "macos"` が要る
- 適用は `run_onchange_after_30-mise-bootstrap.sh.tmpl` が、macos.toml が変わったときに `mise bootstrap --only packages,macos-defaults --yes` で行う。`packages` は Command Line Tools の確認（`[bootstrap.macos] command_line_tools`。無ければ softwareupdate で入れる）とパッケージ、`macos-defaults` は `[bootstrap.settings.macos]`。tools や dotfiles の part は chezmoi と `run_onchange_after_10` が受け持つので動かさない
- 30 は `.chezmoiignore` で、macOS で stdin が端末のときだけ実行する。pkg の cask（multipass）、/opt/homebrew が無いときの prefix の作成、Command Line Tools のインストールが sudo を使い、端末が無いと mise はパスワードを待たずに失敗するため（公式 docs の bootstrap/packages の Root privileges and sudo）。install.sh を流す自動のセットアップでは外れ、外した回は実行も記録もされないので、次に Mac の端末から apply したときに実行される（12 の zsh 補完と同じ。CLAUDE.md の run_ スクリプトの節）
- `apply` は入っていないものを入れる。最新版への更新は `mise bootstrap packages upgrade` を手で実行する。`auto_updates` の cask（ghostty など）はアプリが自分で更新する
- 宣言から消しても入っているものは消えない。`mise bootstrap packages prune` は宣言に無い formula を、Homebrew が入れたものも含めて消すので、30 では使わない。使うなら `--dry-run` で中身を確かめる
- formula も cask も Homebrew は最新版しか配らないので、版は固定できず値は `"latest"` にする。mise.lock の docs に bootstrap の記述は無く、lock で固定する仕組みは見当たらない

## Homebrew が入れたものとの関係

- Homebrew が入れた formula と cask は、mise も入っているものと数える（Homebrew がある Mac で `mise bootstrap packages status` を実行し、宣言した 13 件がすべて installed になった）
- Homebrew が入れた cask は mise が触らず、`apply` も `upgrade` もしない（公式 docs の brew-cask の Casks installed by Homebrew）。Homebrew を使っていた Mac では、それらは brew コマンドが残っている間は Homebrew の管理のまま。mise の管理に移すには入れ直す
- mise が入れた cask は Homebrew から見えず、`brew upgrade` の対象にならない
- `.zprofile` は `brew shellenv zsh` の出力と同じ環境変数（`HOMEBREW_PREFIX`、PATH の bin / sbin、fpath の site-functions、MANPATH、INFOPATH）を固定で書く。brew コマンドが無いので `brew shellenv` は呼べない。`HOMEBREW_REPOSITORY` は brew 本体の置き場なので外した。mise の brew は Intel の Mac では formula を入れないので、Apple Silicon だけに書く

## tap の cask と Ruby

- Homebrew の API のメタデータを公開していない tap（`manaflow-ai/cmux`、`nikitabobko/tap`）の cask は、mise が tap の Ruby の定義を評価して読む。Ruby 3 以上が要り、PATH 上の ruby（mise の shim は除く）、mise が入れた ruby、の順に探し、どちらも無ければ mise が ruby の最新版を入れる（mise 2026.12.8 の `crates/mise-system-packages/src/brew/tap.rs` の `ruby_for_metadata` と `src/system/packages_host.rs` の `provision_ruby`）。macOS の /usr/bin/ruby は 2.6 なので、最初の apply で mise が ruby を入れる。Homebrew の portable Ruby はこの探索に入っていない
- `--dry-run` と `status` は ruby を入れないので、この 2 件は `requires Ruby 3 or newer` のエラーになる。Homebrew の portable Ruby（3.4.3）を PATH の先頭に置いて `status` を実行すると、2 件とも installed になった（tap の定義を評価できた）

## macOS の設定

- `[bootstrap.settings.macos.defaults."<domain>"]` に domain ごとに書く。mise は値の型も比べ、型が違えば書き直す（整数の 1 は true と一致しない）。KeyRepeat / InitialKeyRepeat / tilesize / largesize は System Settings が実数で書くので実数で書く。名前付きのキー（`[bootstrap.settings.macos.keyboard]` の `key_repeat` など）は整数で書くので使わない
- 今入れている値は、この Mac の `defaults read` の値から、macOS の既定と違うものを選んだ。この Mac で `mise bootstrap macos defaults status` を実行し、すべて set（書き直しなし）になった
- mise は宣言を消しても値を戻さない（`defaults delete` を手で実行する）。Dock / Finder は再起動しないので、変えたら `killall Dock Finder` を実行する

## 確かめていないこと

- まっさらな Mac で mise が formula / cask を新しく入れるところ（この Mac では Homebrew が入れたものを認識しただけ）。特に pkg の multipass
- 30 の実際の実行（この Mac で最初に実行すると ruby が入る）
