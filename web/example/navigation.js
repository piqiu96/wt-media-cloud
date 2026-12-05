import { localPreviewLink } from './preview-links.js'
import { sceneBooks, sceneBookAddress, miningPageForScene } from './proto/publishing-design/scene-books.js'
import { mountResourceReview } from './common/resource-review.js'

const sourceBook = sceneBooks.find(item => {
  const index = sceneBookAddress(item)
  return location.pathname === index || location.pathname === index.replace('index.html', '')
})
const params = new URLSearchParams(location.search)
const sceneModule = window.DESIGN_SCENES?.find(scene => scene.id === params.get('scene'))?.module
const book = sourceBook?.module
  ? sceneBooks.find(item => item.module && item.module === (params.get('section') || sceneModule)) || sourceBook
  : sourceBook
if (book && window === window.top) {
  const target = book.scene ? miningPageForScene(new URLSearchParams(location.search).get('scene')) : book
  location.replace(`/example/operations/${target.path}${location.search}${location.hash}`)
} else if (window !== window.top && (book || location.pathname === '/example/proto/content-mining/product.html')) {
  const stylesheet = document.createElement('link')
  stylesheet.rel = 'stylesheet'
  stylesheet.href = '/example/common/workbench-scene.css'
  document.head.append(stylesheet)
  const catalog = document.querySelector('#design-book > #catalog')
  if (catalog && book) mountResourceReview(book, catalog)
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
