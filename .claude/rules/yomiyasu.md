---
paths:
  - "dot_claude/skills/yomiyasu/**"
  - "go/cmd/yomiyasu-vendor/**"
  - ".github/workflows/vendor-yomiyasu.yaml"
---

# yomiyasu（日本語を推敲する第三者 skill の uv 加工版）

`dot_claude/skills/yomiyasu/` は [nanaism/yomiyasu](https://github.com/nanaism/yomiyasu)（MIT）の `skills/yomiyasu/` を、固定したタグと commit から取り込んで書き換えたもの。AI が書いた日本語を、意味と条件を保ったまま推敲する。chezmoi が `~/.claude/skills/yomiyasu/` に配り、`/yomiyasu` や「yomiyasu で推敲して」のように名前を出して頼んだときだけ使われる（SKILL.md の description）。取り込んだ版と改変点は SKILL.md の frontmatter のコメントにある。

- 上流は Claude Code の plugin（`/plugin install yomiyasu@yomiyasu`）や `npx skills add`・`gh skill install` でも入れられる。ただし、どれも SKILL.md をそのまま入れるので、検査のスクリプトを PATH 上の `python3`・`python`・`py -3` で直接呼ぶことになり、版も固定されない。どの Python が使われるかは Claude Code の起動の仕方で変わる（mise の python は shims に出していないが、対話シェルの `mise activate` は python の bin を PATH に足すので、対話シェルから起動すれば mise の python、そうでなければ macOS の `/usr/bin/python3` などになる。`mise.md` を参照）。そのため book-to-skill と同じく固定 commit で取り込み、Python の入口だけを書き換えた

## 生成と自動更新

- `dot_claude/skills/yomiyasu/` は `go/cmd/yomiyasu-vendor` が生成する。手で編集しない。repo のルートで `go run ./go/cmd/yomiyasu-vendor` を実行すると、`main.go` の `upstreamVersion`（タグ）と `upstreamRevision`（commit）で上流を git で取得し（取得した commit が `upstreamRevision` と違えば失敗する）、フォルダを丸ごと作り直す。上流で消えたファイルも消える。取得したコードは実行しない
- Renovate が `main.go` のタグと commit を上げる（`.github/renovate.json5` の regex manager。datasource は github-tags。annotated tag でも Renovate は tag object ではなく commit の SHA を書く）。groupName は `yomiyasu` で、ほかの更新と別の PR になる。その PR の push で `.github/workflows/vendor-yomiyasu.yaml` が生成コマンドを実行し、変わったファイルを `commit-via-graphql.sh` で同じブランチに commit する（`lockfiles-and-checksums.yaml` と同じ形）。PR の diff に上流の Python の変更がそのまま出るので、merge の前に読む（外部パッケージ・ネットワーク・subprocess の使い方が増えていないか）。`yomiyasu_diff.py` は 1MB あり、GitHub の画面では既定で diff が畳まれる
- 生成コマンドは、上流の形が想定と違うときに書き換えずに失敗する。`allowed-tools` に python3・python・py -3 でスクリプトを呼ぶ以外のルールがある、本文に `python3 ${CLAUDE_SKILL_DIR}/scripts/` のコマンドが無い、python3 → python → py -3 と順に試させる文が 1 か所でない、書き換えたあとの Markdown に Python の直接の呼び出し（`python3 x.py`・`py -3 ${CLAUDE_SKILL_DIR}/…` など）が残る、取り込まなかったフックや `assets/` を参照している、のどれかで止まる。止まったら上流の変更を読んで `main.go` の書き換えを直す
- CI（`ci.yaml`）は 2 つを確かめる。`Verify vendored yomiyasu matches the pinned upstream`（Ubuntu）は生成コマンドを実行し、repo の `dot_claude/skills/yomiyasu/` と違えば落ちる。Renovate の PR では、vendor-yomiyasu.yaml が作り直して commit するまでここで落ちる。`Smoke test yomiyasu scripts through uv`（両 OS）は、SKILL.md の `allowed-tools` の先頭のルールから uv の形の入口を読み、見本の文章に lint・check の run・verify を実行する。どれかが 0 以外で終わる（check の run は lint か diff を動かせないと 3）、run が「子プロセスを動かせません」を出す、verify の 1 行目に「ハッシュが記録と合いました」が無い、のどれかで落ちる。Python が動くのは CI のランナーの上だけ

## 取り込む範囲と書き換え

- 取り込むのは上流の `skills/yomiyasu/` のうち、任意のフック（`scripts/yomiyasu_hook.py`。Claude Code や Codex の設定に書いたときだけ動く）と、どこからも参照されていない `assets/` を除いたもの全部。上流が新しいファイルを足せば、それも入る。check は hook を読み込まない
- Python のコードと references/ の中身は未改変。SKILL.md と references/ の Markdown のコマンド、`allowed-tools` を `uv run --no-project --no-config --python 3.13 python3 -I` に置き換え、`python3` → `python` → `py -3` と順に試す文は、uv で実行してほかの Python を直接呼ばない文に書き換える。uv が使えないときは、上流の決まりどおり目で点検して `not_run reason=no_python` と記録する
- スクリプトは標準ライブラリだけで動く（上流の README。v3.5.1 の 4 本の import をすべて読み、標準ライブラリと隣の `markdown_visibility` だけだと確かめた。ネットワークや `pickle`・`ctypes`・`eval` などは使っておらず、`subprocess` は check が lint と diff を起動するとき、`shutil.rmtree` は自分で作った一時フォルダを消すときだけ）ので、`--with` は付けていない。`-I` を付けると scripts のフォルダが `sys.path` に入らず、隣の `markdown_visibility` を import できない。その場合は隣のファイルを `spec_from_file_location` で読む作りになっている（`yomiyasu_lint.py` の冒頭など）。uv の形で lint・check が動くこと（隣のモジュールの読み込み、check の子プロセス、run の記録を verify で照合できること）は、CI の smoke test で両 OS で確かめた（#1128）
- check は lint と diff を `sys.executable -B` の子プロセスとして起動する。子も uv の Python で動くが、`-I` は付かず `PYTHONPATH` を引き継ぐ。子が import するのは標準ライブラリと隣の `markdown_visibility` だけなので、`PYTHONPATH` に標準ライブラリと同じ名前のモジュールが無ければ結果は変わらない
- `${CLAUDE_SKILL_DIR}` は、Claude Code が本文と `allowed-tools` の Bash のルールの両方で置き換える（公式 docs の skills の "Available string substitutions"）。この版で確認なしに実行できるのは、uv の形の lint と check だけ。`allowed-tools` のルールが手元の Claude Code で長い uv の形のコマンドに一致し、確認なしで実行されるかは確かめていない（手元では Claude Code の permission の判定で実行を断られた）

## そのほか

- check の run は、記録と原文・最終稿の写しを git の最上位の `.yomiyasu/` に置く（git の外では作業フォルダの `.yomiyasu/`）。フォルダを作るときに、中身をすべて無視する `.gitignore` を置くので、git status には出ない。場所は `YOMIYASU_STATE_DIR` で変えられる
- 上流の README によると、ほかの日本語の校正の skill と一緒に使うと指示が食い違うことがある。手元の `japanese-tech-writing` skill と `cc-phrase-check` はそのまま残している。yomiyasu は名前を出したときだけ使われるので、常に使わせる 1 行は CLAUDE.md に足していない
- CI の `Verify repository-only files are not distributed` は、配布先にある `LICENSE` を repo 専用のファイルとみなしてエラーにする。そのため `.claude/skills/yomiyasu/LICENSE` を除外リストに入れている
