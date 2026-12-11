<script setup>
import { computed, ref, watch } from 'vue'
import { ImageIcon } from 'tdesign-icons-vue-next'

const props = defineProps({
  src: String,
  thumbnailUrl: String,
  publicUrl: String,
  preferredSrc: String,
})

const candidates = computed(() => {
  const seen = new Set()
  const out = []
  for (const raw of [props.preferredSrc, props.thumbnailUrl, props.src, props.publicUrl]) {
    if (typeof raw !== 'string') continue
    const trimmed = raw.trim()
    if (!trimmed || seen.has(trimmed)) continue
    seen.add(trimmed)
    out.push(trimmed)
  }
  return out
})

const index = ref(0)
watch(candidates, () => { index.value = 0 })

const displaySrc = computed(() => candidates.value[index.value] || '')
function onError() {
  index.value += 1
}
</script>

<template>
  <span class="file-thumbnail" aria-hidden="true">
    <img
      v-if="displaySrc"
      :src="displaySrc"
      alt=""
      loading="lazy"
      decoding="async"
      referrerpolicy="no-referrer"
      @error="onError"
    />
    <ImageIcon v-else />
  </span>
</template>

<style scoped>
.file-thumbnail{display:inline-grid;place-items:center;flex:none;width:44px;height:34px;overflow:hidden;border-radius:var(--wt-radius-sm);background:var(--wt-bg-page);color:var(--wt-text-tertiary)}
.file-thumbnail img{width:100%;height:100%;object-fit:contain;display:block}
</style>
