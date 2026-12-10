<script setup>
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import { BrowseIcon } from 'tdesign-icons-vue-next'
import './resource-name-link.css'

const props = defineProps({
  behavior: { type: String, default: 'navigate', validator: value => ['navigate', 'preview'].includes(value) },
  as: [String, Object],
  href: String,
  title: String,
})
const preview = computed(() => props.behavior === 'preview')
const tag = computed(() => props.as === 'router-link' ? RouterLink : (props.as || (!preview.value && props.href ? 'a' : 'button')))
</script>
<template>
  <component :is="tag" v-bind="tag === 'a' ? { href } : tag === 'button' ? { type: 'button' } : {}"
    class="resource-name-link" :class="{ 'resource-name-link--preview': preview }"
    :title="title" :aria-haspopup="preview ? 'dialog' : undefined">
    <template v-if="preview"><span class="resource-name-link__label"><slot /></span><BrowseIcon aria-hidden="true" /></template>
    <slot v-else />
  </component>
</template>
