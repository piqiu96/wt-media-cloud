import { formatLogTime } from '../../shared/utils/datetime.js'
import { formatBytes, formatDurationMs } from '../../shared/utils/units.js'
import { normalizeLogLevel } from '../../shared/ui/resource/logEntries.js'
import { attemptSteps, stepMetricsText } from '../compose/attemptSteps.js'

export const COMPOSE_STAGE_LABELS = {
  prepare: '准备',
  cutting: '合成',
  uploading: '上传',
  committing: '保存',
}

export function normalizeComposeStage(stage) {
  const key = String(stage || '').trim().toLowerCase()
  if (!key) return ''
  if (key.includes('cut') || key.includes('compose') || key.includes('render')) return 'cutting'
  if (key.includes('upload')) return 'uploading'
  if (key.includes('commit') || key.includes('save') || key.includes('cover')) return 'committing'
  return 'prepare'
}

function formatDetailField(key, value) {
  if (value === undefined || value === null || value === '') return ''
  if (key === 'avg_mbps') {
    const n = Number(value)
    if (Number.isFinite(n)) return `速率 ${n.toFixed(1)} Mbps`
  }
  if (key === 'size_bytes') {
    const formatted = formatBytes(value)
    if (formatted !== '-') return `体积 ${formatted}`
  }
  if (key === 'duration_ms') {
    const n = Number(value)
    if (Number.isFinite(n) && n >= 0) {
      return n < 100 ? `耗时 ${Math.round(n)} ms` : `耗时 ${formatDurationMs(n)}`
    }
  }
  const text = Array.isArray(value) ? value.join('，') : String(value)
  return `${key}=${text}`
}

export function formatComposeLogEntry(entry, index = 0) {
  const scope = normalizeComposeStage(entry?.stage)
  const fields = Object.entries(entry?.detail || {})
    .map(([key, value]) => formatDetailField(key, value))
    .filter(Boolean)
  const message = [entry?.event, ...fields].filter(Boolean).join(' · ')
  const rawFields = Object.entries(entry?.detail || {})
    .map(([key, value]) => `${key}=${Array.isArray(value) ? value.join('，') : value}`)
  const raw = [
    formatLogTime(entry?.ts),
    `[${normalizeLogLevel(entry?.level).toUpperCase()}]`,
    entry?.stage,
    entry?.event,
    ...rawFields,
  ].filter(Boolean).join(' ')
  return {
    key: `compose-log-${index}`,
    ts: formatLogTime(entry?.ts),
    level: normalizeLogLevel(entry?.level),
    scope,
    scopeLabel: COMPOSE_STAGE_LABELS[scope] || entry?.stage || '—',
    message: message || '—',
    noise: entry?.event === 'ffmpeg.progress',
    raw,
  }
}

export function buildComposeStagePills(attempt) {
  return attemptSteps(attempt).map((step, index) => {
    const scope = normalizeComposeStage(step.step || step.label)
    const metrics = stepMetricsText(step)
    const tipParts = [metrics, step.error_label].filter(Boolean)
    return {
      key: `${step.step || 'step'}-${index}`,
      scope,
      label: step.label || COMPOSE_STAGE_LABELS[scope] || step.step,
      durationText: Number(step.duration_ms) > 0 ? formatDurationMs(step.duration_ms) : '—',
      tooltip: tipParts.join(' · '),
      state: step.error_label ? 'error' : 'ok',
    }
  })
}

export function formatComposeDiagnosticJson(taskId, attempt) {
  if (!attempt) return ''
  return JSON.stringify(
    {
      task_id: Number(taskId) || taskId,
      attempt: attempt.attempt,
      logs: attempt.logs_json || [],
      steps: attempt.steps || [],
    },
    null,
    2,
  )
}
