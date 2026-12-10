<script setup>
import ResourceStatusBadge from '../../../shared/ui/resource/ResourceStatusBadge.vue';
import { replicationCounts, replicationStatus } from '../replication.js';

defineProps({ task: { type: Object, required: true } });
</script>

<template>
  <span class="replication-progress">
    <ResourceStatusBadge v-bind="replicationStatus(task.status)" />
    <span class="replication-progress__counts">
      {{ replicationCounts(task) }}<template v-if="task.has_exception && ['composing', 'publishing'].includes(task.status)"> · 有异常</template>
    </span>
  </span>
</template>

<style scoped>
.replication-progress { display: inline-flex; flex-wrap: wrap; gap: 4px 8px; align-items: center; }
.replication-progress__counts { display: block; flex-basis: 100%; color: var(--wt-text-primary); font-variant-numeric: tabular-nums; white-space: nowrap; }
</style>
