import { expect, it, vi } from 'vitest'

it('sends template filters and preserves mutation and delete revisions', async () => {
  const { createTemplateClient } = await import('./TemplateApi.js')
  const fetch = vi.fn(async (url, { method }) => new Response(JSON.stringify({
    errcode: 0, data: method === 'GET' ? { items: [], total: 0 } : null,
  })))
  const client = createTemplateClient({ fetch })
  const input = { scope: 'team', category_id: '0', template_type: 'reply', title: '攻略', content: '攻略在简介', enabled: true }
  const id = '9007199254740993'
  const revision = '12'
  await expect(client.list({ scope: 'team', category_id: '0', template_type: 'reply', enabled: false })).resolves.toEqual({ items: [], total: 0 })
  await client.create(input)
  await client.update(id, { ...input, revision })
  await client.update(id, { enabled: false, revision })
  await client.delete(id, revision)
  await client.copyToPersonal(id)

  expect(fetch.mock.calls.map(([url, { method, body }]) => [url, method, body && JSON.parse(body)])).toEqual([
    ['/api/v1/comment-template?scope=team&category_id=0&template_type=reply&enabled=false', 'GET', undefined],
    ['/api/v1/comment-template', 'POST', input],
    [`/api/v1/comment-template/${id}`, 'PUT', { ...input, revision }],
    [`/api/v1/comment-template/${id}`, 'PUT', { enabled: false, revision }],
    [`/api/v1/comment-template/${id}?revision=12`, 'DELETE', undefined],
    [`/api/v1/comment-template/${id}/copy-to-personal`, 'POST', {}],
  ])
})
