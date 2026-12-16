import type { Register } from 'claude-code'
import { renderBody } from './body'

// ターミナルの subagent の行を差し替える。デスクトップや VS Code の行は
// 1 行に詰めて描かれ、既定の表示のほうが読みやすいので触らない。
export const register: Register = on => {
  on('ui.render', { component: 'AgentRow' }, ($, e, next) => {
    if (e.surface !== 'terminal') return next(e)
    return next({ ...e, props: { ...e.props, body: renderBody(e.props) } })
  })
}
