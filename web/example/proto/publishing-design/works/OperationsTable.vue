<script setup>
import ResourceEmptyState from '../../../../src/shared/ui/resource/ResourceEmptyState.vue'

defineProps({ rows: Array, columns: Array, total: Number, emptyTitle: String, emptyDescription: String })
const page = defineModel('page', { type: Number, default: 1 })
const pageSize = defineModel('pageSize', { type: Number, default: 10 })
</script>

<template>
  <t-table class="resource-data-table" row-key="id" table-layout="fixed" :data="rows" :columns="columns" hover>
    <template v-for="(_, name) in $slots" #[name]="scope"><slot :name="name" v-bind="scope" /></template>
    <template #empty><ResourceEmptyState :title="emptyTitle" :description="emptyDescription" /></template>
  </t-table>
  <t-pagination class="operations-pagination" v-model:current="page" v-model:page-size="pageSize" :total="total"
    :page-size-options="[10, 20, 50]" :show-jumper="false" />
</template>

<style scoped>
.resource-data-table :deep(.resource-id-value) {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.resource-data-table :deep(.resource-id button) { flex-shrink: 0; }
</style>
