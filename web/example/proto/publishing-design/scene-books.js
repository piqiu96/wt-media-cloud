export const miningPages = [
  { id: 'content-mining', label: '内容池', path: 'mining/pool', icon: 'folder', scene: 'P01' },
  { id: 'mining-strategies', label: '挖掘策略', path: 'mining/strategies', icon: 'settings', scene: 'S01' },
  { id: 'mining-tasks', label: '挖掘任务', path: 'mining/tasks', icon: 'list', scene: 'T01' },
]

export function miningPageForScene(scene = '') {
  return miningPages.find(page => page.scene[0] === scene?.[0]) || miningPages[0]
}

export const sceneBooks = [
  { id: 'browser-proxy', label: '浏览器窗口', path: 'resources/browser-proxy', icon: 'settings', module: 'window' },
  { id: 'proxies', label: '代理管理', path: 'resources/proxies', icon: 'settings', module: 'proxy', source: 'browser-proxy', initialScene: 'p-list' },
  { id: 'social-accounts', label: '社媒账号', path: 'resources/social-accounts', icon: 'list' },
  ...miningPages,
]

export function sceneBookAddress(book) {
  return `/example/proto/${book.scene ? 'content-mining' : book.source || book.id}/index.html`
}
