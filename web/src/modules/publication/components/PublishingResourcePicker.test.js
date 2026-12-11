import { createSSRApp, defineComponent, h } from 'vue'
import { renderToString } from 'vue/server-renderer'
import { expect, it, vi } from 'vitest'
import PublishingResourcePicker from './PublishingResourcePicker.vue'

vi.mock('../../../shared/ui/resource/ResourceOverlay.vue', () => ({
  default: defineComponent({ setup: (_, { slots }) => () => h('div', slots.default?.()) }),
}))
vi.mock('../../../shared/ui/resource/FileThumbnail.vue', () => ({
  default: defineComponent({
    props: ['src', 'thumbnailUrl'],
    setup: (props) => () => h('img', { src: props.thumbnailUrl || props.src || '/image-preview' }),
  }),
}))

function renderPicker(rows) {
  const component = {
    ...PublishingResourcePicker,
    setup(props, context) {
      const state = PublishingResourcePicker.setup(props, context)
      state.rows.value = rows
      return state
    },
  }
  return renderToString(createSSRApp(component, { visible: true, kind: 'image', category: '1' }))
}

it('renders a disabled card for a deleting image without loading its preview', async () => {
  const html = await renderPicker([{ id: '1', name: '归档封面', deleted_at: '2026-11-19T03:00:00Z' }])
  expect(html).toContain('文件正在删除')
  expect(html).toMatch(/class="publication-image-option" disabled/)
  expect(html).not.toContain('/image-preview')
})

it('shows the image grid with preview, dimensions and category', async () => {
  const html = await renderPicker([{ id: '1', name: '发布封面', width: 1280, height: 720, category_ids: [] }])
  expect(html).toContain('publication-image-grid')
  expect(html).toContain('/image-preview')
  expect(html).toContain('1280 × 720 · 通用')
})
