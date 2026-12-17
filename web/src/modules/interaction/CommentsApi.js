import { ApiError, createApiClient } from '../../shared/api/http.js'

export function createCommentsClient({ base = '/api/v1', fetch = globalThis.fetch } = {}) {
  const api = createApiClient({ base, fetchImpl: fetch })
  return {
    list: (params) => api.get('/comment', params),
    listWorks: (params) => api.get('/comment/works', params),
    sync: (scope) => api.post('/comment/sync', scope),
    syncWorkDirect: (workId) => api.post(`/comment/works/${workId}/sync-now`, {}),
    batchAction: (input) => api.post('/comment/batch-action', input),
    aiDraft: (id) => api.post(`/comment/${id}/ai-draft`, {}),
  }
}

export class CommentSubmissionUncertain extends Error {
  constructor(cause, pending) {
    super(cause.message, { cause })
    this.pending = pending
  }
}

export class CommentSubmissionStale extends Error {
  constructor() {
    super('原请求已不在待确认列表，请查看互动任务')
  }
}

const validId = (value) => typeof value === 'string' && /^[1-9][0-9]*$/.test(value)

export function createCommentSubmitter(send, { origin, runtime, userId, checkIdentity, storage, locks = globalThis.navigator?.locks }) {
  const key = JSON.stringify(['wt-media:comment-command:v1', origin, runtime, userId])

  function accessStorage(action, useStorage) {
    try {
      return useStorage(storage ?? globalThis.localStorage)
    } catch (cause) {
      throw new Error(`无法${action}待确认的评论请求，请检查客户端存储`, { cause })
    }
  }

  function readPending() {
    return accessStorage('读取', (store) => {
      const raw = store.getItem(key)
      if (raw === null) return null
      const input = JSON.parse(raw)
      if (!['reply', 'pin', 'unpin', 'delete'].includes(input?.action) ||
          typeof input.request_key !== 'string' || !input.request_key ||
          !Array.isArray(input.comment_ids) || !input.comment_ids.length || !input.comment_ids.every(validId) ||
          (input.action === 'reply' && (typeof input.content !== 'string' || !input.content.trim())) ||
          (input.pin_reply !== undefined && typeof input.pin_reply !== 'boolean')) {
        throw new Error('无效的评论请求记录')
      }
      return input
    })
  }

  async function exclusive(run) {
    if (!origin || !validId(userId) || !locks?.request) throw new Error('当前客户端无法安全保存待确认的评论请求')
    return locks.request(key, { ifAvailable: true }, (lock) => {
      if (!lock) throw new Error('同一账号的评论操作正在提交，请稍后核对')
      return run()
    })
  }

  function clear(input) {
    try {
      accessStorage('清除', (store) => store.removeItem(key))
    } catch (error) {
      throw new CommentSubmissionUncertain(error, input)
    }
  }

  async function dispatch(input, replaying) {
    let result
    try {
      result = await send(input)
      if (!Array.isArray(result?.task_ids) || !result.task_ids.length || !result.task_ids.every(validId)) {
        throw new Error('任务入队结果待确认，请重试当前操作')
      }
    } catch (error) {
      if (!replaying && error instanceof ApiError && error.status >= 400 && error.status < 500 &&
          error.status !== 408 && error.status !== 429) {
        clear(input)
        throw error
      }
      throw new CommentSubmissionUncertain(error, input)
    }
    clear(input)
    return result
  }

  return {
    readPending,
    submit: (input) => exclusive(async () => {
      const pending = readPending()
      if (pending) throw new CommentSubmissionUncertain(new Error('已有待确认的评论操作'), pending)
      await checkIdentity?.()
      const request = {
        ...input,
        comment_ids: [...input.comment_ids].sort(),
        request_key: globalThis.crypto.randomUUID?.() ||
          Array.from(globalThis.crypto.getRandomValues(new Uint8Array(16)), (byte) => byte.toString(16).padStart(2, '0')).join(''),
      }
      // 请求可能已到达 Cloud，必须先保存原文与请求键，再发送。
      accessStorage('保存', (store) => store.setItem(key, JSON.stringify(request)))
      return dispatch(request, false)
    }),
    retry: (requestKey) => exclusive(async () => {
      const pending = readPending()
      if (!pending) throw new CommentSubmissionStale()
      if (pending.request_key !== requestKey) {
        throw new CommentSubmissionUncertain(new Error('已有另一项待确认的评论操作'), pending)
      }
      await checkIdentity?.()
      return dispatch(pending, true)
    }),
  }
}
