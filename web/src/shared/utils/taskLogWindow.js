// 统一任务日志打开器：业务侧只传 { kind, id, title }，不感知 Web 新标签页与 Desktop 独立原生窗差异。
// 静态导入 @tauri-apps/api/core，避免打包态 Tauri WebView 动态导入 node_modules 失败。
import { invoke as tauriInvoke } from '@tauri-apps/api/core'

const KIND_PATTERN = /^[a-z][a-z0-9-]{0,31}$/

export function normalizeTaskLogKind(kind) {
  const value = String(kind || '').trim().toLowerCase()
  return KIND_PATTERN.test(value) ? value : ''
}

export function normalizeTaskLogId(id) {
  const text = String(id ?? '').trim()
  if (!/^[1-9][0-9]*$/.test(text)) return ''
  return text
}

export function buildTaskLogPath(kind, id) {
  const cleanKind = normalizeTaskLogKind(kind)
  const cleanId = normalizeTaskLogId(id)
  if (!cleanKind || !cleanId) return ''
  return `/task-logs/${cleanKind}/${cleanId}`
}

export function parseTaskLogSearch(search = '') {
  const params = new URLSearchParams(search || '')
  const kind = normalizeTaskLogKind(params.get('task-log'))
  const id = normalizeTaskLogId(params.get('id'))
  if (!kind || !id) return null
  return { kind, id }
}

export function isDesktopTauriRuntime(win = typeof window === 'undefined' ? null : window) {
  if (!win) return false
  return win.__WT_MEDIA_APP__ === 'desktop' && Boolean(win.__TAURI_INTERNALS__ || win.__TAURI__)
}

export async function openTaskLog(
  { kind, id, title = '' },
  {
    win = typeof window === 'undefined' ? null : window,
    invokeImpl = null,
  } = {},
) {
  const cleanKind = normalizeTaskLogKind(kind)
  const cleanId = normalizeTaskLogId(id)
  if (!cleanKind || !cleanId) {
    throw new Error('任务日志参数无效')
  }
  const path = `/task-logs/${cleanKind}/${cleanId}`
  if (isDesktopTauriRuntime(win)) {
    const invoke = invokeImpl || tauriInvoke
    await invoke('open_task_log_window', {
      kind: cleanKind,
      taskId: cleanId,
      title: String(title || '').trim(),
    })
    return { mode: 'desktop', path }
  }
  if (!win) return { mode: 'web', path }
  const opened = win.open(path, '_blank', 'noopener')
  if (!opened) {
    win.location.assign(path)
    return { mode: 'web-same-tab', path }
  }
  return { mode: 'web', path }
}
