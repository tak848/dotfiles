---
paths:
  - "dot_config/mise/conf.d/**"
  - "run_onchange_after_30-mise-bootstrap.sh.tmpl"
  - "run_once_before_00-install-essentials.sh.tmpl"
  - "dot_zprofile.tmpl"
  - "dot_zshenv.tmpl"
  - "dot_bash_profile.tmpl"
  - ".chezmoiignore"
---

# macOS のパッケージと設定（mise bootstrap）

macOS の Homebrew の formula / cask と macOS の設定（`defaults write` 相当）は、`dot_config/mise/conf.d/macos.toml` に宣言し、mise の `mise bootstrap` で入れる。Homebrew 本体（brew コマンド）は入れない。mise は bottle や cask の配布物を自分で取得し、Homebrew の API にある sha256 と照合して /opt/homebrew と /Applications に入れる（公式 docs の bootstrap/packages/brew、brew-cask）。Homebrew の配布物は版を固定できないので、`[tools]` で入れられる CLI の formula（macism、poppler、ffmpeg、vips）は `dot_config/mise/config.toml` の `[tools]` に移して lock している（後述の「版の固定」）。今 macos.toml に書いているのは cask だけ。

## 仕組み

- `[bootstrap]` の宣言は `mise bootstrap`（や `mise bootstrap packages apply` 等）を実行したときだけ適用される。`mise install`、`mise activate`、shim は読まない（公式 docs の bootstrap の冒頭）
- 宣言は `~/.config/mise/conf.d/macos.toml` に置く。mise は `~/.config/mise/conf.d/*.toml` をグローバルの設定として `config.toml` より先に読む。`.chezmoiignore` で macOS 以外には配らないので、リモート環境（Linux）の mise の設定は変わらない。`config.toml` に書くと、`brew:` は Linux でも linuxbrew（/home/linuxbrew/.linuxbrew）に入れようとするので、全部に `os = "macos"` が要る
- `MISE_GLOBAL_CONFIG_FILE` を設定しない。設定するとグローバルの設定がそのファイル 1 つだけになり、`conf.d/*.toml` を読まない（公式 docs の configuration の Global and system config）。以前は `.zshenv` と `.bash_profile` が `~/.config/mise/config.toml` を指して export していて、mise の設定・データ・キャッシュ・状態のディレクトリを一時ディレクトリに向けた環境で、変数があると `mise bootstrap packages status` が `nothing configured` になり、外すと宣言を読んだ。値は mise の既定のファイルと同じなので、外しても config.toml は今までどおり読まれる。mise はグローバルの設定を `MISE_CONFIG_DIR`、無ければ `$XDG_CONFIG_HOME/mise/` から読む（公式 docs の directories）。外す前後で、この Mac の `mise env` の出力は同じで、30 回の実行時間にも差は見えなかった。export をやめる前に開いたシェルから `chezmoi update` を実行すると古い値を受け継ぎ、30 が何もしないで成功として記録されるので、30 は mise を呼ぶ前に `unset MISE_GLOBAL_CONFIG_FILE` する
- 適用は `run_onchange_after_30-mise-bootstrap.sh.tmpl` が、macos.toml が変わったときに `mise bootstrap --only packages,macos-defaults --yes` で行う。`packages` は Command Line Tools の確認（`[bootstrap.macos] command_line_tools`。無ければ softwareupdate で入れる）とパッケージ、`macos-defaults` は `[bootstrap.settings.macos]`。tools や dotfiles の part は chezmoi と `run_onchange_after_10` が受け持つので動かさない
- 30 は `.chezmoiignore` で、macOS で stdin が端末のときだけ実行する。pkg の cask（multipass）、/opt/homebrew が無いときの prefix の作成、Command Line Tools のインストールが sudo を使い、端末が無いと mise はパスワードを待たずに失敗するため（公式 docs の bootstrap/packages の Root privileges and sudo）。install.sh を流す自動のセットアップでは外れ、外した回は実行も記録もされないので、次に Mac の端末から apply したときに実行される（12 の zsh 補完と同じ。CLAUDE.md の run_ スクリプトの節）
- `apply` は入っていないものを入れる。最新版への更新は `mise bootstrap packages upgrade` を手で実行する。`auto_updates` の cask（ghostty など）はアプリが自分で更新する
- 宣言から消しても入っているものは消えない。`mise bootstrap packages prune` は宣言に無い formula を、Homebrew が入れたものも含めて消すので、30 では使わない。使うなら `--dry-run` で中身を確かめる
- formula も cask も Homebrew は最新版しか配らないので、版は固定できず値は `"latest"` にする。値に版を書くと、別の版が入っている間 `status` は `version mismatch` を出し、`apply` と `upgrade` は警告を出して飛ばす（公式 docs の bootstrap/packages/brew と brew-cask の Version pins）。mise.lock の docs に bootstrap の記述は無く、mise 2026.12.8 の `crates/mise-system-packages` にも mise.lock を読み書きする箇所は無い（lock の語が出るのはファイルの排他ロックだけ）

## Homebrew が入れたものとの関係

- Homebrew が入れた formula と cask は、mise も入っているものと数える（Homebrew がある Mac で `mise bootstrap packages status` を実行し、formula を `[tools]` に移す前に宣言していた 13 件のうち 11 件が installed になった。残りの tap の 2 件は次の節の Ruby の理由で error になり、Ruby 3 以上がある状態では installed になった）
- Homebrew が入れた cask は mise が触らず、`apply` も `upgrade` もしない（公式 docs の brew-cask の Casks installed by Homebrew）。Homebrew を使っていた Mac では、それらは brew コマンドが残っている間は Homebrew の管理のまま。mise の管理に移すには入れ直す
- mise が入れた cask は Homebrew から見えず、`brew upgrade` の対象にならない
- `.zprofile` は `brew shellenv zsh` の出力と同じ環境変数（`HOMEBREW_PREFIX`、PATH の bin / sbin、fpath の site-functions、MANPATH、INFOPATH）を固定で書く。brew コマンドが無いので `brew shellenv` は呼べない。`HOMEBREW_REPOSITORY` は brew 本体の置き場なので外した。mise の brew は Intel の Mac では formula を入れないので、Apple Silicon だけに書く

## tap の cask と Ruby

- Homebrew の API のメタデータを公開していない tap（`manaflow-ai/cmux`、`nikitabobko/tap`）の cask は、mise が tap の Ruby の定義を評価して読む。Ruby 3 以上が要り、PATH 上の ruby（mise の shim は除く）、mise の config の ruby、の順に探し、どちらも無ければ mise が ruby を入れる（mise 2026.12.8 の `crates/mise-system-packages/src/brew/tap.rs` の `ruby_for_metadata` と `src/system/packages_host.rs` の `provision_ruby`）。macOS の /usr/bin/ruby は 2.6 で使えない。mise 2026.12.8 のソースと docs に Homebrew の portable Ruby を探す箇所は見当たらず、Homebrew がある Mac の `status` でも使われなかった
- config に ruby が無いと mise は最新版を lock に載せずに入れるので、`dot_config/mise/config.toml` に `ruby = { version = "…", os = ["macos"] }` で版を固定して置いている（lock の checksum と Renovate で管理する）。lazy にしないので `run_onchange_after_10` の `mise install --locked` が先に入れる。対話シェルでは mise activate がこの ruby を PATH に足すので、`ruby` は macOS の 2.6 ではなくこの版になる。一時ディレクトリの環境で config の版を 4.0.9 にして ruby の無い状態から `mise bootstrap --only packages` を実行すると、mise は 4.0.9 を入れた（最新は 4.0.10）
- tap の cask を読むとき、mise は GitHub の API（`/repos/<owner>/homebrew-<tap>/commits/HEAD`）で tap の HEAD の commit を引く。gh がトークンを Keychain に置いていると、mise は gh の hosts.yml からトークンを読めない（公式 docs の dev-tools/github-tokens の If gh keeps its token in the system keyring）。認証なしの上限（IP ごとに 1 時間に 60 回）を使い切ると 403 になり、この Mac の `chezmoi apply` で 30 が 2 件の cask の取得に失敗して exit 1 になった。トークンを渡して `mise bootstrap packages status` を実行すると、（formula を移す前の）13 件すべて installed になった（そのときに認証なしの上限が残っていたかは確かめていない）
- そのため `dot_config/mise/config.toml` の `[settings]` に `github.credential_command = 'gh auth token --hostname "$MISE_CREDENTIAL_HOST"'` を置き、mise がトークンを要るときに gh に聞くようにした（公式 docs が Keychain の場合に案内している書き方。gh の設定が無いときの `mise token github` も同じ書き方を案内する）。手で `mise bootstrap packages upgrade` などを実行するときもこれで認証される。環境変数のトークンが先に使われ、コマンドが失敗するか何も出さなければ次の取得元に進む（docs）。この Mac で確かめたこと:
  - mise activate した PATH（gh の実体の bin がある）では、`mise token github` の取得元が `credential_command` になった
  - PATH を mise の shims と /usr/bin などだけにすると、トークンは見つからなかった。mise はこのコマンドを shims を外した PATH で実行し（docs）、gh は mise の shims からしか見えないため
  - コマンドが実行された回数を記録すると、`mise env` / `mise hook-env` / `mise ls` では 0 回、`mise token github` で 1 回だった。シェルの起動やプロンプトのたびには実行しない
- shims だけの PATH で動く run_ スクリプト（mise activate していないシェルからの apply）でも認証されるよう、30 は `run_onchange_after_10` と同じく `gh auth token` を `MISE_GITHUB_TOKEN` に渡すのを続ける（スクリプトが自分で gh の shim を実行するのは問題ない）
- `--dry-run` と `status` は ruby を入れないので、この 2 件は `requires Ruby 3 or newer` のエラーになる。Homebrew の portable Ruby（3.4.3）を PATH の先頭に置いて `status` を実行すると、2 件とも installed になった（tap の定義を評価できた）
- mise の設定・データ・キャッシュ・状態のディレクトリを一時ディレクトリに向けた環境（`/opt/homebrew` と `/Applications` は実物）で、30 と同じ `mise bootstrap --only packages,macos-defaults --yes` を stdin を端末にせず実行した。mise が ruby 4.0.10（ビルド済みの tar.gz）を入れ、パッケージはすべて入っている、設定は 14 件すべて set で、終了コードは 0 だった。mise.lock と config は書き換わらず、2 回目は何も入れずに 0 で終わった（ruby を config に置く前の確認）

## 版の固定（formula を [tools] に移した）

- macism は `github:laishulu/macism`。Homebrew の tap の formula（laishulu/homebrew/macism）も同じ GitHub リリースのバイナリ（`macism-arm64` / `macism-x86_64`）を入れているだけで、formula の sha256 と mise lock の checksum は一致した。nvim の im-select が入力モードを変えるたびに呼ぶので lazy にしない
- poppler / ffmpeg / vips は conda-forge のビルドを `conda:poppler` / `conda:ffmpeg` / `conda:libvips` で入れる。Homebrew で入れていたときと同じく `os = ["macos"]`。一時ディレクトリで lock して入れると、どれも動き（ffmpeg 9.1、pdftoppm 26.12.0、vips 8.19.0）、PATH に出るのは各パッケージのコマンドだけだった（mise は conda の環境の `.mise-bins` に、パッケージ自身のコマンドだけを置く）
- この 3 件は lazy にしない。mise 2026.12.8 は `lazy_bins` の shim を `os` で外した OS でも作る（`src/shims.rs` の `get_desired_shims` が `os` を見ない）。この Mac の一時ディレクトリで `os = ["linux"]` と `lazy_bins` を書いた conda:ffmpeg を `mise reshim` すると、ffmpeg と ffprobe の shim ができ、`mise which ffmpeg` は失敗した。その shim は、PATH の後ろに同名のコマンドがあればそれ（Homebrew の ffmpeg）を実行し、無ければ `ffmpeg is not a valid shim` で失敗した。lazy にすると Linux のリモート環境の PATH に実体の無い shim が並び、CI（Ubuntu）の `Verify lazy tool shims` も落ちる。lazy にしなければ Mac では `run_onchange_after_10` が入れ、Linux には何も作らない（`os = ["macos"]` の ruby と同じ）
- conda の 3 件は依存が多い。macOS の 2 プラットフォームだけで、lock に conda の依存が 338 件（macos-arm64 が 178、macos-x64 が 160）、約 127 KB 増える（移す前の `dot_config/mise/mise.lock` は約 200 KB、conda の依存は 192 件）。依存はツールごとに別々に入るので、ディスクは ffmpeg 417 MB、vips 503 MB、poppler 183 MB だった
- vips のライブラリ（libvips）は mise のインストール先に入り、/opt/homebrew/lib には置かれない。/opt/homebrew の libvips にリンクするもの（ruby-vips など）は、Homebrew で入れていない Mac では見つからない
- Homebrew で入れていた Mac では、Homebrew の版（/opt/homebrew/bin）も残る。対話シェルでは mise が入れたツールの bin と mise の shims が /opt/homebrew より前にあるので、mise の版が使われる（`.claude/rules/mise.md` の lazy tools）
- cask は `[tools]` に移せない。mise の `macos-app:` は URL と sha256 を書けば版を固定できるが、入れるのは app bundle だけで、pkg の multipass は入れられず、cmux と aerospace は cask の `binary`（CLI）が入らなくなる。Renovate も追えない。9 件のうち 6 件（ghostty、macvim、obsidian、claude、codex-app、dia）はアプリ自身が更新するので、固定しても入れた後に変わる
- conda-forge のビルドと Homebrew のビルドで、使える機能（ffmpeg のコーデックなど）が同じかは確かめていない

## macOS の設定

- `[bootstrap.settings.macos.defaults."<domain>"]` に domain ごとに書く。mise は値の型も比べ、型が違えば書き直す（整数の 1 は true と一致しない）。KeyRepeat / InitialKeyRepeat / tilesize / largesize は System Settings が実数で書くので実数で書く。名前付きのキー（`[bootstrap.settings.macos.keyboard]` の `key_repeat` など）は整数で書くので使わない
- 今入れている値は、この Mac の `defaults read` の値から、macOS の既定と違うものを選んだ。この Mac で `mise bootstrap macos defaults status` を実行し、すべて set（書き直しなし）になった
- mise は宣言を消しても値を戻さない（`defaults delete` を手で実行する）。Dock / Finder は再起動しないので、変えたら `killall Dock Finder` を実行する

## 確かめていないこと

- まっさらな Mac で mise が cask を新しく入れるところ（この Mac では Homebrew が入れたものを認識しただけ）。特に、pkg の multipass
