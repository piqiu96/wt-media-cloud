<script setup>
import { onMounted, onUnmounted, ref, watch } from 'vue'
import { ImageIcon } from 'tdesign-icons-vue-next'
import { createFilesClient } from '../../api/files.js'

const props = defineProps({ id: [Number, String], asset: Boolean, sha256: String, preferredSrc: String, retryKey: String, loadThumbnail: Function })
const client = createFilesClient()
const frame = ref(null), url = ref(''), visible = ref(false)
const preferredFailed = ref(false), retry = ref(0)
watch(() => props.preferredSrc, () => { preferredFailed.value = false }, { flush: 'sync' })
let observer, activeRequest
function revoke() {
  if (url.value) URL.revokeObjectURL(url.value)
  url.value = ''
}
// 临时读授权更新后只重试未加载的缩略图，避免轮询重复下载已展示的图片。
watch(() => props.retryKey, () => {
  if (!activeRequest && !url.value && (!props.preferredSrc || preferredFailed.value)) retry.value++
})
watch(() => [props.id, props.asset, visible.value, props.sha256, props.preferredSrc, preferredFailed.value, retry.value], async ([id, asset, shown, , preferred, failed], _, onCleanup) => {
  revoke()
  if (!shown || !id || (preferred && !failed)) return
  const request = new AbortController(), grant = props.retryKey
  activeRequest = request
  onCleanup(() => {
    if (activeRequest === request) activeRequest = undefined
    request.abort()
  })
  try {
    const read = props.loadThumbnail || client.readThumbnail
    const data = await read(id, { asset, signal: request.signal })
    if (!request.signal.aborted && data) url.value = URL.createObjectURL(new Blob([data], { type: 'image/webp' }))
  } catch {
    // A thumbnail can be absent until the background job has generated it.
  } finally {
    if (activeRequest === request) {
      activeRequest = undefined
      if (!url.value && props.retryKey !== grant) retry.value++
    }
  }
})
onMounted(() => {
  if (typeof IntersectionObserver === 'undefined') {
    visible.value = true
    return
  }
  observer = new IntersectionObserver(entries => {
    if (!entries.some(entry => entry.isIntersecting)) return
    visible.value = true
    observer.disconnect()
  })
  observer.observe(frame.value)
})
onUnmounted(() => { observer?.disconnect(); revoke() })
</script>

<template>
  <span ref="frame" class="file-thumbnail" aria-hidden="true">
    <img v-if="visible && preferredSrc && !preferredFailed" :src="preferredSrc" alt="" referrerpolicy="no-referrer" @error="preferredFailed = true" />
    <img v-else-if="url" :src="url" alt="" @error="revoke" />
    <ImageIcon v-else />
  </span>
</template>

<style scoped>
.file-thumbnail{display:inline-grid;place-items:center;flex:none;width:44px;height:34px;overflow:hidden;border-radius:var(--wt-radius-sm);background:var(--wt-bg-page);color:var(--wt-text-tertiary)}
.file-thumbnail img{width:100%;height:100%;object-fit:contain;display:block}
</style>
