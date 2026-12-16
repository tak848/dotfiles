// subagent の行（AgentRow）の本体を組み立てる。Claude Code の既定の
// 「name · description · token count」に代えて、モデル・effort・コンテキスト
// 使用率を出す。以前の go/cmd/cc-subagent-statusline（subagentStatusLine）と
// 並びと色を揃えてあり、色と幅の扱いは go/internal/colors・go/internal/render に
// 合わせている。名前は agent の種類（props の type）で、以前のコマンドに渡って
// いた type（local_agent）ではない。

import type { AgentInfo, AgentStatus } from 'claude-code'

const ESC = '\x1b['

// go/internal/colors と同じ値。
export const colors = {
  teal: `${ESC}38;2;148;226;213m`,
  green: `${ESC}38;2;166;227;161m`,
  yellow: `${ESC}38;2;249;226;175m`,
  red: `${ESC}38;2;243;139;168m`,
  surface: `${ESC}38;2;88;91;112m`,
  reset: `${ESC}0m`,
} as const

// placeholder は値がまだ届いていない箇所を埋める。モデルが解決する前や最初の
// トークン数が入る前に枠ごと消すと、直後に行が伸びて表示が飛ぶ。
const placeholder = '--'

// 行の本体に使う AgentRow の props。型定義の AgentInfo のうち使うものだけ。
export type RowInput = Pick<
  AgentInfo,
  | 'name'
  | 'type'
  | 'status'
  | 'description'
  | 'label'
  | 'model'
  | 'effort'
  | 'contextWindowSize'
  | 'tokenCount'
  | 'parentId'
  | 'lastRequest'
> & { columns?: number }

// sanitize は外部由来の文字列から制御文字を落とす。label は model が書いた
// 進捗の要約で、改行や ESC が混ざると行が増えたり色を乗っ取られたりする。
// C1（U+0080〜U+009F）も落とす。改行と tab は語がくっつかないよう空白にする。
export function sanitize(s: string | undefined): string {
  if (!s) return ''
  return s
    .replace(/[\t\n\r]+/g, ' ')
    .replace(/[\u0000-\u001f\u007f-\u009f]/g, '')
    .trim()
}

// shortModel はモデル ID を短縮する。claude-sonnet-4-5-20250929 なら sonnet。
// 未知の形式は原型をそのまま返す（新しいモデルで空になるのを避けるため）。
export function shortModel(id: string | undefined): string {
  const s = sanitize(id)
  if (!s) return ''
  for (const part of s.replace(/^claude-/, '').split('-')) {
    if (part && !/^\d+$/.test(part)) return part
  }
  return s
}

export function usageColor(pct: number): string {
  if (pct >= 80) return colors.red
  if (pct >= 50) return colors.yellow
  return colors.green
}

const blocks = [' ', '▏', '▎', '▍', '▌', '▋', '▊', '▉', '█']

// bar は width セルの進捗バーを返す。末尾には目盛りとして ▏ を置く。
export function bar(pct: number, width: number): string {
  const p = Math.max(0, Math.min(pct, 100))
  if (width <= 0) return ''
  const filled = Math.floor((p * width) / 100)
  const remainder = Math.floor((((p * width) % 100) * 8) / 100)
  let empty = width - filled
  if (remainder > 0) empty--
  return (
    usageColor(p) +
    '█'.repeat(filled) +
    (remainder > 0 ? blocks[remainder] : '') +
    colors.reset +
    ' '.repeat(empty) +
    colors.surface +
    '▏' +
    colors.reset
  )
}

// 端末が 2 セルで描く文字。go/internal/render の isWide と同じ範囲。
const wideRanges: [number, number][] = [
  [0x1100, 0x115f],
  [0x2e80, 0x303e],
  [0x3041, 0x33ff],
  [0x3400, 0x4dbf],
  [0x4e00, 0x9fff],
  [0xa000, 0xa4cf],
  [0xa960, 0xa97f],
  [0xac00, 0xd7a3],
  [0xf900, 0xfaff],
  [0xfe10, 0xfe19],
  [0xfe30, 0xfe6f],
  [0xff00, 0xff60],
  [0xffe0, 0xffe6],
  [0x1f300, 0x1f64f],
  [0x1f900, 0x1f9ff],
  [0x20000, 0x3fffd],
]

function cellWidth(cp: number): number {
  if (/\p{Mn}|\p{Me}|\p{Cf}/u.test(String.fromCodePoint(cp))) return 0
  return wideRanges.some(([lo, hi]) => cp >= lo && cp <= hi) ? 2 : 1
}

const ansi = /\x1b\[[0-?]*[ -/]*[@-~]/g

// width は SGR を除いた表示幅を返す。
export function width(s: string): number {
  let w = 0
  for (const ch of s.replace(ansi, '')) w += cellWidth(ch.codePointAt(0) ?? 0)
  return w
}

// truncate は表示幅が max を超えないよう切り詰める。SGR は幅 0 として残し、
// 色が開いたまま残らないよう最後に reset を付ける。
export function truncate(s: string, max: number): string {
  if (max <= 0) return ''
  if (width(s) <= max) return s
  let out = ''
  let w = 0
  let i = 0
  while (i < s.length) {
    ansi.lastIndex = i
    const m = s[i] === '\x1b' ? ansi.exec(s) : null
    if (m && m.index === i) {
      out += m[0]
      i += m[0].length
      continue
    }
    const cp = s.codePointAt(i) ?? 0
    const ch = String.fromCodePoint(cp)
    const cw = cellWidth(cp)
    if (w + cw > max) break
    out += ch
    w += cw
    i += ch.length
  }
  return out + colors.reset
}

// Segment は 1 行を構成する表示単位。drop は落としやすさで、大きいものから
// 先に捨てる。drop が 0 のものは幅が足りなくても落とさない。
export type Segment = { text: string; drop: number }

const seg = (text: string, drop: number): Segment => ({ text, drop })

// join はセグメントを sep で連結し、width を超えるなら drop の大きいものから
// （同じなら後ろのものから）落とす。drop 0 だけになっても溢れるなら切り詰める。
export function join(segs: Segment[], sep: string, max: number): string {
  const keep = segs.map(s => s.text !== '')
  for (;;) {
    const out = segs
      .filter((_, i) => keep[i])
      .map(s => s.text)
      .join(sep)
    if (max <= 0 || width(out) <= max) return out
    let victim = -1
    let victimDrop = 0
    segs.forEach((s, i) => {
      if (!keep[i] || s.drop === 0) return
      if (victim < 0 || s.drop >= victimDrop) {
        victim = i
        victimDrop = s.drop
      }
    })
    if (victim < 0) return truncate(out, max)
    keep[victim] = false
  }
}

// statusColor は実行状態に対応する色を返す。
function statusColor(status: AgentStatus): string {
  switch (status) {
    case 'running':
      return colors.teal
    case 'completed':
      return colors.green
    case 'failed':
    case 'killed':
      return colors.red
    case 'pending':
    case 'waiting':
      return colors.yellow
    default:
      return ''
  }
}

// renderBody は 1 行の本体を組み立てる。何も情報が無いときも識別子は残す
// （空文字を返すと Claude Code はその行を隠す）。モデルや使用率がまだ
// 解決していない行でも枠を出し、値が届いた瞬間に行が伸びないようにする。
export function renderBody(row: RowInput): string {
  let badge = shortModel(row.model ?? row.lastRequest?.model) || placeholder
  // effort は、agent の定義や呼び出しで決めたものだけが props に来て、session の
  // 値を使う subagent では来ない。そのときは直近のリクエストが実際に送った
  // effort を出す（最初のリクエストまでは無い）。レベルの文字列か数値のトークン数
  // で来て、数値は桁が大きく行幅に見合わないので出さない。
  const effort = row.effort ?? row.lastRequest?.effort
  if (typeof effort === 'string') {
    const level = sanitize(effort)
    if (level) badge += `·${level}`
  }
  const segs = [seg(colors.surface + badge + colors.reset, 3)]

  let pct = -1
  if ((row.contextWindowSize ?? 0) > 0 && row.tokenCount > 0) {
    pct = Math.max(0, Math.min(Math.floor((row.tokenCount / row.contextWindowSize!) * 100), 100))
  }
  const pctText =
    pct >= 0
      ? `${usageColor(pct)}${pct}%${colors.reset}`
      : `${colors.surface}${placeholder}%${colors.reset}`
  segs.push(seg(bar(Math.max(pct, 0), 5), 2), seg(pctText, 1))

  const name = sanitize(row.name) || sanitize(row.type) || 'task'
  segs.push(seg(statusColor(row.status) + name + colors.reset, 0))

  // label は最新の進捗の要約で、無ければ description が入っている。
  const detail = sanitize(row.label) || sanitize(row.description)
  if (detail) segs.push(seg(`${colors.surface}· ${detail}${colors.reset}`, 4))

  // columns は最上位の行の本体の幅で、入れ子の行は連結線が 2 セル使う。
  // 何段目かは props から分からないので 1 段分だけ引く。溢れた分は Claude Code
  // が行の端で切る。
  const columns = (row.columns ?? 0) - (row.parentId ? 2 : 0)
  return join(segs, ' ', columns)
}
