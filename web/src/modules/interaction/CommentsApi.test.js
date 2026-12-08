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
  const submit = createCommentSubmitter(send)
  const input = { comment_ids: ['8', '4'], action: 'reply', content: '谢谢！', pin_reply: false }
  await expect(submit(input)).rejects.toThrow('Failed to fetch')
  await submit({ ...input, comment_ids: ['4', '8'] })
  await submit(input)
  expect(send.mock.calls[0][0].request_key).toBe(send.mock.calls[1][0].request_key)
  expect(send.mock.calls[2][0].request_key).not.toBe(send.mock.calls[0][0].request_key)
})

it('keeps the retry key when the queue receipt omits task IDs', async () => {
  const { createCommentSubmitter } = await import('./CommentsApi.js')
  const send = vi.fn().mockResolvedValueOnce({ task_ids: [] }).mockResolvedValue({ task_ids: ['14'] })
  const submit = createCommentSubmitter(send)
  const input = { comment_ids: ['4'], action: 'pin' }
  await expect(submit(input)).rejects.toThrow('任务入队结果待确认')
  await expect(submit(input)).resolves.toEqual({ task_ids: ['14'] })
  expect(send.mock.calls[0][0].request_key).toBe(send.mock.calls[1][0].request_key)
})
