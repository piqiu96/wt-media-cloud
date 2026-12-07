export const miningPages = [
  { id: 'content-mining', label: '内容池', path: 'mining/pool', icon: 'folder', scene: 'P01' },
  { id: 'mining-strategies', label: '挖掘策略', path: 'mining/strategies', icon: 'settings', scene: 'S01' },
  { id: 'mining-tasks', label: '挖掘任务', path: 'mining/tasks', icon: 'list', scene: 'T01' },
]

export function miningPageForScene(scene = '') {
  return miningPages.find(page => page.scene[0] === scene?.[0]) || miningPages[0]
}

export const miningBookPath = '/example/proto/content-mining/index.html'
