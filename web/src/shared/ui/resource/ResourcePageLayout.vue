<script setup>
import ResourcePageHeader from './ResourcePageHeader.vue'

defineProps({ title: { type: String, required: true } })
</script>

<template>
  <section class="wt-resource-page resource-page-layout" :aria-label="title">
    <ResourcePageHeader :title="title">
      <template v-if="$slots.actions" #actions><slot name="actions" /></template>
    </ResourcePageHeader>
    <div class="resource-page-layout__content">
      <slot name="alert" />
      <slot />
    </div>
  </section>
</template>

<style scoped>
.resource-page-layout { min-width: 0; }
.resource-page-layout__content { display: flex; flex-direction: column; gap: var(--wt-space-block, 16px); min-width: 0; }
</style>
