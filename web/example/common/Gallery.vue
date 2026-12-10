<script setup>
import { defineAsyncComponent, nextTick, onMounted, onUnmounted, ref, shallowRef } from 'vue'
import { commonGalleryPath } from './routes.js'

const scenes = [
  { key: 'foundations', label: '视觉基础', emitsNavigation: true, component: defineAsyncComponent(() => import('./FoundationsScene.vue')) },
  { key: 'management', label: '管理列表', emitsNavigation: true, component: defineAsyncComponent(() => import('./ManagementScene.vue')) },
  { key: 'detail', label: '详情页', emitsNavigation: true, component: defineAsyncComponent(() => import('./DetailScene.vue')) },
  { key: 'forms', label: '表单与选择器', component: defineAsyncComponent(() => import('./FormsScene.vue')) },
  { key: 'feedback', label: '反馈与进度', component: defineAsyncComponent(() => import('./FeedbackScene.vue')) },
]
const content = ref(null)
const active = shallowRef(scenes[0])
const detailId = ref()
let managementScroll = 0

function sceneHref(key, id) {
  const query = new URLSearchParams({ scene: key })
  if (key === 'detail' && id) query.set('id', id)
  return `${commonGalleryPath}/?${query}`
}

function readLocation() {
  if (content.value && active.value.key === 'management') managementScroll = content.value.scrollTop
  const query = new URLSearchParams(location.search)
  active.value = scenes.find(scene => scene.key === query.get('scene')) ?? scenes[0]
  detailId.value = query.get('id') ?? undefined
  nextTick(() => content.value?.scrollTo({ top: active.value.key === 'management' ? managementScroll : 0 }))
}

function navigate(key, id) {
  if (active.value.key === key && detailId.value === id) return
  history.pushState(null, '', sceneHref(key, id))
  readLocation()
}

function selectScene(event, key) {
  if (event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return
  event.preventDefault()
  navigate(key)
}

readLocation()
onMounted(() => {
  document.title = '公共组件画廊 · WT Media'
  window.addEventListener('popstate', readLocation)
})
onUnmounted(() => window.removeEventListener('popstate', readLocation))
</script>

<template>
  <div class="common-gallery">
    <header class="common-gallery__header">
      <div class="common-gallery__title">
        <h1>公共组件画廊</h1>
        <a href="/example/">返回原型工作台</a>
      </div>
      <nav class="common-gallery__nav" aria-label="画廊场景">
        <a
          v-for="scene in scenes"
          :key="scene.key"
          :href="sceneHref(scene.key)"
          :aria-current="active.key === scene.key ? 'page' : undefined"
          @click="selectScene($event, scene.key)"
        >{{ scene.label }}</a>
      </nav>
    </header>
    <main ref="content" class="common-gallery__content">
      <KeepAlive include="ManagementScene">
        <component
          :is="active.component"
          :key="active.key"
          v-bind="active.key === 'detail' ? { id: detailId } : {}"
          v-on="active.emitsNavigation ? { navigate } : {}"
        />
      </KeepAlive>
    </main>
  </div>
</template>

<style scoped>
.common-gallery {
  display: flex;
  flex-direction: column;
  height: 100%;
  background: var(--td-bg-color-page);
  color: var(--td-text-color-primary);
}

.common-gallery__header {
  flex-shrink: 0;
  padding: 16px clamp(16px, 3vw, 40px) 0;
  background: var(--td-bg-color-container);
  border-bottom: 1px solid var(--td-component-stroke);
}

.common-gallery__title {
  display: flex;
  flex-wrap: wrap;
  align-items: baseline;
  gap: 8px 24px;
}

.common-gallery__title h1 {
  margin: 0;
  font-size: var(--wt-font-size-title);
  font-weight: 500;
  line-height: var(--wt-line-height-title);
}

.common-gallery__title a {
  color: var(--td-brand-color);
  text-decoration: none;
}

.common-gallery__title a:hover {
  text-decoration: underline;
}

.common-gallery__nav {
  display: flex;
  flex-wrap: wrap;
  column-gap: 24px;
  margin-top: 8px;
}

.common-gallery__nav a {
  padding: 10px 0;
  border-bottom: 2px solid transparent;
  color: var(--td-text-color-secondary);
  text-decoration: none;
}

.common-gallery__nav a:hover,
.common-gallery__nav a[aria-current='page'] {
  color: var(--td-brand-color);
}

.common-gallery__nav a[aria-current='page'] {
  border-bottom-color: var(--td-brand-color);
}

.common-gallery__content {
  flex: 1;
  min-height: 0;
  overflow: auto;
  padding: 24px clamp(16px, 3vw, 40px);
}
</style>
