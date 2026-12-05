<script setup>
import { onMounted, onBeforeUnmount, ref, watch } from 'vue'
import { miningPageForScene, sceneBookAddress } from './scene-books.js'

const props = defineProps({ book: Object, scene: String })
const emit = defineEmits(['navigate'])
const frame = ref(null)
const requestedScene = () => props.scene || props.book.scene
const entry = new URL(sceneBookAddress(props.book), location.origin)
entry.searchParams.set('scene', requestedScene())

let currentScene = requestedScene()
function syncSelection() {
  const scene = requestedScene()
  if (scene === currentScene) return
  currentScene = scene
  frame.value?.contentWindow.postMessage({ kind: 'mining-menu', scene, list: !props.scene }, location.origin)
}
watch(requestedScene, syncSelection)

function onScene(event) {
  if (event.origin !== location.origin || event.source !== frame.value?.contentWindow) return
  if (event.data?.kind !== 'mining-selected') return
  currentScene = event.data.scene
  emit('navigate', { book: miningPageForScene(currentScene), scene: currentScene })
}
function onLoad() {
  currentScene = entry.searchParams.get('scene')
  syncSelection()
}
onMounted(() => window.addEventListener('message', onScene))
onBeforeUnmount(() => window.removeEventListener('message', onScene))
</script>

<template>
  <iframe ref="frame" class="scene-book-frame" :src="entry.href" :title="book.label" @load="onLoad" />
</template>
