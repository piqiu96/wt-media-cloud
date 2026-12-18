import { describe, expect, it } from 'vitest'
import {
  buildComposeStagePills,
  formatComposeDiagnosticJson,
  formatComposeLogEntry,
} from './composeLogAdapter.js'

describe('composeLogAdapter', () => {
  it('formats compose log entries with second precision, noise flag, and readable numbers', () => {
    const progress = formatComposeLogEntry({
      ts: '2026-12-18T03:32:28Z',
      level: 'info',
      stage: 'cutting',
      event: 'ffmpeg.progress',
      detail: { percent: 47 },
    }, 0)
    expect(progress.noise).toBe(true)
    expect(progress.scope).toBe('cutting')
    expect(progress.scopeLabel).toBe('合成')
    expect(progress.ts).toMatch(/\d{2}\/\d{2} \d{2}:\d{2}:\d{2}/)

    const upload = formatComposeLogEntry({
      ts: '2026-12-18T03:33:18Z',
      level: 'info',
      stage: 'uploading',
      event: 'upload.done',
      detail: { avg_mbps: 40.573267306, size_bytes: 129296703, duration_ms: 25493 },
    }, 1)
    expect(upload.noise).toBe(false)
    expect(upload.scopeLabel).toBe('上传')
    expect(upload.message).toContain('速率 40.6 Mbps')
    expect(upload.message).toContain('123.3 MB')
    expect(upload.message).toContain('耗时 25.5 秒')
  })

  it('builds compact stage pills and preserves complete raw JSON diagnostics', () => {
    const attempt = {
      attempt: 1,
      steps: [
        { step: 'prepare_source', label: '准备源素材', duration_ms: 120, metrics: { size_bytes: 64382566 } },
        { step: 'cutting', label: '视频合成', duration_ms: 48004, error_label: '编码失败' },
      ],
      logs_json: [{ ts: '2026-12-18T03:32:28Z', level: 'error', stage: 'cutting', event: 'ffmpeg.failed' }],
    }
    const pills = buildComposeStagePills(attempt)
    expect(pills).toHaveLength(2)
    expect(pills[0]).toMatchObject({ scope: 'prepare', label: '准备源素材', state: 'ok' })
    expect(pills[1]).toMatchObject({ scope: 'cutting', label: '视频合成', state: 'error', tooltip: '编码失败' })

    const parsed = JSON.parse(formatComposeDiagnosticJson(921, attempt))
    expect(parsed).toMatchObject({ task_id: 921, attempt: 1 })
    expect(parsed.logs).toHaveLength(1)
    expect(parsed.steps).toHaveLength(2)
  })
})
