import { describe, expect, it } from 'vitest'
import { canQueueOutputDownload, canDownloadOutput, outputDownloadState, outputTitle } from './outputManagement.js'

const task = (status, extra = {}) => ({
  asset_type: 'composite_output', asset_id: 59, execution_scope: 'local_agent',
  purpose: 'user_download', status, file_name: '成片-59.mp4', ...extra,
})

describe('output management facts', () => {
  it('uses only the fixed output name and leaves missing history unknown', () => {
    expect(outputTitle({ name: '原素材 · 原组' }, '改名素材', '新策略')).toBe('原素材 · 原组')
    expect(outputTitle({ material_id: 161 }, '现素材', '现策略')).toBe('—')
  })

  it('uses successful transfers on Web and checks local presence on Desktop', () => {
    expect(outputDownloadState([], 59, null, false, 'downloaded').key).toBe('downloaded')
    expect(outputDownloadState([], 59, null, false).key).toBe('not_downloaded')
    expect(outputDownloadState([task('running')], 59, null, true).key).toBe('downloading')
    expect(outputDownloadState([task('failed')], 59, null, true).key).toBe('failed')
    expect(outputDownloadState([task('success')], 59, null, false).key).toBe('downloaded')
    expect(outputDownloadState([task('success')], 59, { presence: 'absent' }, true).key).toBe('not_downloaded')
    expect(outputDownloadState([task('success')], 59, { presence: 'present_current', directory: '/saved' }, true).key).toBe('downloaded')
  })

  it('keeps an existing file even if a later retry failed', () => {
    const state = outputDownloadState([task('failed'), task('success')], 59, { presence: 'present_elsewhere' }, true)
    expect(state.key).toBe('downloaded')
    expect(state.fileName).toBe('成片-59.mp4')
  })

  it('only lets actionable rows enter bulk download selection', () => {
    for (const key of ['not_downloaded', 'failed']) expect(canQueueOutputDownload({ key })).toBe(true)
    for (const key of ['downloaded', 'downloading', 'unverified', 'unknown']) expect(canQueueOutputDownload({ key })).toBe(false)
  })
  it('resets cancelled downloads and respects access', () => {
    expect(outputDownloadState([task('cancelled')],59,null,true).key).toBe('not_downloaded')
    expect(canDownloadOutput({actions:{download:false}},{key:'not_downloaded'})).toBe(false)
  })

})
