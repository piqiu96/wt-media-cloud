// 通用日志行模型与纯函数过滤工具：同时服务结构化云端日志与纯文本流式本机日志。

export function normalizeLogLevel(value) {
  const lower = String(value || '').trim().toLowerCase()
  if (lower === 'error' || lower === 'err' || lower === 'fatal') return 'error'
  if (lower === 'warn' || lower === 'warning') return 'warn'
  return 'info'
}

const PLAIN_LINE_PATTERN = /^(\d{4}[-/]\d{2}[-/]\d{2}[T ]\d{2}:\d{2}:\d{2}(?:\.\d+)?(?:Z|[+-]\d{2}:?\d{2})?|\d{2}[-/]\d{2}\s+\d{2}:\d{2}:\d{2}|\d{2}:\d{2}:\d{2}(?:\.\d+)?)\s+\[(ERROR|WARN|WARNING|INFO|DEBUG)\]\s*(.*)$/i
const LEVEL_ONLY_PATTERN = /^\[(ERROR|WARN|WARNING|INFO|DEBUG)\]\s*(.*)$/i

function formatRawTimestamp(raw) {
  const text = String(raw || '').trim()
  if (!text) return ''
  if (/^\d{4}[-/]\d{2}[-/]\d{2}T/.test(text)) {
    const parsed = new Date(text)
    if (!Number.isNaN(parsed.getTime())) {
      return parsed.toLocaleString('zh-CN', {
        hourCycle: 'h23',
        month: '2-digit',
        day: '2-digit',
        hour: '2-digit',
        minute: '2-digit',
        second: '2-digit',
      })
    }
  }
  const fullMatch = /^\d{4}[-/](\d{2})[-/](\d{2})[T ](\d{2}:\d{2}:\d{2})/.exec(text)
  if (fullMatch) return `${fullMatch[1]}/${fullMatch[2]} ${fullMatch[3]}`
  return text.replace(/\.\d+$/, '')
}

/**
 * 解析单行纯文本日志为统一结构；无法匹配时原样落到 message，绝不丢原文。
 */
export function parsePlainLogLine(line, index = 0) {
  const raw = String(line ?? '')
  const matched = PLAIN_LINE_PATTERN.exec(raw)
  if (matched) {
    return {
      key: `line-${index}`,
      ts: formatRawTimestamp(matched[1]),
      level: normalizeLogLevel(matched[2]),
      scope: '',
      scopeLabel: '',
      message: matched[3] || '',
      noise: false,
      raw,
    }
  }
  const levelOnly = LEVEL_ONLY_PATTERN.exec(raw)
  if (levelOnly) {
    return {
      key: `line-${index}`,
      ts: '',
      level: normalizeLogLevel(levelOnly[1]),
      scope: '',
      scopeLabel: '',
      message: levelOnly[2] || '',
      noise: false,
      raw,
    }
  }
  return {
    key: `line-${index}`,
    ts: '',
    level: 'info',
    scope: '',
    scopeLabel: '',
    message: raw,
    noise: false,
    raw,
  }
}

export function filterLogEntries(entries, { level = 'all', hideNoise = false, scope = '' } = {}) {
  const list = Array.isArray(entries) ? entries : []
  return list.filter((entry) => {
    if (!entry) return false
    if (hideNoise && entry.noise) return false
    const lvl = normalizeLogLevel(entry.level)
    if (level === 'warn' && lvl !== 'warn' && lvl !== 'error') return false
    if (scope && entry.scope !== scope) return false
    return true
  })
}

export function countNoiseEntries(entries) {
  if (!Array.isArray(entries)) return 0
  return entries.reduce((count, entry) => count + (entry?.noise ? 1 : 0), 0)
}

export function formatPlainLogText(entries) {
  if (!Array.isArray(entries)) return ''
  return entries
    .map((entry) => {
      if (!entry) return ''
      if (typeof entry.raw === 'string' && entry.raw) return entry.raw
      const parts = [
        entry.ts,
        entry.level ? `[${normalizeLogLevel(entry.level).toUpperCase()}]` : '',
        entry.scopeLabel || entry.scope,
        entry.message,
      ].filter(Boolean)
      return parts.join(' ')
    })
    .filter(Boolean)
    .join('\n')
}
