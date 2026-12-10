<script setup>
import { computed } from 'vue'
import { Button } from 'tdesign-vue-next'
import { ErrorCircleIcon, FolderOpenIcon, LockOnIcon, SearchErrorIcon } from 'tdesign-icons-vue-next'

const states = {
  empty: { title: '暂无记录', icon: FolderOpenIcon },
  'filtered-empty': { title: '没有符合筛选条件的记录', icon: SearchErrorIcon, action: '重置筛选' },
  error: { title: '加载失败', icon: ErrorCircleIcon, action: '重试' },
  forbidden: { title: '无权查看', icon: LockOnIcon },
}
const props = defineProps({
  variant: { type: String, default: 'empty', validator: value => ['empty', 'filtered-empty', 'error', 'forbidden'].includes(value) },
  title: { type: String, default: '' },
  description: { type: String, default: '' },
})
const emit = defineEmits(['action'])
const state = computed(() => Object.hasOwn(states, props.variant) ? states[props.variant] : states.empty)
</script>

<template>
  <div class="resource-empty-state" role="status">
    <component :is="state.icon" class="resource-empty-state__icon" aria-hidden="true" />
    <h3>{{ title || state.title }}</h3>
    <p v-if="description">{{ description }}</p>
    <div v-if="state.action || (variant === 'empty' && $slots.default)" class="resource-empty-state__actions">
      <Button v-if="state.action" theme="default" type="button" @click="emit('action')">{{ state.action }}</Button>
      <slot v-else />
    </div>
  </div>
</template>

<style scoped>
.resource-empty-state { display: flex; flex-direction: column; align-items: center; text-align: center; padding: 32px 20px; color: var(--wt-text-tertiary); }
.resource-empty-state__icon { width: 32px; height: 32px; color: var(--wt-text-tertiary); margin-bottom: 12px; }
.resource-empty-state h3 { margin: 0; color: var(--wt-text-secondary); font-size: 14px; font-weight: 500; }
.resource-empty-state p { margin: 6px 0 0; max-width: 420px; font-size: 12px; line-height: 1.7; }
.resource-empty-state__actions { margin-top: 14px; }
</style>
