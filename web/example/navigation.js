import { localPreviewLink } from './preview-links.js'
import { miningBookPath, miningPageForScene } from './proto/publishing-design/scene-books.js'

const isMiningBook = location.pathname === miningBookPath || location.pathname === miningBookPath.replace('index.html', '')
if (isMiningBook && window === window.top) {
  const target = miningPageForScene(new URLSearchParams(location.search).get('scene'))
  location.replace(`/example/operations/${target.path}${location.search}${location.hash}`)
} else if (window !== window.top && (isMiningBook || location.pathname === '/example/proto/content-mining/product.html')) {
  const stylesheet = document.createElement('link')
  stylesheet.rel = 'stylesheet'
  stylesheet.href = '/example/common/workbench-scene.css'
  document.head.append(stylesheet)
}

document.addEventListener('click', event => {
  const anchor = event.target.closest?.('a[href]')
  if (!anchor || event.defaultPrevented || anchor.hasAttribute('download')) return
  const original = anchor.href
  const mapped = localPreviewLink(original)
  if (mapped.startsWith('/')) anchor.href = mapped
  else if (new URL(original).origin === location.origin && new URL(original).pathname.endsWith('.md')) {
    const url = new URL(original)
    if (url.pathname.startsWith('/example/')) anchor.href = `/__docs/cloud/web${url.pathname}${url.search}${url.hash}`
  }
}, true)
