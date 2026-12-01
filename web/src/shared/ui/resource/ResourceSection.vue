<script setup>
import ResourceFieldHelp from './ResourceFieldHelp.vue'
defineProps({ title: { type: String, required: true }, description: { type: String, default: '' }, variant: { type: String, default: 'detail' } })
</script>

<template>
  <section class="resource-section" :class="`resource-section--${variant}`" :aria-label="title">
    <header class="resource-section__header" :class="{'resource-section__header--actions':$slots.actions}"><h3>{{ title }}<ResourceFieldHelp v-if="description" :label="title" :content="description" /><slot name="title-extra" /></h3><slot name="actions" /></header>
    <div class="resource-section__body"><slot /></div>
  </section>
</template>

<style scoped>
.resource-section + .resource-section { margin-top: var(--wt-space-block, 16px); }
.resource-section__header { margin-bottom: 16px; }
.resource-section--detail .resource-section__header h3::before { content: ""; width: var(--wt-section-mark-width, 3px); height: var(--wt-section-mark-height, 14px); flex: 0 0 var(--wt-section-mark-width, 3px); border-radius: 1px; background: var(--wt-primary); }
.resource-section--form .resource-section__header { display:flex; align-items:center; gap:16px; }
.resource-section .resource-section__header--actions { display:flex; align-items:center; justify-content:space-between; gap:12px; flex-wrap:wrap; }

.resource-section__header h3 { display:flex;align-items:center;gap:8px; margin: 0; color: var(--wt-text-primary); font-size: var(--wt-font-size-section, 16px); font-weight: 500; line-height: var(--wt-line-height-section, 24px); }
.resource-section__header p { margin: 4px 0 0; color: var(--wt-text-tertiary); font-size: 12px; line-height: 1.6; }
.resource-section__body { min-width: 0; container-type: inline-size; }
.resource-section :deep(.t-descriptions__label) { color: var(--wt-text-tertiary); font-size: 13px; font-weight: 500; }
.resource-section :deep(.t-descriptions__content) { color: var(--wt-text-secondary); font-size: 14px; overflow-wrap: anywhere; }
.resource-section :deep(.t-descriptions__label), .resource-section :deep(.t-descriptions__content) { vertical-align: top; }
.resource-section :deep(.t-form__item:last-child) { margin-bottom: 0; }
.resource-section :deep(.resource-form-grid) { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 20px 24px; }
.resource-section :deep(.resource-form-grid .t-form__item) { min-width: 0; margin-bottom: 0; }
.resource-section :deep(.resource-form-grid .t-form__controls-content) { flex-direction: column; align-items: stretch; gap: 4px; }
.resource-section :deep(.resource-form-full) { grid-column: 1 / -1; }
.resource-section :deep(.resource-form-value) { display: block; min-height: 32px; line-height: 32px; color: var(--wt-text-secondary); }
.resource-section :deep(.resource-form-grid .t-input-number), .resource-section :deep(.resource-form-grid .t-date-picker) { width: 100%; }
@container (max-width: 560px) { .resource-section :deep(.resource-form-grid) { grid-template-columns: 1fr; } }
</style>
