<script setup>
import { metricLabel } from '../materialFilters.js'
import { formatDateTime } from '../../../shared/utils/datetime.js'

const props = defineProps({ material: { type: Object, required: true }, detail: Boolean, compact: Boolean })
const metrics = [['like_count', '点赞'], ['favorite_count', '收藏'], ['comment_count', '评论']]
const displayedMetrics = () => props.detail ? [...metrics, ['share_count', '转发']] : props.compact ? metrics.slice(0, 2) : metrics
</script>

<template>
  <div class="material-performance" :class="{ 'material-performance--detail': detail }">
    <div class="material-performance__metrics" :class="{ compact }">
      <div v-for="[key, label] in displayedMetrics()" :key="key">
        <span>{{ label }}</span>
        <span>{{ metricLabel(material, key) }}</span>
      </div>
    </div>
    <small v-if="!compact">数据更新时间：{{ material.metrics_updated_at ? formatDateTime(material.metrics_updated_at) : '—' }}</small>
  </div>
</template>

<style scoped>
.material-performance { display: grid; gap: 6px; }
.material-performance__metrics { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 12px; }
.material-performance__metrics > div { display: grid; gap: 2px; }
.material-performance__metrics span, .material-performance small { color: var(--wt-text-tertiary); font-size: 12px; line-height: 18px; }
.material-performance__metrics span:last-child { color: var(--wt-text-primary); font-size: 13px; font-weight: 400; overflow-wrap: anywhere; }
.material-performance--detail .material-performance__metrics { grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 12px; }
.material-performance--detail .material-performance__metrics > div { gap: 4px; padding: 12px 14px; border-radius: var(--wt-radius-md); background: var(--wt-color-bg-subtle); border: 1px solid var(--wt-color-border-subtle); }
.material-performance--detail { gap: 10px; }
.material-performance--detail span:last-child { font-size: 20px; font-weight: 500; line-height: 1.25; font-variant-numeric: tabular-nums; }
.material-performance__metrics.compact { grid-template-columns: 1fr; gap: 2px; }
.material-performance__metrics.compact > div { display: flex; justify-content: space-between; }
</style>
