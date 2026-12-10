import { isOperationRoute, legacyOperationURL, operationsBase } from './proto/publishing-design/routes.js'
import { commonGalleryPath } from './common/routes.js'

export function createOperationsMiddleware() {
  return (req, res, next) => {
    if (req.method !== 'GET' && req.method !== 'HEAD') return next()
    const url = new URL(req.url, 'http://localhost')
    const path = url.pathname.replace(/\/$/, '')
    const isWorkbench = path.startsWith(operationsBase + '/') || path === operationsBase
    const isHome = path === '' || path === '/index.html' || path === '/example' || path === '/example/index.html'
    const retiredHome = isHome && url.searchParams.get('view') === 'publishing'
    if (retiredHome || (isWorkbench && !isOperationRoute(url) && !legacyOperationURL(url))) {
      res.statusCode = 404
      res.setHeader('Content-Type', 'text/plain; charset=utf-8')
      return res.end(req.method === 'HEAD' ? undefined : '原型页面不存在')
    }
    if (isWorkbench || path === commonGalleryPath) req.url = '/example/index.html'
    next()
  }
}
