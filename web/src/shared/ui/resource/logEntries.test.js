import { describe, expect, it } from 'vitest'
import {
  countNoiseEntries,
  filterLogEntries,
  formatPlainLogText,
  normalizeLogLevel,
  parsePlainLogLine,
} from './logEntries.js'

describe('logEntries', () => {
  it('normalizes log levels safely', () => {
    expect(normalizeLogLevel('ERROR')).toBe('error')
    expect(normalizeLogLevel('warning')).toBe('warn')
    expect(normalizeLogLevel('WARN')).toBe('warn')
    expect(normalizeLogLevel('info')).toBe('info')
    expect(normalizeLogLevel('')).toBe('info')
  })

  it('parses standard timestamped plain log lines and preserves unparsed lines', () => {
    const parsed = parsePlainLogLine('2026-12-18 14:21:08 [WARN] upload.retry 分片超时', 3)
    expect(parsed).toMatchObject({
      key: 'line-3',
      ts: '12/18 14:21:08',
      level: 'warn',
      message: 'upload.retry 分片超时',
    })

    const clockOnly = parsePlainLogLine('14:21:11 [ERROR] submit failed', 4)
    expect(clockOnly).toMatchObject({
      ts: '14:21:11',
      level: 'error',
      message: 'submit failed',
    })

    const raw = parsePlainLogLine('stack trace line without header', 5)
    expect(raw).toMatchObject({
      ts: '',
      level: 'info',
      message: 'stack trace line without header',
      raw: 'stack trace line without header',
    })
  })

  it('filters by level, noise flag, and scope', () => {
    const entries = [
      { key: '1', level: 'info', scope: 'prepare', message: 'ready', noise: false },
      { key: '2', level: 'info', scope: 'cutting', message: 'progress 40', noise: true },
      { key: '3', level: 'warn', scope: 'cutting', message: 'audio missing', noise: false },
      { key: '4', level: 'error', scope: 'cutting', message: 'ffmpeg failed', noise: false },
    ]
    expect(countNoiseEntries(entries)).toBe(1)
    expect(filterLogEntries(entries, { hideNoise: true }).map((e) => e.key)).toEqual(['1', '3', '4'])
    expect(filterLogEntries(entries, { level: 'warn' }).map((e) => e.key)).toEqual(['3', '4'])
    expect(filterLogEntries(entries, { scope: 'cutting', hideNoise: true }).map((e) => e.key)).toEqual(['3', '4'])
  })

  it('formats plain copy text preferring raw lines', () => {
    const text = formatPlainLogText([
      { raw: '14:21:01 [INFO] raw line' },
      { ts: '12/18 11:32:04', level: 'error', scopeLabel: '合成', message: 'failed' },
    ])
    expect(text).toBe('14:21:01 [INFO] raw line\n12/18 11:32:04 [ERROR] 合成 failed')
  })
})
