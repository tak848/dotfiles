---
paths:
  - ".mise.toml"
  - "mise.lock"
  - "dot_config/mise/**"
  - "Taskfile.yaml"
  - "run_onchange_after_10-mise-install.sh.tmpl"
  - ".github/scripts/relocate-mise-sidecars.sh"
  - ".github/workflows/lockfiles-and-checksums.yaml"
  - ".github/workflows/ci.yaml"
  - ".github/renovate.json5"
---

# 配布先の mise install と lock の鮮度

- 配布先の `run_onchange_after_10` は `mise install --locked` で入れる。lock の URL と checksum だけを使い、lock を書き換えない。素の `mise install` は、lock が今の mise の形式でなければ全ツール・全プラットフォーム分を作り直す（mise 2026.12.6 で `mise install conda:rsync` だけでも 424 件を lock し直すことを隔離環境で確認した）。mise 2026.12.6 では conda の lock の形式（`conda-packages` のキーに channel ごとの hash が付く）が変わり、Linux の配布先が macOS 向けの conda の依存を解けずに exit 1 になって、chezmoi apply が 10 で止まった（40 の `settings.json` が作られない）。lazy の install（shim からの初回の実行）は、形式の古い lock でも作り直さなかった。config の `locked = false` は対話で使う `mise use` 等のためにそのままにする
- conda backend のツールの macOS 向けの依存を macOS 以外で解くと、mise が使う rattler は `__osx`（macOS の版）を 13.0 と仮定する（rattler の `default_mac_os_version`。既定ブランチのソースで確認し、mise 2026.12.6 が使う rattler_virtual_packages 8.1.8 の版では未確認）。conda-forge の今のパッケージは `__osx` が 13 以下だと rsync / mysql-client が解けず、14 以上で解ける（`CONDA_OVERRIDE_OSX` を変えて確認。どのパッケージが下限を上げたかは特定していない）。mise 2026.11.12 でも lock の無い状態からは同じく解けず、既存のエントリを使い回していただけだった。`lockfiles-and-checksums.yaml` と `ci.yaml` は `CONDA_OVERRIDE_OSX`（今は 26.0。この lock から入れる一番古い macOS 以下にする）を渡す。Mac の上で lock するときは実機の版が使われる
- CI の `Verify mise lockfiles are up to date`（Ubuntu のみ）は、root と `dot_config/mise` で `mise lock --dry-run` を実行し、変わるエントリが 0 件でなければ失敗する。Setup mise は `--locked` で入れるので、形式の古い lock でも通る。`lockfiles-and-checksums.yaml` の失敗も、後から bot（mise-bootstrap 等）が commit すると先頭の commit には残らない。この 2 つが重なると、lock の作り直しが失敗したまま merge されうる。dry-run は既存のエントリを解き直さない（作り直した lock に `CONDA_OVERRIDE_OSX=13.0` で dry-run しても 0 件だった）ので、conda-forge に新しい build が出ても結果は変わらない

# mise.lock の sidecar（lockfile revision 2 以降）

mise 2026.9.7 で入った lockfile revision 2 以降、npm ツール（embedded aube）と pipx / pypi ツール（uv）の推移的依存を lockfile 横の `<置き場>/<backend-tool>/<version>/` に sidecar として書く。現在の lockfile は version 3。`mise.lock` にはそのパスと digest だけが入り、sidecar が無いと `mise install` は失敗する。ワークフローもタスクも既存の lockfile を残して `mise lock` し、変更のない依存グラフを再利用する。全削除して作り直すと `uv.lock` の `exclude-newer` が実行時刻に変わり、digest も変わって無関係な Renovate PR 間で競合する。full `mise lock` は削除済みツールと旧バージョンを自動で整理するので、事前削除は不要。

- 置き場は mise が lockfile のパスから決める（mise の `src/lockfile/graph.rs` の `sidecar_root`）。lockfile のディレクトリが `mise` でその親が `.config` なら `<dir>/locks/`、それ以外は `<dir>/.mise/locks/`。root の `mise.lock` は `.mise/locks/`。配布先の `~/.config/mise/mise.lock` は `~/.config/mise/locks/` だが、repo の `dot_config/mise/mise.lock` は親が `dot_config` なので `.mise/locks/` になる
- mise は lockfile の保存時、置き場の外にある sidecar を置き場へ写してパスを書き換える（読み込み時には拒否しない）。repo の置き場のまま配ると、配布先の `mise install` が保存のたびに `locks/` へ写して `~/.config/mise/mise.lock` を書き換え、`chezmoi update` が `has changed since chezmoi last wrote it?` を出す。そのため `dot_config/mise` は lock の直後に `.github/scripts/relocate-mise-sidecars.sh` で sidecar を `dot_config/mise/locks/` に移し、mise.lock のパスを `locks/...` に書き換える（digest は sidecar の中身から計算されるので変わらない）。`locks` は `.` 始まりでないので chezmoi がそのまま `~/.config/mise/locks/` に配布する。スクリプトは置換漏れ（mise.lock の書式が変わった場合）と参照先の欠けを検出して失敗する
- 古い置き場の `~/.config/mise/.mise/locks/` は `.chezmoiremove` で消している
- 配布先で古いバージョンの sidecar ディレクトリは消えない。chezmoi はソースから消えたファイルを配布先から消さず、mise も merge モード（既定）の保存では参照されなくなった sidecar を消さない。mise.lock が参照するパスしか読まないので実害は無い
- ワークフローは sidecar ディレクトリも `FILES` に入れて commit する（`commit-via-graphql.sh` はディレクトリ配下の追加・削除を拾う）
- pipx の依存グラフは uv で解決するので、ワークフローは `mise lock` の前に uv を入れる。config の `python` も入れる。mise 2026.10.21 からの `mise lock` は、解決した依存グラフが `uv sync --frozen --no-build --dry-run` で入るかを試し（jdx/mise#15031）、mise の `python` が入っていなければ PATH 上の `python`（ubuntu-26.04 のランナーでは 3.14）で試す。後述の pyyaml 6.0.2 に cp314 の wheel が無いので試しに失敗し、mise は警告だけ出して依存グラフの無いエントリを書く。ワークフローは成功し、CI の `mise install` が `has no uv dependency graph; run mise lock` で落ちる。既存の依存グラフは再利用されるので、表に出るのは snowflake-cli の版が変わったときだけ
- 依存グラフの install（`uv sync --frozen --no-python-downloads --python <パス>`）で使う Python は、mise の config の `python`、無ければ PATH 上の `python` に固定される（mise の `src/backend/pipx/lock.rs` の `bind_uv_python`）。`install_env` の `UV_PYTHON_PREFERENCE` では変えられず、放っておくと Homebrew 等の素の python を拾う。そのため `dot_config/mise/config.toml` に `python`（3.13。snowflake-cli が固定している `pyyaml==6.0.2` に cp314 の wheel が無いため。Renovate も `allowedVersions: "<3.14"` で留めている）を置いている
- その python は `[settings]` の `shims.exclude` で python 系のコマンド名を全部外し、shims だけを PATH に入れるシェル（`.zprofile` の `--shims`）からは見えないようにしている。対話シェルの `mise activate` は bin ディレクトリを丸ごと PATH に足すので、対話シェルと、それを引き継ぐ Claude Code の Bash では見える。名前は完全一致なので、バージョン付きの名前も並べる。漏れは CI の `Verify python is not exposed via shims` が python の bin と shims を突き合わせて検出する
- sidecar の `package.json` / `pyproject.toml` / `uv.lock` は Renovate の `ignorePaths` で除外している。通常の `mise lock` は既存の依存グラフを再利用し、ツールのバージョンやオプションが変わったときだけ再解決する。同じバージョンのまま推移的依存を更新するときは、対象を指定して `mise lock --bump pipx:snowflake-cli` などを実行し、`dot_config/mise` では続けて sidecar の移設スクリプトを実行する

# mise の lazy tools（初回の実行で入れる）

`dot_config/mise/config.toml` のツールの多くは `lazy = true` にしてあり、`mise install` では入らず、そのコマンドを初めて実行したときに入る（aqua の `aqua i -l` に当たる。mise 2026.9.0 で入った機能。公式 docs の dev-tools/shims "Lazy tools"）。`chezmoi update` で Renovate の更新がまとめて来ても、使っていないツールはダウンロードしない。

- 明示 backend（`aqua:` / `github:` / `npm:` / `go:` / `pipx:` / `http:`）では mise の registry にある bin 名を使えない（mise の `src/args/backend_arg.rs` の `registry_tool` が明示 backend に `None` を返す）ので、初回の実行で入れるきっかけにするコマンド名を `lazy_bins` に書く。`lazy_bins` に無いコマンドを実行しても入らない。`lazy_bins` の無い宣言を mise は警告だけで飛ばし、apply は成功する
- CI の `Verify lazy tool shims` が、`mise reshim` の警告（`lazy_bins` の書き忘れ）と、実行ファイルに解決できない shim（`lazy_bins` の名前の誤り）を検出する。CI の `mise install` は `--include-lazy` で全部入れ、Renovate の更新でも全ツールが両 OS で入ることを確かめている。`zsh-startup.yaml` は `ci.yaml` と同じ `cache_key` を使うので、`--include-lazy` を揃えている
- lazy にしないものと理由は config.toml の lazy tools の節に書いてある。要点は「chezmoi の apply で呼ぶもの」「シェルの起動で呼ぶもの」「ほかのプログラムが裏で呼ぶもの（hook・git の credential helper・起動を短時間しか待たないもの）」「ほかのツールの実行や install に使うランタイム」「`os` で一部の OS に絞ったもの」の 5 つ。新しいツールは、どれにも当たらなければ lazy にする
- mise 2026.12.8 は `lazy_bins` の shim を `os` で外した OS でも作り、その shim は実体に解決できない（`src/shims.rs` の `get_desired_shims` が `os` を見ない。一時ディレクトリで `os = ["linux"]` の lazy のツールを macOS で `mise reshim` して確かめた）。PATH の後ろに同名のコマンドがあればそれが使われ、無ければ `is not a valid shim` で失敗する。macOS だけのツールを lazy にすると Linux のリモート環境の PATH に実体の無い shim が並び、CI（Ubuntu）の `Verify lazy tool shims` も落ちるので、`os` で絞ったツールは lazy にしない。Windows だけを外している `conda:rsync` などは、Windows で使わないので lazy のまま
- 初回の実行は mise の shim を経由する。`auto_install = false`（`not_found_auto_install` も false になる）でも lazy の install は動く（mise の `src/cli/shim.rs`。隔離環境で確認した）
- 対話シェルの PATH も変わる。lazy の宣言が 1 つでもあると、`mise activate` は shims ディレクトリを PATH に残す（mise の `src/cli/hook_env.rs` の `retain_shims`）。位置は mise が入れたツールの bin の後ろ、Homebrew やシステムの前。lazy の宣言が無かったころは、`auto_install = false` のため対話シェルの PATH に shims ディレクトリは無かった。shim がツールに解決できないとき（lazy の install の失敗、config に無いツールの古い shim）は `not_found_system_fallback`（既定 true）で PATH の後ろにある同名のコマンドが黙って使われる
- `mise install` は lazy のツールを入れないが、lazy の宣言から shim は作る。`run_onchange_after_10` は公式 docs の「config を手で書き換えたら `mise reshim`」に従い、続けて `mise reshim` も実行する
- `mise lock` は lazy のツールも lock する。初回の実行での install は、すべてのツールが入った lockfile を書き換えない。pipx の snowflake-cli と npm のツールも、初回の実行での install で mise の python / node を使う（いずれも隔離環境で確認した）
- Renovate がバージョンを上げると、新しいバージョンは次に実行したときに入る。古いバージョンが残るのは以前と同じ
- mise 2026.10.21 より前の `mise doctor` は、入っていない lazy のツールを問題として出す
