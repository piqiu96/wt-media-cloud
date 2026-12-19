import { readFileSync } from 'node:fs'
import { describe, expect, it, vi } from 'vitest'
import {
  buildTaskLogPath,
  openTaskLog,
  parseTaskLogSearch,
} from './taskLogWindow.js'

describe('taskLogWindow', () => {
  it('validates kind and positive integer id when building paths or parsing search', () => {
    expect(buildTaskLogPath('compose', 921)).toBe('/task-logs/compose/921')
    expect(buildTaskLogPath('../evil', 921)).toBe('')
    expect(buildTaskLogPath('compose', '0')).toBe('')
    expect(parseTaskLogSearch('?task-log=compose&id=921')).toEqual({ kind: 'compose', id: '921' })
    expect(parseTaskLogSearch('?task-log=bad/path&id=921')).toBeNull()
  })

  it('opens a new browser tab on Web', async () => {
    const open = vi.fn(() => ({ closed: false }))
    const result = await openTaskLog(
      { kind: 'compose', id: 921, title: '合成日志 · 任务 921' },
      { win: { __WT_MEDIA_APP__: 'cloud', open, location: { assign: vi.fn() } } },
    )
    expect(open).toHaveBeenCalledWith('/task-logs/compose/921', '_blank', 'noopener')
    expect(result).toEqual({ mode: 'web', path: '/task-logs/compose/921' })
  })

  it('invokes generic open_task_log_window command on Tauri Desktop', async () => {
    const invokeImpl = vi.fn().mockResolvedValue(undefined)
    const result = await openTaskLog(
      { kind: 'compose', id: 921, title: '合成日志 · 任务 921' },
      {
        win: { __WT_MEDIA_APP__: 'desktop', __TAURI_INTERNALS__: {} },
        invokeImpl,
      },
    )
    expect(invokeImpl).toHaveBeenCalledWith('open_task_log_window', {
      kind: 'compose',
      taskId: '921',
      title: '合成日志 · 任务 921',
    })
    expect(result).toEqual({ mode: 'desktop', path: '/task-logs/compose/921' })
  })

  it('awaits cloudBaseUrl before setting desktop cloud origin in standalone task log boot', () => {
    const desktopMain = readFileSync(new URL('../../apps/desktop/main.ts', import.meta.url), 'utf8')
    expect(desktopMain).not.toContain('setDesktopCloudOrigin(cloudBaseUrl())')
    expect(desktopMain).toContain('cloudBaseUrl().catch')
  })
})
