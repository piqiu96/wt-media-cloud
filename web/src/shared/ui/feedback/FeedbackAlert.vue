<script setup>
import { Alert } from 'tdesign-vue-next'
defineOptions({ inheritAttrs: false })
defineProps({ message: { type: String, default: '' }, theme: { type: String, default: 'info' } })
</script>

<template>
  <Alert class="feedback-alert" :theme="theme" :message="message" v-bind="$attrs">
    <template #default><slot name="message"><template v-if="message">{{ message }}</template><slot v-else /></slot><div v-if="$slots.description" class="feedback-alert__detail"><slot name="description" /></div></template>
    <template v-if="$slots.operation || (message && $slots.default)" #operation><slot name="operation"><slot /></slot></template>
  </Alert>
</template>

<style scoped>
.feedback-alert { border: 1px solid var(--alert-border); border-radius: var(--wt-radius-md); padding: 12px 16px; min-width: 0; flex-shrink: 0; font-size: var(--wt-font-size-body); line-height: var(--wt-line-height-table); font-weight: 400; color: var(--wt-text-primary); background: var(--alert-bg); }
.feedback-alert.t-alert--error { --alert-border: var(--wt-color-alert-error-border); --alert-bg: var(--wt-color-alert-error-bg); }
.feedback-alert.t-alert--warning { --alert-border: var(--wt-color-alert-warning-border); --alert-bg: var(--wt-color-alert-warning-bg); }
.feedback-alert.t-alert--success { --alert-border: var(--wt-color-success-border); --alert-bg: var(--wt-success-bg); }
.feedback-alert.t-alert--info { --alert-border: var(--wt-color-primary-border); --alert-bg: var(--wt-info-bg); }
.feedback-alert :deep(.t-alert__icon) { align-items: center; min-height: var(--wt-line-height-table); font-size: 16px; flex-shrink: 0; }
.feedback-alert:has(.t-alert__operation .t-button):not(:has(.t-alert__title)) :deep(.t-alert__icon) { min-height: 28px; }
.feedback-alert :deep(.t-alert__content) { min-width: 0; overflow: visible; font-size: inherit; line-height: inherit; }
.feedback-alert :deep(.t-alert__message) { align-items: center; justify-content: space-between; flex-wrap: wrap; gap: 4px 12px; min-width: 0; }
.feedback-alert :deep(.t-alert__description) { flex: 1 1 12em; min-width: 0; overflow-wrap: anywhere; white-space: pre-wrap; color: inherit; }
.feedback-alert :deep(.t-alert__operation) { display: flex; flex: 0 1 auto; flex-wrap: wrap; justify-content: flex-end; align-items: center; gap: 4px 8px; margin-inline-start: auto; padding: 0; max-width: 100%; color: var(--wt-primary); }
.feedback-alert :deep(.t-alert__operation :is(.t-button, a)) { font-size: var(--wt-font-size-body); text-decoration: none; }
.feedback-alert :deep(.t-alert__operation .t-button) { height: 28px; padding: 0 4px; }
.feedback-alert :deep(.t-alert__operation a) { color: var(--wt-primary); }
.feedback-alert :deep(.t-alert__close) { flex-shrink: 0; margin-left: 8px; }
</style>
