<script setup>
import { defineAsyncComponent } from 'vue'
import { commonGalleryPath } from './common/routes.js'
import { legacyOperationURL, operationsBase, operationURL } from './proto/publishing-design/routes.js'

const Gallery = defineAsyncComponent(() => import('./common/Gallery.vue'))
const PublishingDesign = defineAsyncComponent(() => import('./proto/publishing-design/App.vue'))
const url = new URL(location.href)
const isGallery = url.pathname.replace(/\/$/, '') === commonGalleryPath
if (!isGallery) {
  const destination = legacyOperationURL(url)
  if (destination) {
    history.replaceState(null, '', destination)
  } else if (!url.pathname.startsWith(operationsBase)) {
    history.replaceState(null, '', operationURL('materials') + url.search + url.hash)
  }
}
</script>

<template>
  <Gallery v-if="isGallery" />
  <PublishingDesign v-else />
</template>
