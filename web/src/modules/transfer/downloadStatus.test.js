import { expect, it, vi } from 'vitest'
import { downloadPage } from './downloadStatus.js'

const params = { page: 2, page_size: 1 }
it('filters across source pages before slicing the result', async () => {
  const fetch = vi.fn(async ({page}) => ({items: [{id:page, key:page === 2 ? 'failed' : 'downloaded'}], total:3}))
  expect(await downloadPage(fetch, params, 'downloaded', row => row)).toEqual({items:[{id:3,key:'downloaded'}],total:2})
  expect(fetch).toHaveBeenCalledTimes(3)
})
it.each([undefined, -1, 10001, 5])('stops on incomplete or excessive total %s', async total => {
  const fetch = vi.fn(async () => ({ items: [], total }))
  await expect(downloadPage(fetch, params, 'failed', row => row)).rejects.toThrow('下载状态筛选')
  expect(fetch).toHaveBeenCalledTimes(1)
})
