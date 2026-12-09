import { Comment, createSSRApp, h } from 'vue'
import { renderToString } from 'vue/server-renderer'
import { describe, expect, it, vi } from 'vitest'
import ResourceDetailPage from './ResourceDetailPage.vue'
import ResourceEmptyState from './ResourceEmptyState.vue'
import ResourceForm from './ResourceForm.vue'
import ResourceNameLink from './ResourceNameLink.vue'
import ResourceOverlay from './ResourceOverlay.vue'
import ResourceSection from './ResourceSection.vue'
import ResourceWizardSteps from './ResourceWizardSteps.vue'

vi.mock('tdesign-vue-next', async importOriginal => {
  const components = await importOriginal()
  const { h } = await import('vue')
  // TDesign 的 Teleport 目标在挂载时才解析。SSR 这里只验证壳转发给弹层的实际槽内容。
  const overlayHost = (props, { slots }) => h('div', [
    props.header,
    slots.default?.(),
    props.footer ? slots.footer?.() : null,
  ])
  overlayHost.props = ['header', 'footer']
  return { ...components, Dialog: overlayHost, Drawer: overlayHost }
})

const components = import.meta.glob('./Resource*.vue', { import: 'default' })
const load = name => components[`./${name}.vue`]?.()

async function render(Component, props = {}, slots = {}) {
  expect(Component).toBeDefined()
  const context = {}
  const html = await renderToString(createSSRApp({ render: () => h(Component, props, slots) }), context)
  return html + Object.values(context.teleports || {}).join('')
}

function expectOrder(html, ...texts) {
  let offset = 0
  for (const text of texts) {
    const index = html.indexOf(text, offset)
    expect(index, `Expected ${text} after offset ${offset}`).toBeGreaterThanOrEqual(offset)
    offset = index + text.length
  }
}

describe('resource shell slots', () => {
  it('places the page-level alert between header actions and page content', async () => {
    const html = await render(await load('ResourcePageLayout'), { title: '作品管理' }, {
      actions: () => h('button', '新增作品'),
      alert: () => h('div', '同步暂停'),
      default: () => h('div', '作品列表'),
    })
    expectOrder(html, '>作品管理</h1>', '新增作品', '同步暂停', '作品列表')
  })

  it('lets a custom detail heading replace the old heading without losing the footer', async () => {
    const html = await render(ResourceDetailPage, { title: '作品详情' }, {
      heading: () => h('h1', '作品名称'),
      alert: () => h('div', '详情提醒'),
      default: () => h('div', '作品数据'),
      footer: () => h('button', '编辑作品'),
    })
    expectOrder(html, '<h1>作品名称</h1>', '详情提醒', '作品数据', '>返回<', '编辑作品')
    expect(html).not.toContain('>作品详情</h1>')
  })

  it.each(['dialog', 'drawer'])('renders one top alert before the %s body', async kind => {
    const html = await render(ResourceOverlay, { kind, visible: true, title: '编辑作品' }, {
      alert: () => h('div', '表单提醒'),
      default: () => h('div', '表单字段'),
      footer: () => h('button', '保存作品'),
    })
    expectOrder(html, '表单提醒', '表单字段', '保存作品')
    expect(html.match(/表单提醒/g)).toHaveLength(1)
  })

  it.each([
    ['list page', () => load('ResourcePageLayout'), {}],
    ['detail page', () => ResourceDetailPage, {}],
    ['dialog', () => ResourceOverlay, { visible: true }],
    ['drawer', () => ResourceOverlay, { visible: true, kind: 'drawer' }],
  ])('adds no wrapper for a conditional alert that renders nothing in a %s', async (_name, component, props) => {
    const html = await render(await component(), { title: '作品', ...props }, {
      alert: () => h(Comment),
      default: () => h('div', '作品数据'),
    })
    expect(html).toContain('作品数据')
    expect(html).not.toMatch(/class="[^"]+__alert"/)
  })

  it('puts optional form actions after the fields in a dedicated action area', async () => {
    const html = await render(ResourceForm, {}, {
      default: () => h('div', '表单字段'),
      actions: () => h('button', '取消修改'),
    })
    expectOrder(html, '表单字段', 'class="resource-form-actions"', '取消修改')
  })

  it.each(['form', 'detail'])('keeps %s section actions outside the heading and drops the retired title slot', async variant => {
    const html = await render(ResourceSection, { title: '发布进度', variant }, {
      'title-extra': () => h('span', '发布中'),
      actions: () => h('button', '刷新'),
      default: () => h('div', '批次状态'),
    })
    expectOrder(html, '<h3', '>发布进度', '</h3>', '刷新', '批次状态')
    expect(html).not.toContain('发布中')
  })
})

describe('resource wizard steps', () => {
  const steps = [{ title: '基础信息' }, { title: '发布时间' }, { title: '确认配置' }]

  it('provides a card with a current step, a completed step action and a compact progress bar', async () => {
    const html = await render(ResourceWizardSteps, { steps, current: 1 })
    expect(html).toContain('resource-card')
    expect(html).toMatch(/<button\b[^>]*>[\s\S]*?基础信息[\s\S]*?<\/button>/)
    expect(html).toMatch(/aria-current="step"[^>]*>发布时间/)
    expect(html.match(/<button\b/g)).toHaveLength(1)
    expect(html).toMatch(/role="progressbar"[^>]*aria-valuemax="3"[^>]*aria-valuenow="2"/)
  })

  it.each([[false, 0], ['all', 2]])('respects the %s jump mode', async (allowStepJump, count) => {
    const html = await render(ResourceWizardSteps, { steps, current: 1, allowStepJump })
    expect(html.match(/<button\b/g) || []).toHaveLength(count)
  })
})

describe('repeatable form primitives', () => {
  it('renders the repeatable child fields and their add action with an accessible collapse control', async () => {
    const html = await render(await load('ResourceRepeaterCard'), {
      title: '规则 A', summary: '2 个条件', collapsible: true, onRemove: () => {},
    }, { default: () => h('div', '子项字段'), actions: () => h('button', '添加条件') })
    expectOrder(html, '规则 A', '收起', '删除', '子项字段', '添加条件')
    expect(html).toContain('aria-expanded="true"')
    const contentId = html.match(/aria-controls="([^"]+)"/)?.[1]
    expect(contentId).toBeTruthy()
    expect(html).toContain(`id="${contentId}"`)
  })
})

describe('resource empty states', () => {
  it.each([
    ['empty', '暂无记录', null],
    ['filtered-empty', '没有符合筛选条件的记录', '重置筛选'],
    ['error', '加载失败', '重试'],
    ['forbidden', '无权查看', null],
  ])('provides the default guidance for %s', async (variant, title, action) => {
    const html = await render(ResourceEmptyState, { variant })
    expect(html).toContain(`>${title}</h3>`)
    expect(html.match(/<button\b/g) || []).toHaveLength(action ? 1 : 0)
    if (action) expect(html).toContain(`>${action}<`)
  })

  it('preserves a custom title, description and explicit legacy button slot', async () => {
    const html = await render(ResourceEmptyState, { title: '素材尚未入库', description: '选择一个文件' }, {
      default: () => h('button', '导入素材'),
    })
    expectOrder(html, '素材尚未入库', '选择一个文件', '导入素材')
  })

  it('suppresses even explicitly supplied actions in the forbidden state', async () => {
    const html = await render(ResourceEmptyState, { variant: 'forbidden' }, { default: () => h('button', '重试') })
    expect(html).not.toContain('<button')
  })
})

describe('resource name link semantics', () => {
  it('supports real links while keeping the legacy button entry without an href', async () => {
    const anchor = await render(ResourceNameLink, { as: 'a', href: '/works/7' }, { default: () => '作品 7' })
    expect(anchor).toMatch(/<a\b[^>]*href="\/works\/7"/)
    expect(anchor).not.toContain('<svg')
    const button = await render(ResourceNameLink, {}, { default: () => '作品 7' })
    expect(button).toMatch(/<button\b[^>]*type="button"/)
  })

  it('marks an inline preview as a dialog trigger and preserves its tooltip text', async () => {
    const html = await render(ResourceNameLink, { behavior: 'preview', title: '原地预览作品' }, { default: () => '作品 7' })
    expect(html).toMatch(/<button\b[^>]*aria-haspopup="dialog"/)
    expect(html).toContain('title="原地预览作品"')
    expect(html).toContain('<svg')
  })
})
