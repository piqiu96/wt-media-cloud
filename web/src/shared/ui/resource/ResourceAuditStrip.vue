<script setup>
defineProps({ items: { type: Array, required: true } })
</script>

<template>
  <dl class="resource-audit-strip" aria-label="记录信息" tabindex="0">
    <div v-for="item in items" :key="item.label">
      <dt>{{ item.label }}</dt>
      <dd><slot :item="item">{{ item.value ?? '—' }}</slot></dd>
    </div>
  </dl>
</template>

<style scoped>
.resource-audit-strip {
  display: flex;
  align-items: baseline;
  gap: 12px;
  margin: var(--wt-space-block) 0 0;
  padding: 10px 16px;
  border-radius: var(--wt-radius-md);
  background: var(--wt-color-bg-subtle);
  color: var(--wt-text-tertiary);
  font-size: var(--wt-font-size-assist);
  line-height: var(--wt-line-height-assist);
  white-space: nowrap;
  overflow-x: auto;
}
.resource-audit-strip > div { display: flex; flex: none; gap: 6px; }
.resource-audit-strip dd { margin: 0; font-variant-numeric: tabular-nums; }
.resource-audit-strip > div + div::before {
  content: '·';
  margin-inline-end: 6px;
  color: var(--wt-color-text-assist);
}
</style>
