<script setup>
import { computed } from 'vue'
import { batchProgress, TASK_STATUS_LABELS } from '../batchActions.js'
const props = defineProps({ counts: { type: Object, default: () => ({}) }, compact: Boolean })
const progress = computed(() => batchProgress(props.counts))
const headingLabel = '已处理'
const compactSummary = computed(() => {
  const parts = []
  if (props.counts.running) parts.push(`合成中 ${props.counts.running}`)
  if (props.counts.pending) parts.push(`排队中 ${props.counts.pending}`)
  if (props.counts.success || !parts.length) parts.push(`成功 ${props.counts.success || 0}`)
  if (props.counts.failed || !parts.length) parts.push(`失败 ${props.counts.failed || 0}`)
  return parts.join('，')
})
</script>
<template>
  <div class="batch-progress" :class="{ 'batch-progress--compact': compact }">
    <div class="batch-progress__heading">
      <div class="batch-progress__lead">
        <slot name="status" />
        <span class="batch-progress__label">{{ headingLabel }} <span class="batch-progress__count">{{ progress.finished }} / {{ progress.total }}</span></span>
      </div>
      <span class="batch-progress__percent">{{ progress.percent }}%</span>
    </div>
    <t-progress :percentage="progress.percent" :label="false" :status="progress.finished === progress.total && counts.failed ? 'warning' : 'default'" />
    <div v-if="!compact" class="batch-progress__counts">
      <div v-for="(label,key) in TASK_STATUS_LABELS" :key="key" class="batch-progress__tile">
        <span class="batch-progress__label">{{ label }}</span>
        <span class="batch-progress__value">{{ counts[key] || 0 }}</span>
      </div>
    </div>
    <span v-else class="batch-progress__summary">{{ compactSummary }}</span>
  </div>
</template>
<style scoped>
.batch-progress { min-width:0; }
.batch-progress__heading { display:flex;justify-content:space-between;gap:12px;align-items:center;margin-bottom:10px;color:var(--wt-text-tertiary);font-size:13px; }
.batch-progress__lead { display:inline-flex;align-items:center;gap:8px;min-width:0; }
.batch-progress__count { color:var(--wt-text-primary);font-size:15px;font-weight:500;font-variant-numeric:tabular-nums; }
.batch-progress__percent { color:var(--wt-primary);font-size:16px;font-weight:500;font-variant-numeric:tabular-nums; }
.batch-progress__counts { display:grid;grid-template-columns:repeat(5,minmax(0,1fr));gap:12px;margin-top:16px; }
.batch-progress__tile { display:grid;gap:6px;padding:12px 14px;border-radius:var(--wt-radius-md);background:var(--wt-color-bg-subtle);border:1px solid var(--wt-color-border-subtle); }
.batch-progress__label { font-size:12px;color:var(--wt-text-tertiary); }
.batch-progress__value { font-size:22px;font-weight:500;line-height:1.2;font-variant-numeric:tabular-nums;color:var(--wt-text-primary); }
.batch-progress--compact .batch-progress__heading { margin-bottom:5px;font-size:12px; }
.batch-progress--compact .batch-progress__count { font-size:12px;font-weight:500; }
.batch-progress--compact .batch-progress__percent { font-size:12px;font-weight:500;color:var(--wt-text-secondary); }
.batch-progress--compact .batch-progress__summary { display:block;margin-top:4px;font-size:12px;line-height:18px;color:var(--wt-text-tertiary); }
@media(max-width:640px){.batch-progress__counts{grid-template-columns:repeat(2,minmax(0,1fr));gap:8px;}.batch-progress__value{font-size:18px;}}
</style>
