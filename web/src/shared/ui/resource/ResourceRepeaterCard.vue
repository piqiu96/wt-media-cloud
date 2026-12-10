<script setup>
import { computed, ref, useId } from 'vue'
import { Button } from 'tdesign-vue-next'
import ResourceCard from './ResourceCard.vue'

const props = defineProps({
  title: { type: String, required: true },
  summary: { type: String, default: '' },
  collapsible: Boolean,
})
const emit = defineEmits(['remove'])
const collapsed = ref(false)
const expanded = computed(() => !props.collapsible || !collapsed.value)
const contentId = useId()
</script>

<template>
  <ResourceCard class="resource-repeater-card">
    <header class="resource-repeater-card__header">
      <div class="resource-repeater-card__identity">
        <h3>{{ title }}</h3>
        <span v-if="!expanded && summary" class="resource-repeater-card__summary" :title="summary">{{ summary }}</span>
      </div>
      <div class="resource-repeater-card__controls">
        <Button v-if="collapsible" type="button" theme="default" variant="text" size="small" :aria-controls="contentId"
          :aria-expanded="expanded" @click="collapsed = !collapsed">{{ expanded ? '收起' : '展开' }}</Button>
        <Button type="button" theme="danger" variant="text" size="small" @click="emit('remove')">删除</Button>
      </div>
    </header>
    <div v-show="expanded" :id="contentId" class="resource-repeater-card__content">
      <div class="resource-repeater-card__items"><slot /></div>
      <div v-if="$slots.actions" class="resource-repeater-card__actions"><slot name="actions" /></div>
    </div>
  </ResourceCard>
</template>

<style scoped>
.resource-repeater-card { padding: 16px; }
.resource-repeater-card__header, .resource-repeater-card__identity, .resource-repeater-card__controls { display: flex; align-items: center; gap: 8px; }
.resource-repeater-card__header { justify-content: space-between; }
.resource-repeater-card__identity { min-width: 0; }
.resource-repeater-card__identity h3 { margin: 0; color: var(--wt-text-primary); font-size: 14px; font-weight: 500; line-height: 22px; overflow-wrap: anywhere; }
.resource-repeater-card__summary { min-width: 0; color: var(--wt-text-tertiary); font-size: var(--wt-font-size-assist, 12px); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.resource-repeater-card__controls { flex: none; }
.resource-repeater-card__content { display: grid; gap: 12px; margin-top: 12px; min-width: 0; }
.resource-repeater-card__items { display: grid; gap: 12px; min-width: 0; padding: 16px; border-radius: var(--wt-radius-sm); background: var(--wt-color-bg-secondary-action); }
.resource-repeater-card__actions { display: flex; flex-wrap: wrap; gap: 8px; }
</style>
