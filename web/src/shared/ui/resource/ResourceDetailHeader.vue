<script setup>
import ResourceId from './ResourceId.vue'

defineProps({
  title: { type: String, required: true },
  metadata: { type: Array, default: () => [] },
})
</script>

<template>
  <header class="resource-detail-header">
    <div class="resource-detail-header__identity">
      <h1>{{ title }}</h1>
      <slot name="status" />
    </div>
    <dl v-if="metadata.length" class="resource-detail-header__metadata">
      <div v-for="(item, index) in metadata" :key="index" class="resource-detail-header__fact">
        <span v-if="index" aria-hidden="true">·</span>
        <dt class="resource-detail-header__label">{{ item.label }}</dt>
        <dd>
          <ResourceId v-if="item.copyable" :value="item.value" :label="item.label" />
          <template v-else>{{ item.value }}</template>
        </dd>
      </div>
    </dl>
  </header>
</template>

<style scoped>
.resource-detail-header { min-width: 0; }
.resource-detail-header__identity { display: flex; flex-wrap: wrap; align-items: center; gap: 8px 12px; }
.resource-detail-header h1 { margin: 0; min-width: 0; overflow-wrap: anywhere; color: var(--wt-text-primary); font-size: 22px; font-weight: 600; line-height: 32px; }
.resource-detail-header__metadata { display: flex; flex-wrap: wrap; gap: 4px 12px; margin: 8px 0 0; color: var(--wt-color-resource-metadata); font-size: var(--wt-font-size-table, 13px); line-height: var(--wt-line-height-table, 22px); }
.resource-detail-header__fact { display: flex; align-items: baseline; gap: 6px; min-width: 0; }
.resource-detail-header__label { flex: none; }
.resource-detail-header__fact dd { margin: 0; min-width: 0; overflow-wrap: anywhere; }
</style>
