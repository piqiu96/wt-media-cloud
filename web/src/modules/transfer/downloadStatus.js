export const downloadOptions = [
  { value: 'not_downloaded', label: '未下载', tone: 'neutral' },
  { value: 'downloading', label: '下载中', tone: 'info' },
  { value: 'downloaded', label: '已下载', tone: 'success' },
  { value: 'failed', label: '下载失败', tone: 'danger' },
]
export function downloadBadge(status, presence) {
  const key = presence === 'absent' && status === 'downloaded' ? 'not_downloaded' : status
  const option = downloadOptions.find(item => item.value === key) || downloadOptions[0]
  return {key:option.value, label:option.label, tone:option.tone}
}

export async function downloadPage(fetchPage, params, status, stateFor) {
  if (!status) return fetchPage(params)
  const matches = []
  const limit = 100
  const maxPages = 100
  let scanned = 0
  for (let page = 1; page <= maxPages; page++) {
    const data = await fetchPage({ ...params, page, page_size: limit })
    if (!Array.isArray(data?.items) || !Number.isSafeInteger(data.total) || data.total < 0) {
      throw new Error('下载状态筛选返回的分页数据不完整')
    }
    if (data.total > maxPages * limit) throw new Error('下载状态筛选最多支持 10000 条，请先缩小查询范围')
    matches.push(...data.items.filter(item => stateFor(item).key === status))
    scanned += data.items.length
    if (scanned >= data.total) break
    if (!data.items.length || page === maxPages) throw new Error('下载状态筛选未能读取完整列表，请重试')
  }
  const start = (params.page-1)*params.page_size
  return {items:matches.slice(start,start+params.page_size),total:matches.length}
}
