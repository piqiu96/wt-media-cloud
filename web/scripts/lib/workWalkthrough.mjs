import { auditPageUI as auditUI } from './uiAudit.mjs'
import assert from 'node:assert/strict'

export function workFixtureOnly() {
  return {
    name: 'work-fixture-only',
    configureServer(vite) {
      vite.middlewares.use('/api', (_request, response) => {
        response.statusCode = 502
        response.end('Work walkthrough requires a mock API route')
      })
    },
  }
}

export async function isolateWorkPage(page, base) {
  const target = new URL(base)
  if (!['127.0.0.1', 'localhost', '[::1]'].includes(target.hostname)) {
    throw new Error(`Work walkthrough requires a loopback page: ${target.origin}`)
  }
  await page.context().route('**/*', route => {
    const url = new URL(route.request().url())
    if (url.origin === target.origin && url.pathname !== '/api' && !url.pathname.startsWith('/api/')) return route.continue()
    return route.abort('blockedbyclient')
  })
}

export function auditPageUI(page, options) {
  return auditUI(page, { screenshotDir: process.env.WT_MEDIA_BROWSER_EVIDENCE, ...options })
}

export async function scrollWorkTableToRight(page, row) {
  const scroller = page.locator('.resource-list-panel .t-table__content')
  const geometry = await row.evaluate(async (row, scrollerSelector) => {
    const scroller = row.closest(scrollerSelector)
    const operation = row.querySelector('.t-table__cell--fixed-right')
    const first = row.cells[0]
    if (!scroller || !operation) throw new Error('Missing list scroll viewport or fixed action cell')
    scroller.scrollLeft = 0
    const before = { action: operation.getBoundingClientRect().right, first: first.getBoundingClientRect().left }
    scroller.scrollLeft = scroller.scrollWidth
    await new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(resolve)))
    const action = operation.getBoundingClientRect()
    const viewport = scroller.getBoundingClientRect()
    return {
      scroll: scroller.scrollLeft,
      limit: scroller.scrollWidth - scroller.clientWidth,
      contentShift: before.first - first.getBoundingClientRect().left,
      actionShift: Math.abs(before.action - action.right),
      actionVisible: action.right <= viewport.right + 1 && action.left >= viewport.left - 1,
    }
  }, '.t-table__content')
  assert.ok(geometry.limit > 0 && Math.abs(geometry.scroll - geometry.limit) <= 1 &&
    Math.abs(geometry.contentShift - geometry.scroll) <= 1 && geometry.actionShift <= 1 && geometry.actionVisible,
  `Table content must scroll to its right limit with the operation column fixed: ${JSON.stringify(geometry)}`)
  return scroller
}
