import { createApiClient } from '../../shared/api/http.js'

export function createCommentsClient({ base = '/api/v1', fetch = globalThis.fetch } = {}) {
  const api = createApiClient({ base, fetchImpl: fetch })
  return {
    list: (params) => api.get('/comment', params),
    sync: (scope) => api.post('/comment/sync', scope),
    batchAction: (input) => api.post('/comment/batch-action', input),
    aiDraft: (id) => api.post(`/comment/${id}/ai-draft`, {}),
  }
}

export function createCommentSubmitter(send) {
  const requestKeys = new Map()
  return async (input) => {
    const body = { ...input, comment_ids: [...input.comment_ids].sort() }
    const fingerprint = JSON.stringify(body)
    // 响应丢失后，同一批评论的原样重试必须复用请求键，防止重复发送。
    const key = requestKeys.get(fingerprint) ?? (
      globalThis.crypto.randomUUID?.() ||
      Array.from(globalThis.crypto.getRandomValues(new Uint8Array(16)), (byte) => byte.toString(16).padStart(2, '0')).join('')
    )
    requestKeys.set(fingerprint, key)
    const result = await send({ ...body, request_key: key })
    if (!Array.isArray(result?.task_ids) || !result.task_ids.length) {
      throw new Error('任务入队结果待确认，请重试当前操作')
    }
    requestKeys.delete(fingerprint)
    return result
  }
}
