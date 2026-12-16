---
paths:
  - "dot_claude/skills/yomiyasu/**"
---

# yomiyasu（日本語を推敲する第三者 skill の uv 加工版）

`dot_claude/skills/yomiyasu/` は [nanaism/yomiyasu](https://github.com/nanaism/yomiyasu)（MIT）の `skills/yomiyasu/` を v3.5.1 の commit（`f0b626fd7f7a4d466e0f6c6abb31dcd282c1164b`）で取り込んだもの。AI が書いた日本語を、意味と条件を保ったまま推敲する。chezmoi が `~/.claude/skills/yomiyasu/` に配り、`/yomiyasu` や「yomiyasu で推敲して」のように名前を出して頼んだときだけ使われる（SKILL.md の description）。取り込んだ commit・取得日・改変点は SKILL.md の frontmatter のコメントにある。

- 上流は Claude Code の plugin（`/plugin install yomiyasu@yomiyasu`）や `npx skills add`・`gh skill install` でも入れられる。ただし、どれも SKILL.md をそのまま入れるので、検査のスクリプトを PATH 上の `python3`・`python`・`py -3` で直接呼ぶことになり、版も固定されない。どの Python が使われるかは Claude Code の起動の仕方で変わる（mise の python は shims に出していないが、対話シェルの `mise activate` は python の bin を PATH に足すので、対話シェルから起動すれば mise の python、そうでなければ macOS の `/usr/bin/python3` などになる。`mise.md` を参照）。そのため book-to-skill と同じく固定 commit で取り込み、Python の入口だけを書き換えた
- 取り込んだのは SKILL.md、LICENSE、UNICODE-LICENSE.txt、references/、scripts/ の `yomiyasu_lint.py`・`yomiyasu_check.py`・`yomiyasu_diff.py`・`markdown_visibility.py`。任意のフック（`yomiyasu_hook.py`。Claude Code や Codex の設定に書いたときだけ動く）と、どこからも参照されていない `assets/` は入れていない。check は hook を読み込まない
- Python のコードは未改変。SKILL.md と `references/fact-recovery-details.md` のコマンド、`allowed-tools` を `uv run --no-project --no-config --python 3.13 python3 -I` に置き換えた。`python3` → `python` → `py -3` と順に試す段落は、uv で実行してほかの Python を直接呼ばない段落に書き換えた。uv が使えないときは、上流の決まりどおり目で点検して `not_run reason=no_python` と記録する
- スクリプトは標準ライブラリだけで動く（上流の README。4 本の import をすべて読み、標準ライブラリと隣の `markdown_visibility` だけだと確かめた。ネットワークや `pickle`・`ctypes`・`eval` などは使っておらず、`subprocess` は check が lint と diff を起動するとき、`shutil.rmtree` は自分で作った一時フォルダを消すときだけ）ので、`--with` は付けていない。`-I` を付けると scripts のフォルダが `sys.path` に入らず、隣の `markdown_visibility` を import できない。その場合は隣のファイルを `spec_from_file_location` で読む作りになっている（`yomiyasu_lint.py` の冒頭など）
- check は lint と diff を `sys.executable -B` の子プロセスとして起動する。子も uv の Python で動くが、`-I` は付かず `PYTHONPATH` を引き継ぐ。子が import するのは標準ライブラリと隣の `markdown_visibility` だけなので、`PYTHONPATH` に標準ライブラリと同じ名前のモジュールが無ければ結果は変わらない
- `${CLAUDE_SKILL_DIR}` は、Claude Code が本文と `allowed-tools` の Bash のルールの両方で置き換える（公式 docs の skills の "Available string substitutions"）。この版で確認なしに実行できるのは、uv の形の lint と check だけ
- 未確認: 取り込んだときは、uv の形で lint・check を実行して確かめていない（Claude Code の permission の判定で実行を断られた）。`-I` のときに隣のファイルを読む作り、check の子プロセス、`allowed-tools` のルールが長い uv の形のコマンドに一致することは、コードと公式 docs を読んだだけ
- check の run は、記録と原文・最終稿の写しを git の最上位の `.yomiyasu/` に置く（git の外では作業フォルダの `.yomiyasu/`）。フォルダを作るときに、中身をすべて無視する `.gitignore` を置くので、git status には出ない。場所は `YOMIYASU_STATE_DIR` で変えられる
- 上流の README によると、ほかの日本語の校正の skill と一緒に使うと指示が食い違うことがある。手元の `japanese-tech-writing` skill と `cc-phrase-check` はそのまま残している。yomiyasu は名前を出したときだけ使われるので、常に使わせる 1 行は CLAUDE.md に足していない
- 更新は手動。上流の新しいリリースのタグの commit から同じファイルを取り直し、frontmatter のコメントにある改変を当て直して、commit SHA と取得日を書き換える。Python の差分は読んでから取り込む（外部パッケージ・ネットワーク・subprocess の使い方が増えていないか）
- CI の `Verify repository-only files are not distributed` は、配布先にある `LICENSE` を repo 専用のファイルとみなしてエラーにする。そのため `.claude/skills/yomiyasu/LICENSE` を除外リストに入れている
