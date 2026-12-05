<script setup>
import PublishingDesign from './proto/publishing-design/App.vue'
import { legacyOperationURL, operationsBase, operationURL } from './proto/publishing-design/routes.js'

const url = new URL(location.href)
const destination = legacyOperationURL(url)
if (destination) {
  history.replaceState(null, '', destination)
} else if (!url.pathname.startsWith(operationsBase)) {
  history.replaceState(null, '', operationURL('materials') + url.search + url.hash)
}
</script>

<template>
  <PublishingDesign />
</template>
