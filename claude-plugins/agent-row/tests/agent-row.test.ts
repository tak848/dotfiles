import { expect, test } from 'claude-code/testing'
import { renderBody, shortModel, width, type RowInput } from '../hooks/body'

const strip = (s: string) => s.replace(/\x1b\[[0-?]*[ -/]*[@-~]/g, '')

const ROW: RowInput = {
  type: 'Explore',
  status: 'running',
  description: 'Find the config loader',
  label: 'Reading settings.jsonnet',
  model: 'claude-sonnet-5-6',
  effort: 'high',
  contextWindowSize: 1_000_000,
  tokenCount: 250_000,
  columns: 120,
}

test('a row shows the model, effort, usage, name and progress', () => {
  expect(strip(renderBody(ROW))).toBe('sonnet·high █▎   ▏ 25% Explore · Reading settings.jsonnet')
})

test('a model id is shortened to its family, and an unknown one kept', () => {
  const cases: [string | undefined, string][] = [
    ['claude-opus-5', 'opus'],
    ['claude-opus-5-5', 'opus'],
    ['claude-opus-5-6', 'opus'],
    ['claude-sonnet-4-5-20250929', 'sonnet'],
    ['claude-haiku-4-5-20251001', 'haiku'],
    ['claude-3-5-haiku-20241022', 'haiku'],
    ['gpt-6-astra', 'gpt'],
    ['custom', 'custom'],
    ['', ''],
    [undefined, ''],
    ['claude-1-2', 'claude-1-2'],
  ]
  for (const [id, want] of cases) expect(shortModel(id)).toBe(want)
})

test('values that have not arrived keep their place', () => {
  const body = strip(renderBody({ ...ROW, model: undefined, effort: undefined, tokenCount: 0 }))
  expect(body).toBe('--      ▏ --% Explore · Reading settings.jsonnet')
})

test('without its own effort, the effort its last request sent is shown', () => {
  const row = { ...ROW, effort: undefined, lastRequest: { at: 0, model: 'claude-sonnet-5-6', effort: 'medium' as const } }
  expect(strip(renderBody(row))).toMatch(/^sonnet·medium /)
  expect(strip(renderBody({ ...ROW, effort: undefined }))).toMatch(/^sonnet █/)
})

test('a numeric effort is left out', () => {
  expect(strip(renderBody({ ...ROW, effort: 32_000 }))).toMatch(/^sonnet █/)
})

test('a name given to the agent wins over its type', () => {
  expect(strip(renderBody({ ...ROW, name: 'reviewer' }))).toContain(' reviewer · ')
})

test('line breaks and escapes in the label cannot add rows or take over colors', () => {
  const body = renderBody({ ...ROW, label: 'one\ntwo\x1b]8;;https://example.com\x07\x9b31m' })
  expect(body).not.toMatch(/[\n\r\x07\x9b]/)
  expect(strip(body)).toContain('· one two]8;;https://example.com31m')
})

test('a narrow row drops the progress first and keeps the name', () => {
  const body = renderBody({ ...ROW, columns: 30 })
  expect(width(body)).toBeLessThanOrEqual(30)
  expect(strip(body)).toContain('Explore')
  expect(strip(body)).not.toContain('Reading')
})

test('a nested row leaves room for its connector', () => {
  const body = renderBody({ ...ROW, columns: 40, parentId: 'parent' })
  expect(width(body)).toBeLessThanOrEqual(38)
})

test('the terminal row gets the body and other surfaces keep the default', async ($, on) => {
  const seen: Record<string, string | undefined> = {}
  on('ui.render', { component: 'AgentRow' }, (_, e, next) => {
    seen[e.surface] = e.props.body
    return next(e)
  })
  const props = {
    ...ROW,
    id: 'a1',
    kind: 'local_agent' as const,
    taskStatus: 'running' as const,
    startTime: 0,
    cwd: '/tmp',
    tokenSamples: [],
    hasRow: true,
    rowIds: ['a1'],
    isHidden: false,
  }
  for (const surface of ['terminal', 'desktop'] as const) {
    const ui = await $.ui.mount({ plugin: 'agent-row', surface, component: 'AgentRow', props })
    await ui.unmount()
  }
  expect(strip(seen.terminal ?? '')).toBe(strip(renderBody(ROW)))
  expect(seen.desktop).toBeUndefined()
})
