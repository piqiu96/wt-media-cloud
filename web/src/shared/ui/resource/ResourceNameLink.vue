<script setup>
import { computed } from 'vue'
import { BrowseIcon } from 'tdesign-icons-vue-next'
import './resource-name-link.css'

const props = defineProps({
  behavior: { type: String, default: 'navigate', validator: value => ['navigate', 'preview'].includes(value) },
  as: String,
  href: String,
  title: String,
})
const preview = computed(() => props.behavior === 'preview')
const tag = computed(() => props.as || (!preview.value && props.href ? 'a' : 'button'))
</script>
<template>
  <component :is="tag" class="resource-name-link" :class="{ 'resource-name-link--preview': preview }"
    :href="tag === 'a' ? href : undefined" :type="tag === 'button' ? 'button' : undefined"
    :title="title" :aria-haspopup="preview ? 'dialog' : undefined">
    <template v-if="preview"><span class="resource-name-link__label"><slot /></span><BrowseIcon aria-hidden="true" /></template>
    <slot v-else />
  </component>
</template>
