import { auditPageUI as auditUI } from './uiAudit.mjs'

export function publicationFixtureOnly() {
  return {
    name: 'publication-fixture-only',
    configureServer(vite) {
      vite.middlewares.use('/api', (_request, response) => {
        response.statusCode = 502
        response.end('Publication walkthrough requires a mock API route')
      })
    },
  }
}

export async function isolatePublicationPage(page, base) {
  const target = new URL(base)
  if (!['127.0.0.1', 'localhost', '[::1]'].includes(target.hostname)) {
    throw new Error(`Publication walkthrough requires a loopback page: ${target.origin}`)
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

export async function createFixtureCoverPng(page) {
  const base64 = await page.evaluate(() => {
    const canvas = document.createElement('canvas')
    canvas.width = 1280
    canvas.height = 720
    const context = canvas.getContext('2d')
    const gradient = context.createLinearGradient(0, 0, canvas.width, canvas.height)
    gradient.addColorStop(0, '#274060')
    gradient.addColorStop(1, '#8bb2b2')
    context.fillStyle = gradient
    context.fillRect(0, 0, canvas.width, canvas.height)
    context.fillStyle = '#fde0ac'
    context.beginPath()
    context.arc(620, 355, 180, 0, 2 * Math.PI)
    context.fill()
    context.fillStyle = '#23405e'
    context.font = '48px sans-serif'
    context.fillText('Cover fixture', 455, 375)
    return canvas.toDataURL().split(',')[1]
  })
  return Buffer.from(base64, 'base64')
}
