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
  for (let page=1; ; page++) {
    const data = await fetchPage({...params,page,page_size:100})
    matches.push(...data.items.filter(item => stateFor(item).key === status))
    if (page*100 >= data.total || !data.items.length) break
  }
  const start = (params.page-1)*params.page_size
  return {items:matches.slice(start,start+params.page_size),total:matches.length}
}
