export const workFormats = [
  { value: 'video', label: '视频' },
  { value: 'article', label: '图文' },
]

const engagement = ['likes', 'favorites', 'comments']
const fields = {
  views: { label: '播放量', short: '播放', increment: 420 },
  reads: { label: '阅读量', short: '阅读', increment: 350 },
  likes: { label: '点赞量', short: '点赞', increment: 25 },
  favorites: { label: '收藏量', short: '收藏', increment: 12 },
  coins: { label: '投币量', short: '投币', increment: 8 },
  comments: { label: '评论量', short: '评论', increment: 5 },
}
const profiles = {
  B站: { video: ['views', 'likes', 'favorites', 'coins', 'comments'], article: ['reads', ...engagement] },
  小红书: { video: ['views', ...engagement], article: engagement },
  百家号: { video: ['views', 'likes', 'comments'], article: ['reads', 'likes', 'comments'] },
}

export function metricsForWork(work) {
  const keys = profiles[work?.platform]?.[work?.format || 'video'] || []
  return keys.map(key => ({ key, ...fields[key] }))
}

export function exampleMetrics(work, previous) {
  return Object.fromEntries(metricsForWork(work).map(field => [field.key, (previous?.[field.key] ?? 0) + field.increment]))
}

export const metricValue = value => Number.isFinite(value) ? value.toLocaleString('zh-CN') : '—'
