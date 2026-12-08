import assert from 'node:assert/strict'
import { mkdtemp, rm } from 'node:fs/promises'
import { createServer as createHttpServer } from 'node:http'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'
import { chromium } from 'playwright'
import { createServer } from 'vite'

const root = fileURLToPath(new URL('../../../', import.meta.url))
const entry = 'virtual:comments-browser'
const setupSource = `
  import { createApp, h } from 'vue'
  import { createRouter, createWebHistory, RouterView } from 'vue-router'
  import TDesign from 'tdesign-vue-next'
  import 'tdesign-vue-next/es/style/index.css'
  import '/src/shared/styles/layout.css'
  import '/src/styles/design-token.css'
  import '/src/shared/styles/resource-module.css'
  import '/src/shared/styles/resource-surfaces.css'
  import CommentsPage from '/src/modules/interaction/CommentsPage.vue'
  const router = createRouter({ history: createWebHistory(), routes: [
    { path: '/comments', component: CommentsPage },
    { path: '/work', name: 'Work', component: { render: () => h('p', '作品详情') } },
  ] })
  createApp({ render: () => h(RouterView) }).use(TDesign).use(router).mount('#app')
`
const comment = {
  id: '99', work_id: '9007199254740993', work_title: '攻略视频', platform: 'bilibili', media_account_id: '21',
  account_name: '游戏账号', author_name: '观众', content: '请问游戏叫什么？', commented_at: '2026-12-08T01:32:00Z', reply_status: 'unreplied', is_pinned: false,
}
const publicTemplate = {
  id: '52', scope: 'team', team_id: '5', owner_id: '0', title: '攻略模板', content: '攻略在视频简介。',
  category_id: '0', template_type: 'reply', enabled: true, revision: '7',
}

async function fixture(t, role) {
  const cacheDir = await mkdtemp(join(tmpdir(), 'wt-comments-vite-'))
  const vite = await createServer({
    root,
    cacheDir,
    server: { middlewareMode: true, hmr: false },
    plugins: [{
      name: 'comments-browser',
      resolveId(id) { if (id === entry) return `\0${id}` },
      load(id) { if (id === `\0${entry}`) return setupSource },
      configureServer(vite) {
        vite.middlewares.use(async (req, res, next) => {
          const path = new URL(req.url, 'http://localhost').pathname
          if (path !== '/comments' && path !== '/work') return next()
          res.setHeader('Content-Type', 'text/html')
          res.end(await vite.transformIndexHtml(path, `<div id="app"></div><script type="module" src="/@id/__x00__${entry}"></script>`))
        })
      },
    }],
  })
  const server = createHttpServer(vite.middlewares)
  t.after(async () => {
    server.close()
    await vite.close()
    await rm(cacheDir, { force: true, recursive: true })
  })
  await new Promise((resolve) => server.listen(0, '127.0.0.1', resolve))
  const browser = await chromium.launch({ executablePath: process.env.WT_COMMENTS_CHROMIUM })
  t.after(() => browser.close())
  const page = await browser.newPage({ viewport: { width: 1440, height: 900 } })
  page.setDefaultTimeout(6000)
  const errors = []
  page.on('pageerror', (error) => errors.push(error.message))
  const calls = []
  let templates = [publicTemplate]
  let batchAttempts = 0
  let finishFirstBatch
  const firstBatch = new Promise((resolve) => { finishFirstBatch = resolve })
  await page.route('**/api/v1/**', async (route) => {
    const request = route.request()
    const url = new URL(request.url())
    const path = url.pathname.slice('/api/v1'.length)
    const method = request.method()
    const body = request.postDataJSON()
    calls.push({ path, method, body, query: Object.fromEntries(url.searchParams) })
    const success = (data) => route.fulfill({ json: { errcode: 0, data } })
    if (path === '/auth/me') return success({ id: '9', role, team_id: role === 'admin' ? null : '5', category_ids: ['3'] })
    if (path === '/media-accounts') return success({ total: 2, items: [
      { id: '21', platform: 'bilibili', user_id: '9', platform_name: '游戏账号' },
      { id: '22', platform: 'bilibili', user_id: '11', platform_name: '团队账号' },
    ] })
    if (path === '/categories') return success([{ id: '3', name: '游戏测试类目' }])
    if (path === '/operation-teams') return success([{ id: '5', name: '游戏团队' }])
    if (path === '/comment') return success({ items: [comment, { ...comment, id: '100', content: '团队成员的评论', media_account_id: '22' }], total: 2 })
    if (path === '/comment/sync') return success({ queued_count: 1 })
    if (path === '/comment/99/ai-draft') return success({ content: 'AI 草稿正文' })
    if (path === '/comment/batch-action') {
      if (++batchAttempts === 1) {
        await firstBatch
        return route.fulfill({ status: 503, json: { errcode: 1, message: '队列暂不可用' } })
      }
      return success({ task_ids: ['101'] })
    }
    if (path === '/comment-template' && method === 'GET') return success({ items: templates, total: templates.length })
    if (path === '/comment-template' && method === 'POST') {
      const created = { ...body, id: '54', owner_id: '0', revision: '1' }
      templates = [...templates, created]
      return success(created)
    }
    if (path === '/comment-template/52/copy-to-personal') {
      const copied = { ...publicTemplate, id: '53', scope: 'personal', owner_id: '9', revision: '1' }
      templates = [...templates, copied]
      return success(copied)
    }
    if (path === '/comment-template/53' && method === 'PUT') {
      const updated = { ...templates.find((item) => item.id === '53'), ...body, revision: String(Number(body.revision) + 1) }
      templates = templates.map((item) => item.id === '53' ? updated : item)
      return success(updated)
    }
    if (path === '/comment-template/53' && method === 'DELETE') {
      templates = templates.filter((item) => item.id !== '53')
      return success({ deleted: true })
    }
    throw new Error(`Unexpected API request ${method} ${path}`)
  })
  await page.goto(`http://127.0.0.1:${server.address().port}/comments?work_id=${comment.work_id}`)
  await page.getByText(comment.content, { exact: true }).waitFor()
  return { page, calls, errors, finishFirstBatch }
}

test('keeps a work filter, gates account actions, and retries an editable reply with the same request key', async (t) => {
  const { page, calls, errors, finishFirstBatch } = await fixture(t, 'senior_operator')
  const owned = page.getByRole('row').filter({ hasText: comment.content })
  const teammate = page.getByRole('row').filter({ hasText: '团队成员的评论' })
  await page.getByRole('button', { name: '拉取评论', exact: true }).click()
  assert.deepEqual(calls.find(({ path }) => path === '/comment/sync')?.body, { work_id: comment.work_id })
  await page.getByRole('button', { name: '重置', exact: true }).click()
  assert.ok(calls.filter(({ path }) => path === '/comment').every(({ query }) => query.work_id === comment.work_id))
  assert.equal(await teammate.getByRole('button', { name: '回复' }).isDisabled(), true)
  assert.equal(await teammate.getByRole('checkbox').isDisabled(), true)
  assert.match(await owned.getByRole('link', { name: '攻略视频' }).getAttribute('href'), /\/work\?work_id=9007199254740993$/)
  await page.getByRole('button', { name: '高级筛选' }).click()
  await page.getByLabel('置顶状态').click()
  await page.getByText('未置顶', { exact: true }).click()
  await page.getByRole('button', { name: '查询', exact: true }).click()
  assert.equal(calls.filter(({ path }) => path === '/comment').at(-1).query.is_pinned, 'false')
  await owned.locator('label.t-checkbox').click()
  await page.getByRole('button', { name: '批量回复' }).click()
  const dialog = page.getByRole('dialog', { name: '回复评论' })
  await dialog.getByRole('button', { name: '保存' }).click()
  await dialog.getByText('请输入回复内容').waitFor()
  await dialog.getByRole('textbox', { name: '回复内容' }).fill('人工回复')
  await dialog.getByRole('button', { name: '生成 AI 草稿' }).click()
  await dialog.getByText('AI 草稿正文').waitFor()
  assert.equal(await dialog.getByRole('textbox', { name: '回复内容' }).inputValue(), '人工回复')
  await dialog.getByRole('button', { name: '选用评论模板' }).click()
  const picker = page.getByRole('dialog', { name: '选用评论模板' })
  await picker.getByRole('button', { name: '插入' }).click()
  assert.equal(await dialog.getByRole('textbox', { name: '回复内容' }).inputValue(), '人工回复\n攻略在视频简介。')
  await dialog.getByText('同时置顶', { exact: true }).click()
  await dialog.getByRole('button', { name: '保存' }).click()
  await page.keyboard.press('Escape')
  assert.equal(await dialog.isVisible(), true)
  finishFirstBatch()
  await dialog.getByText('队列暂不可用').waitFor()
  assert.equal(await dialog.getByRole('textbox', { name: '回复内容' }).inputValue(), '人工回复\n攻略在视频简介。')
  await dialog.getByRole('button', { name: '保存' }).click()
  await dialog.waitFor({ state: 'hidden' })
  const attempts = calls.filter(({ path }) => path === '/comment/batch-action')
  assert.equal(attempts.length, 2)
  assert.deepEqual(attempts[1].body, attempts[0].body)
  const { request_key: key, ...reply } = attempts[0].body
  assert.ok(key)
  assert.deepEqual(reply, { comment_ids: ['99'], action: 'reply', content: '人工回复\n攻略在视频简介。', pin_reply: true })
  assert.equal(await owned.getByText('未回复').isVisible(), true)
  await owned.getByRole('button', { name: '删除' }).click()
  const deletion = page.getByRole('dialog', { name: '删除', exact: true })
  await deletion.getByText(/平台删除后无法恢复/).waitFor()
  await deletion.getByRole('button', { name: '删除', exact: true }).click()
  await deletion.waitFor({ state: 'hidden' })
  assert.equal(calls.filter(({ path }) => path === '/comment/batch-action').at(-1).body.action, 'delete')
  assert.deepEqual(errors, [])
})

test('operators copy a public template and manage only their private copy', async (t) => {
  const { page, calls, errors } = await fixture(t, 'operator')
  await page.getByRole('button', { name: '评论模板', exact: true }).click()
  const drawer = page.getByRole('dialog', { name: '评论模板', exact: true })
  const teamRow = drawer.getByRole('row').filter({ has: page.getByText('攻略模板', { exact: true }) })
  await teamRow.getByRole('button', { name: '复制' }).waitFor()
  assert.equal(await teamRow.getByRole('button', { name: '编辑' }).count(), 0)
  await teamRow.getByRole('button', { name: '复制' }).click()
  const personalRow = drawer.getByRole('row').filter({ has: page.getByRole('cell', { name: '我的', exact: true }) })
  await personalRow.getByRole('button', { name: '编辑' }).click()
  const editor = page.getByRole('dialog', { name: '编辑评论模板' })
  await editor.getByRole('textbox', { name: '模板标题' }).fill('我的新攻略模板')
  await editor.getByRole('button', { name: '保存' }).click()
  await drawer.getByText('我的新攻略模板').waitFor()
  const update = calls.find(({ path, method }) => path === '/comment-template/53' && method === 'PUT')
  assert.equal(update.body.revision, '1')
  assert.equal(update.body.scope, 'personal')
  await personalRow.getByRole('button', { name: '停用' }).click()
  const disable = page.getByRole('dialog', { name: '停用模板' })
  await disable.getByRole('button', { name: '停用', exact: true }).click()
  await personalRow.getByText('已停用', { exact: true }).waitFor()
  const toggled = calls.filter(({ path, method }) => path === '/comment-template/53' && method === 'PUT').at(-1)
  assert.deepEqual(toggled.body, { enabled: false, revision: '2' })
  await personalRow.getByRole('button', { name: '删除' }).click()
  const deletion = page.getByRole('dialog', { name: '删除模板', exact: true })
  await deletion.getByRole('button', { name: '删除', exact: true }).click()
  await personalRow.waitFor({ state: 'hidden' })
  assert.deepEqual(calls.find(({ method }) => method === 'DELETE').query, { revision: '3' })
  assert.deepEqual(errors, [])
})


test('admins can create a public template for a chosen team and have no comment execution controls', async (t) => {
  const { page, calls, errors } = await fixture(t, 'admin')
  assert.equal(await page.getByRole('button', { name: '拉取评论' }).count(), 0)
  assert.equal(await page.getByRole('button', { name: '回复', exact: true }).count(), 0)
  await page.getByRole('button', { name: '评论模板', exact: true }).click()
  const drawer = page.getByRole('dialog', { name: '评论模板', exact: true })
  await drawer.getByRole('button', { name: '新增' }).click()
  const editor = page.getByRole('dialog', { name: '新增评论模板' })
  await editor.getByRole('textbox', { name: '模板标题' }).fill('团队新模板')
  await editor.getByRole('textbox', { name: '话术正文' }).fill('团队模板正文')
  await editor.getByRole('button', { name: '保存' }).click()
  await editor.getByText('请选择运营团队').waitFor()
  await editor.getByLabel('运营团队', { exact: true }).click()
  await page.getByText('游戏团队', { exact: true }).last().click()
  await editor.getByRole('button', { name: '保存' }).click()
  await drawer.getByText('团队新模板').waitFor()
  const created = calls.find(({ path, method }) => path === '/comment-template' && method === 'POST')
  assert.deepEqual(created.body, { scope: 'team', category_id: '0', template_type: 'reply', title: '团队新模板', content: '团队模板正文', enabled: true, team_id: '5' })
  assert.deepEqual(errors, [])
})
