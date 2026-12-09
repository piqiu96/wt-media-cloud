<script setup>
import ResourceDescriptions from '../../src/shared/ui/resource/ResourceDescriptions.vue'
import ResourceOverlay from '../../src/shared/ui/resource/ResourceOverlay.vue'
import { platforms } from './managementData.js'

defineProps({ batch: { type: Object, required: true } })
const emit = defineEmits(['close'])
</script>

<template>
  <ResourceOverlay visible title="账号速览" @close="emit('close')">
    <ResourceDescriptions>
      <t-descriptions-item label="发布账号">{{ batch.account }}</t-descriptions-item>
      <t-descriptions-item label="发布平台">{{ platforms.find(item => item.value === batch.platform)?.label }}</t-descriptions-item>
      <t-descriptions-item label="所属运营">{{ batch.owner }}</t-descriptions-item>
    </ResourceDescriptions>
    <template #footer><t-button theme="default" variant="base" @click="emit('close')">关闭</t-button></template>
  </ResourceOverlay>
</template>
