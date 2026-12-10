import { expect, it, vi } from 'vitest'

it('sends exact comment filters, sync scope, batch actions and AI requests', async () => {
  const { createCommentsClient } = await import('./CommentsApi.js')
  const respond = (data) => new Response(JSON.stringify({ errcode: 0, data }))
  const fetch = vi.fn()
    .mockResolvedValueOnce(respond({ items: [], total: 0 }))
    .mockResolvedValueOnce(respond({ queued_count: 2 }))
    .mockResolvedValueOnce(respond({ task_ids: ['14'] }))
    .mockResolvedValueOnce(respond({ task_ids: ['15'] }))
    .mockResolvedValueOnce(respond({ content: '谢谢支持！' }))
  const client = createCommentsClient({ fetch })
  const scope = { work_id: '9007199254740993', platform: 'baidu', media_account_id: '21' }
  const params = {
    ...scope, reply_status: 'unreplied', is_pinned: false, keyword: '攻略',
    commented_from: '2026-12-07T16:00:00Z', commented_to: '2026-12-08T15:59:59.999999Z', page: 2, page_size: 10,
  }
  await expect(client.list(params)).resolves.toEqual({ items: [], total: 0 })
  await expect(client.sync(scope)).resolves.toEqual({ queued_count: 2 })
  const reply = { comment_ids: ['4', '8'], action: 'reply', content: '谢谢！', pin_reply: true, request_key: 'reply-key' }
  await expect(client.batchAction(reply)).resolves.toEqual({ task_ids: ['14'] })
  const unpin = { comment_ids: ['4'], action: 'unpin', request_key: 'unpin-key' }
  await expect(client.batchAction(unpin)).resolves.toEqual({ task_ids: ['15'] })
  await expect(client.aiDraft('4')).resolves.toEqual({ content: '谢谢支持！' })

  expect(fetch.mock.calls[0][0]).toBe(`/api/v1/comment?${new URLSearchParams(params)}`)
  expect(fetch.mock.calls.slice(1).map(([url, { method, body }]) => [url, method, JSON.parse(body)])).toEqual([
    ['/api/v1/comment/sync', 'POST', scope],
    ['/api/v1/comment/batch-action', 'POST', reply],
    ['/api/v1/comment/batch-action', 'POST', unpin],
    ['/api/v1/comment/4/ai-draft', 'POST', {}],
  ])
})

it('reuses a request key after an uncertain response and releases it on acceptance', async () => {
  const { createCommentSubmitter } = await import('./CommentsApi.js')
  const send = vi.fn()
    .mockRejectedValueOnce(new TypeError('Failed to fetch'))
    .mockResolvedValue({ task_ids: ['14'] })
  const submit = createCommentSubmitter(send, journalOptions())
  const input = { comment_ids: ['8', '4'], action: 'reply', content: '谢谢！', pin_reply: false }
  await expect(submit.submit(input)).rejects.toThrow('Failed to fetch')
  const original = submit.readPending()
  await expect(submit.submit({ ...input, comment_ids: ['4', '8'], content: '修改后的回复', pin_reply: true }))
    .rejects.toMatchObject({ pending: original })
  expect(send).toHaveBeenCalledTimes(1)
  await submit.retry(original.request_key)
  await submit.submit(input)
  expect(send.mock.calls[1][0]).toEqual(send.mock.calls[0][0])
  expect(send.mock.calls[2][0].request_key).not.toBe(send.mock.calls[0][0].request_key)
})

it('keeps the retry key when the queue receipt omits task IDs', async () => {
  const { createCommentSubmitter } = await import('./CommentsApi.js')
  const send = vi.fn().mockResolvedValueOnce({ task_ids: [] }).mockResolvedValue({ task_ids: ['14'] })
  const submit = createCommentSubmitter(send, journalOptions())
  const input = { comment_ids: ['4'], action: 'pin' }
  await expect(submit.submit(input)).rejects.toThrow('任务入队结果待确认')
  await expect(submit.retry(submit.readPending().request_key)).resolves.toEqual({ task_ids: ['14'] })
  expect(send.mock.calls[0][0].request_key).toBe(send.mock.calls[1][0].request_key)
})

it('allows edits after explicit validation rejects a first submission', async () => {
  const { createCommentsClient, createCommentSubmitter } = await import('./CommentsApi.js')
  const fetch = vi.fn()
    .mockResolvedValueOnce(new Response(JSON.stringify({ errcode: 21001, message: '请检查评论管理请求参数' }), { status: 400 }))
    .mockResolvedValueOnce(new Response(JSON.stringify({ errcode: 0, data: { task_ids: ['14'] } })))
  const submit = createCommentSubmitter(createCommentsClient({ fetch }).batchAction, journalOptions())
  const input = { comment_ids: ['4'], action: 'reply', content: '原回复' }
  await expect(submit.submit(input)).rejects.toMatchObject({ status: 400 })
  await expect(submit.submit({ ...input, content: '已修正' })).resolves.toEqual({ task_ids: ['14'] })
  const [first, second] = fetch.mock.calls.map(([, { body }]) => JSON.parse(body))
  expect(second.content).toBe('已修正')
  expect(second.request_key).not.toBe(first.request_key)
})

it('keeps a reply pending when replay is rejected after an ambiguous response', async () => {
  const { createCommentsClient, createCommentSubmitter, CommentSubmissionUncertain } = await import('./CommentsApi.js')
  const fetch = vi.fn()
    .mockResolvedValueOnce(new Response(JSON.stringify({ errcode: 1 }), { status: 503 }))
    .mockResolvedValueOnce(new Response(JSON.stringify({ errcode: 21001 }), { status: 400 }))
    .mockResolvedValueOnce(new Response(JSON.stringify({ errcode: 0, data: { task_ids: ['14'] } })))
  const submit = createCommentSubmitter(createCommentsClient({ fetch }).batchAction, journalOptions())
  const original = { comment_ids: ['4'], action: 'reply', content: '原回复' }
  await expect(submit.submit(original)).rejects.toBeInstanceOf(CommentSubmissionUncertain)
  const key = submit.readPending().request_key
  await expect(submit.retry(key)).rejects.toBeInstanceOf(CommentSubmissionUncertain)
  await expect(submit.retry(key)).resolves.toEqual({ task_ids: ['14'] })
  const bodies = fetch.mock.calls.map(([, { body }]) => JSON.parse(body))
  expect(bodies).toEqual([bodies[0], bodies[0], bodies[0]])
})


function journalOptions() {
  const records = new Map()
  const storage = {
    getItem: vi.fn(key => records.get(key) ?? null),
    setItem: vi.fn((key, value) => records.set(key, value)),
    removeItem: vi.fn(key => records.delete(key)),
  }
  const queued = new Map()
  const locks = { request: vi.fn((key, options, run = options) => {
    if (options.ifAvailable && queued.has(key)) return Promise.resolve().then(() => run(null))
    const next = (queued.get(key) ?? Promise.resolve()).then(() => run({ name: key }))
    const settled = next.finally(() => {
      if (queued.get(key) === tail) queued.delete(key)
    })
    const tail = settled.catch(() => {})
    queued.set(key, tail)
    return settled
  }) }
  return { origin: 'https://cloud.example', runtime: 'cloud', userId: '9', storage, locks }
}

it('restores only the matching user’s persisted request and waits for explicit retry', async () => {
  const { createCommentSubmitter } = await import('./CommentsApi.js')
  const options = journalOptions()
  const send = vi.fn().mockImplementationOnce(body => {
    expect(JSON.parse(options.storage.setItem.mock.calls.at(-1)[1])).toEqual(body)
    throw new TypeError('Failed to fetch')
  }).mockResolvedValue({ task_ids: ['14'] })
  const first = createCommentSubmitter(send, options)
  await expect(first.submit({ comment_ids: ['4'], action: 'reply', content: '原回复', pin_reply: true })).rejects.toThrow('Failed to fetch')
  const original = send.mock.calls[0][0]
  const reloaded = createCommentSubmitter(send, options)
  const otherUser = createCommentSubmitter(send, { ...options, userId: '11' })
  expect(otherUser.readPending()).toBeNull()
  expect(reloaded.readPending()).toEqual(original)
  expect(send).toHaveBeenCalledTimes(1)
  await otherUser.submit({ comment_ids: ['4'], action: 'reply', content: '另一用户' })
  expect(send.mock.calls[1][0].request_key).not.toBe(original.request_key)
  await reloaded.retry(original.request_key)
  expect(send.mock.calls[2][0]).toEqual(original)
  expect(reloaded.readPending()).toBeNull()
})

it.each(['getItem', 'setItem'])('sends nothing if browser storage %s fails', async method => {
  const { createCommentSubmitter } = await import('./CommentsApi.js')
  const options = journalOptions()
  options.storage[method].mockImplementation(() => { throw new Error('storage offline') })
  const send = vi.fn()
  const submitter = createCommentSubmitter(send, options)
  await expect(submitter.submit({ comment_ids: ['4'], action: 'reply', content: '原回复' })).rejects.toThrow(/保存|读取/)
  expect(send).not.toHaveBeenCalled()
})

it('serializes tabs and only sends one explicit retry for the stored request', async () => {
  const { createCommentSubmitter } = await import('./CommentsApi.js')
  const options = journalOptions()
  const send = vi.fn().mockRejectedValueOnce(new Error('Lost response')).mockResolvedValue({ task_ids: ['14'] })
  const tab = createCommentSubmitter(send, options)
  const other = createCommentSubmitter(send, options)
  await expect(tab.submit({ comment_ids: ['4'], action: 'reply', content: '原回复' })).rejects.toThrow('Lost response')
  const key = tab.readPending().request_key
  const results = await Promise.allSettled([tab.retry(key), other.retry(key)])
  expect(results.map(result => result.status)).toEqual(['fulfilled', 'rejected'])
  expect(send).toHaveBeenCalledTimes(2)
  expect(send.mock.calls[0][0]).toEqual(send.mock.calls[1][0])
})

it('does not queue a second tab’s fresh submission behind an in-flight request', async () => {
  const { createCommentSubmitter } = await import('./CommentsApi.js')
  const options = journalOptions()
  let finish
  const firstResponse = new Promise(resolve => { finish = resolve })
  const send = vi.fn().mockReturnValueOnce(firstResponse).mockResolvedValue({ task_ids: ['15'] })
  const tab = createCommentSubmitter(send, options)
  const other = createCommentSubmitter(send, options)
  const input = { comment_ids: ['4'], action: 'reply', content: '原回复' }
  const first = tab.submit(input)
  await vi.waitFor(() => expect(send).toHaveBeenCalledTimes(1))
  const second = other.submit(input).then(() => null, error => error)
  finish({ task_ids: ['14'] })
  await first
  expect(await second).toMatchObject({ message: expect.stringContaining('正在提交') })
  expect(send).toHaveBeenCalledTimes(1)
})
