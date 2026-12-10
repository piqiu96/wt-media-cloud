import assert from 'node:assert/strict'
import { copyFile, mkdir, mkdtemp, readFile, readdir, rename, rm, writeFile } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'
import { chromium } from 'playwright'
import { createServer } from 'vite'
import { auditPageUI } from './lib/uiAudit.mjs'

const root = fileURLToPath(new URL('../', import.meta.url))
const evidence = await mkdtemp(join(tmpdir(), 'wt-interaction-walkthrough-'))
const server = await createServer({
  root,
  cacheDir: join(evidence, '.vite'),
  server: { host: '127.0.0.1', port: 18775, strictPort: false, open: false, hmr: false },
})

let browser
try {
  await server.listen()
  const base = new URL(server.resolvedUrls.local[0]).origin
  browser = await chromium.launch({
    channel: process.env.WT_MEDIA_BROWSER_CHANNEL || 'chrome',
    headless: true,
  })
  const page = await browser.newPage({ viewport: { width: 1440, height: 900 } })
  page.setDefaultTimeout(12_000)
  const pageErrors = []
  page.on('pageerror', (error) => pageErrors.push(error.message))

  const actor = { id: '9', role: 'operator', team_id: '5', status: 'enabled', username: 'operator', category_ids: ['3', '4'] }
  const categories = [
    { id: '3', name: '动作', type: 'game', enabled: true },
    { id: '4', name: '策略', type: 'game', enabled: true },
  ]
  const works = [
    {
      id: '9007199254740993', title: '三角洲行动 · 赛季实战高光', platform: 'bilibili',
      operator_id: '9', media_account_id: '21', account_name: '星河游戏社', category_id: '3',
      work_status: 'normal', published_at: '2026-12-08T01:00:00Z',
    },
    {
      id: '9007199254740994', title: '版本武器梯度榜实测', platform: 'bilibili',
      operator_id: '9', media_account_id: '22', account_name: '青松竞技场', category_id: '3',
      work_status: 'normal', published_at: '2026-12-08T02:00:00Z',
    },
  ]
  const templates = [
    {
      id: '52', scope: 'team', team_id: '5', owner_id: '0', category_id: '3', platform: 'bilibili',
      template_type: 'first_comment', title: 'B站动作配装首评', content: '完整配装清单已整理在评论区，欢迎三连交流！',
      enabled: true, revision: '7',
    },
    {
      id: '53', scope: 'personal', team_id: '5', owner_id: '9', category_id: '0', platform: '',
      template_type: 'first_comment', title: '全平台通用开黑互动', content: '有没有同区开黑的小伙伴？评论区举个手！',
      enabled: true, revision: '1',
    },
    {
      id: '54', scope: 'team', team_id: '5', owner_id: '0', category_id: '0', platform: '',
      template_type: 'reply', title: '快捷引导回复', content: '感谢支持，完整攻略已放在简介区。',
      enabled: true, revision: '2',
    },
  ]
  const comments = [
    {
      id: '99', work_id: works[0].id, work_title: works[0].title, platform: 'bilibili',
      media_account_id: '21', account_name: '星河游戏社', author_name: '观众小王',
      content: '请问这套配装配件代码是多少？', commented_at: '2026-12-08T03:15:00Z',
      reply_status: 'unreplied', is_pinned: false,
    },
  ]
  const tasks = [
    {
      id: '801', team_id: '5', operator_id: '9', platform: 'bilibili', name: 'B站动作类目首评与点赞',
      interval_seconds: 10, step_interval_seconds: 3, total_count: 2, completed_count: 1, failed_count: 0,
      status: 'awaiting_human', revision: 2, created_at: '2026-12-09T02:00:00Z', updated_at: '2026-12-09T02:05:00Z',
      items: [
        {
          id: '9001', item_order: 1, work_id: works[0].id, media_account_id: '21',
          step_interval_seconds: 3, status: 'completed', attempt_count: 1,
          actions: [{ step: 1, action: 'first_comment', params: { content: '完整配装清单已整理在评论区！' } }, { step: 2, action: 'like' }],
          step_results: [{ step: 1, status: 'completed' }, { step: 2, status: 'completed' }],
        },
        {
          id: '9002', item_order: 2, work_id: works[1].id, media_account_id: '22',
          step_interval_seconds: 3, status: 'awaiting_human', attempt_count: 1, human_scene_open: false,
          failure_message: '请在桌面端完成安全验证',
          actions: [{ step: 1, action: 'first_comment', params: { content: '新版本配装已更新，欢迎交流！' } }],
          step_results: [],
        },
      ],
    },
  ]
  let createdTaskPayload = null

  await page.route('**/api/v1/**', async (route) => {
    const req = route.request()
    const url = new URL(req.url())
    const path = url.pathname.slice('/api/v1'.length)
    const method = req.method()
    const send = (data) => route.fulfill({ json: { errcode: 0, message: 'success', data } })

    if (path === '/auth/me') return send(actor)
    if (path === '/categories') return send(categories)
    if (path === '/media-accounts') {
      return send({
        total: 2,
        items: [
          { id: '21', user_id: '9', team_id: '5', platform: 'bilibili', platform_name: '星河游戏社', enabled: true },
          { id: '22', user_id: '9', team_id: '5', platform: 'bilibili', platform_name: '青松竞技场', enabled: true },
        ],
      })
    }
    if (path === '/work') return send({ items: works, total: works.length })
    if (path.startsWith('/work/')) {
      const id = path.slice('/work/'.length)
      return send(works.find((w) => w.id === id) || works[0])
    }
    if (path === '/comment-template') {
      if (method === 'POST') {
        const body = req.postDataJSON()
        const created = { id: '55', team_id: '5', owner_id: '9', revision: '1', ...body }
        templates.unshift(created)
        return send(created)
      }
      return send({ items: templates, total: templates.length })
    }
    if (path === '/comment') return send({ items: comments, total: comments.length, page: 1, page_size: 10 })
    if (path === '/interaction-task') {
      if (method === 'POST') {
        createdTaskPayload = req.postDataJSON()
        const created = {
          id: '802', team_id: '5', operator_id: '9', platform: 'bilibili',
          name: createdTaskPayload.name, interval_seconds: createdTaskPayload.interval_seconds,
          step_interval_seconds: createdTaskPayload.step_interval_seconds ?? 3,
          total_count: createdTaskPayload.items.length, completed_count: 0, failed_count: 0,
          status: 'pending', revision: 1, created_at: '2026-12-10T03:00:00Z',
          items: createdTaskPayload.items.map((item, idx) => ({ id: String(9100 + idx), item_order: idx + 1, status: 'pending', ...item })),
        }
        tasks.unshift(created)
        return send(created)
      }
      return send({ items: tasks, total: tasks.length, page: 1, page_size: 10 })
    }
    if (path.startsWith('/interaction-task/')) {
      const id = path.split('/')[2]
      return send(tasks.find((t) => t.id === id) || tasks[0])
    }
    return send({ items: [], total: 0 })
  })

  const audit = (name) => auditPageUI(page, { name, screenshotDir: evidence })

  // 1. Standalone Comment Templates page + modal
  await page.goto(`${base}/comment-templates`)
  await page.getByRole('heading', { name: '评论模板', exact: true }).waitFor()
  await page.getByText('B站动作配装首评', { exact: true }).waitFor()
  await audit('interaction-comment-templates')

  await page.getByRole('button', { name: '新增模板', exact: true }).click()
  const tplModal = page.getByRole('dialog', { name: '新增评论模板' })
  await tplModal.waitFor()
  await audit('interaction-comment-template-editor')
  await tplModal.getByRole('button', { name: '取消', exact: true }).click()
  await tplModal.waitFor({ state: 'hidden' })

  // 2. Comments Management page (with work_id lock tag & soft-gray Reset)
  await page.goto(`${base}/comments?work_id=${works[0].id}`)
  await page.getByRole('heading', { name: '评论管理', exact: true }).waitFor()
  await page.getByText(`已锁定作品 ${works[0].id}`, { exact: true }).waitFor()
  await audit('interaction-comments-list')

  await page.getByRole('button', { name: '回复', exact: true }).click()
  const replyModal = page.getByRole('dialog', { name: '回复评论' })
  await replyModal.waitFor()
  await audit('interaction-comment-reply')
  await replyModal.getByRole('button', { name: '取消', exact: true }).click()
  await replyModal.waitFor({ state: 'hidden' })

  // 3. Interaction Task list + detail (Alert outside card + AuditStrip inside card)
  await page.goto(`${base}/interact`)
  await page.getByRole('heading', { name: '互动任务', exact: true }).waitFor()
  await page.getByText('B站动作类目首评与点赞', { exact: true }).waitFor()
  await audit('interaction-task-list')

  await page.getByRole('button', { name: '详情', exact: true }).click()
  await page.getByRole('heading', { name: '互动任务详情', exact: true }).waitFor()
  await page.getByText('等待人工处理，请在桌面端原窗口核对', { exact: true }).waitFor()
  // Verify alert is NOT inside any .detail-card
  const alertInCard = await page.locator('.detail-card .feedback-alert').count()
  assert.equal(alertInCard, 0, 'FeedbackAlert must not be rendered inside a detail card')
  await audit('interaction-task-detail')

  await page.getByRole('button', { name: '返回', exact: true }).click()
  await page.getByRole('heading', { name: '互动任务', exact: true }).waitFor()

  // 4. Standalone Full-Page Create Interaction Task + Layout B + Flow Drawer + Save Guide
  await page.getByRole('button', { name: '新增', exact: true }).click()
  await page.getByRole('heading', { name: '新增互动任务', exact: true }).waitFor()
  await page.getByRole('textbox', { name: '任务名称' }).fill('双作品互动流测试任务')
  await page.getByRole('button', { name: '+ 选择作品', exact: true }).click()
  const workPicker = page.getByRole('dialog', { name: '选择互动作品' })
  await workPicker.waitFor()
  await workPicker.locator('tbody label.t-checkbox').first().click()
  await workPicker.locator('tbody label.t-checkbox').nth(1).click()
  await workPicker.getByRole('button', { name: '应用', exact: true }).click()
  await workPicker.waitFor({ state: 'hidden' })

  // Batch add 1 more row -> 2 rows on work 1
  await page.getByRole('button', { name: '生成', exact: true }).click()
  await audit('interaction-task-create')

  // Open right-side Flow Drawer on row 1
  await page.locator('.composer-panel tbody tr').first().getByRole('button', { name: '编辑', exact: true }).click()
  const flowDrawer = page.getByRole('dialog', { name: /编辑互动流/ })
  await flowDrawer.waitFor()
  await flowDrawer.locator('textarea').fill('第一条实战首评文案')
  await audit('interaction-task-flow-drawer')
  await flowDrawer.getByRole('button', { name: '保存并下一条', exact: true }).click()
  // Now on row 2
  await flowDrawer.locator('textarea').fill('第二条补充互动文案')
  await flowDrawer.getByRole('button', { name: '保存', exact: true }).click()
  await flowDrawer.waitFor({ state: 'hidden' })

  // Fill work 2 row 1 so save succeeds
  await page.locator('.composer-work-item').nth(1).click()
  await page.locator('.composer-panel tbody tr').first().getByRole('button', { name: '编辑', exact: true }).click()
  await flowDrawer.waitFor()
  await flowDrawer.locator('textarea').fill('作品二首评文案')
  await flowDrawer.getByRole('button', { name: '保存', exact: true }).click()
  await flowDrawer.waitFor({ state: 'hidden' })

  await page.getByRole('button', { name: '保存', exact: true }).click()
  const saveGuide = page.getByRole('dialog', { name: '互动任务已保存' })
  await saveGuide.waitFor()
  assert.ok(createdTaskPayload, 'POST /interaction-task should be sent')
  assert.equal(createdTaskPayload.step_interval_seconds, 3)
  assert.equal(createdTaskPayload.items.length, 3)
  assert.equal(createdTaskPayload.items[0].actions[0].action, 'first_comment')
  assert.equal(createdTaskPayload.items[1].actions[0].action, 'supplement_comment')
  await audit('interaction-task-save-guide')
  await saveGuide.getByRole('button', { name: '返回列表', exact: true }).click()
  await saveGuide.waitFor({ state: 'hidden' })
  await page.getByRole('heading', { name: '互动任务', exact: true }).waitFor()

  assert.deepEqual(pageErrors, [], `Unexpected page errors: ${pageErrors.join('; ')}`)

  // Copy screenshots to /tmp/wt-walkthrough and refresh index.md
  const destination = '/tmp/wt-walkthrough'
  const screenshots = (await readdir(evidence)).filter((name) => /^interaction-.+\.png$/.test(name)).sort()
  await mkdir(destination, { recursive: true })
  for (const name of screenshots) await copyFile(join(evidence, name), join(destination, name))
  const indexPath = join(destination, 'index.md')
  const previous = await readFile(indexPath, 'utf8').catch(() => '# 受控走查截图\n')
  const date = new Intl.DateTimeFormat('sv-SE', { timeZone: 'Asia/Shanghai' }).format()
  const section = [
    '## 互动管理', '',
    `${date} 第 3 批走查通过。使用 Mock API，含 ${screenshots.length} 张截图。`, '',
    ...screenshots.map((name) => `- [${name.slice(0, -4)}](${join(destination, name)})`), '', '',
  ].join('\n')
  const interactionSection = /^## 互动管理[ \t]*\n[\s\S]*?(?=^## |(?![\s\S]))/m
  const updated = interactionSection.test(previous)
    ? previous.replace(interactionSection, () => section)
    : `${previous.trimEnd()}\n\n${section}`
  const tmpIndex = join(destination, `.interaction-index-${process.pid}.md`)
  await writeFile(tmpIndex, updated)
  await rename(tmpIndex, indexPath)
  console.log(`Interaction walkthrough passed: ${screenshots.length} screenshots refreshed in ${destination}`)
} finally {
  await browser?.close()
  await server.close()
  await rm(evidence, { recursive: true, force: true })
}
