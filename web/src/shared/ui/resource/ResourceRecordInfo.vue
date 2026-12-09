<script setup>
defineProps({ items: { type: Array, default: () => [] } })
</script>

<template>
  <dl v-if="items.length" class="resource-record-info" aria-label="记录信息">
    <div v-for="(item, index) in items" :key="index" class="resource-record-info__item">
      <dt>{{ item.label }}</dt>
      <dd>{{ item.value }}</dd>
    </div>
  </dl>
</template>

<style scoped>
.resource-record-info { display: flex; flex-wrap: wrap; gap: 4px 20px; margin: 0; color: var(--wt-color-resource-metadata); font-size: var(--wt-font-size-assist, 12px); line-height: var(--wt-line-height-assist, 20px); }
.resource-record-info__item { display: flex; gap: 6px; min-width: 0; }
.resource-record-info__item dt { flex: none; }
.resource-record-info__item dd { margin: 0; min-width: 0; overflow-wrap: anywhere; }
</style>
