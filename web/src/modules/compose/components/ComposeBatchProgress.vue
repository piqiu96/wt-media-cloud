<script setup>
import { computed } from 'vue'
import { batchProgress, TASK_STATUS_LABELS } from '../batchActions.js'
const props = defineProps({ counts: { type: Object, default: () => ({}) }, compact: Boolean })
const progress = computed(() => batchProgress(props.counts))
const headingLabel = computed(() => (progress.value.total > 0 && progress.value.finished >= progress.value.total ? '已结束' : '已完成'))
const compactSummary = computed(() => {
  const parts = []
  if (props.counts.running) parts.push(`处理中 ${props.counts.running}`)
  if (props.counts.pending) parts.push(`排队中 ${props.counts.pending}`)
  if (props.counts.success || !parts.length) parts.push(`成功 ${props.counts.success || 0}`)
  if (props.counts.failed || !parts.length) parts.push(`失败 ${props.counts.failed || 0}`)
  return parts.join(' · ')
})
</script>
<template>
  <div class="batch-progress" :class="{ 'batch-progress--compact': compact }">
    <div class="batch-progress__heading"><span>{{ headingLabel }} <strong>{{ progress.finished }} / {{ progress.total }}</strong></span><span>{{ progress.percent }}%</span></div>
    <t-progress :percentage="progress.percent" :label="false" :status="progress.finished === progress.total && counts.failed ? 'warning' : 'default'" />
    <div v-if="!compact" class="batch-progress__counts"><div v-for="(label,key) in TASK_STATUS_LABELS" :key="key"><span>{{ label }}</span><strong>{{ counts[key] || 0 }}</strong></div></div>
    <span v-else class="batch-progress__summary">{{ compactSummary }}</span>
  </div>
</template>
<style scoped>
.batch-progress { min-width:0; }
.batch-progress__heading { display:flex;justify-content:space-between;gap:16px;align-items:baseline;margin-bottom:12px;color:var(--wt-text-tertiary);font-size:13px; }
.batch-progress__heading strong {color:var(--wt-text-primary);font-size:24px;font-weight:500;font-variant-numeric:tabular-nums;}
.batch-progress__counts {display:grid;grid-template-columns:repeat(5,minmax(0,1fr));gap:16px;margin-top:20px;}
.batch-progress__counts > div {display:grid;gap:6px;}
.batch-progress__counts span {font-size:12px;color:var(--wt-text-tertiary);}
.batch-progress__counts strong {font-size:24px;font-weight:500;font-variant-numeric:tabular-nums;color:var(--wt-text-primary);}
.batch-progress--compact .batch-progress__heading {margin-bottom:5px;font-size:12px;}
.batch-progress--compact .batch-progress__heading strong {font-size:13px;font-weight:400;}
.batch-progress__summary {display:block;margin-top:5px;font-size:12px;color:var(--wt-text-tertiary);}
@media(max-width:520px){.batch-progress__counts{gap:8px;}.batch-progress__counts strong{font-size:18px;}}
</style>
