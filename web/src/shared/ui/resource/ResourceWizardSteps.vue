<script setup>
import { Button, Steps, StepItem } from 'tdesign-vue-next';
import ResourceCard from './ResourceCard.vue';

const props = defineProps({
  current: { type: Number, default: 0 },
  steps: { type: Array, required: true },
  allowStepJump: { type: [Boolean, String], default: true, validator: value => typeof value === 'boolean' || value === 'all' },
});
const emit = defineEmits(['step-change']);

function canJump(index) {
  return index !== props.current && (props.allowStepJump === 'all' || (props.allowStepJump && index < props.current));
}
</script>

<template>
  <ResourceCard v-if="steps.length" class="resource-wizard-steps" aria-label="配置步骤">
    <Steps class="wizard-steps-track" :current="current" readonly>
      <StepItem v-for="(step, index) in steps" :key="index" :content="step.description || undefined">
        <template #title>
          <Button v-if="canJump(index)" class="wizard-step-action" type="button" theme="primary" variant="text"
            @click="emit('step-change', index)">{{ step.title }}</Button>
          <span v-else :aria-current="index === current ? 'step' : undefined"
            :aria-disabled="index > current || undefined">{{ step.title }}</span>
        </template>
      </StepItem>
    </Steps>
    <div class="wizard-progress" role="progressbar" aria-label="向导进度"
      :aria-valuemin="0" :aria-valuemax="steps.length" :aria-valuenow="current + 1">
      <span :style="{ width: `${((current + 1) / steps.length) * 100}%` }" />
    </div>
  </ResourceCard>
</template>

<style scoped>
.resource-wizard-steps { padding-block: 16px; }
.wizard-steps-track :deep(.t-steps-item__title) { margin-block: 0; font-size: var(--wt-font-size-body); font-weight: 400; line-height: 28px; }
.wizard-steps-track :deep(.t-steps-item--process .t-steps-item__title) { font-weight: 500; }
.wizard-steps-track :deep(.t-steps-item__icon) { margin-top: 2px; }
.wizard-steps-track :deep(.t-steps-item__icon--number) { font-weight: 400; }
.wizard-steps-track :deep(.t-steps-item__description) { margin-bottom: 0; font-size: var(--wt-font-size-assist); line-height: var(--wt-line-height-assist); color: var(--wt-text-tertiary); }
.wizard-steps-track :deep(.wizard-step-action) { height: auto; min-height: 28px; padding: 0; font: inherit; white-space: normal; cursor: pointer; }
.wizard-steps-track :deep(.wizard-step-action:focus-visible) { outline-offset: -2px; }
.wizard-progress { display: none; }
@media (max-width: 700px) {
  .wizard-steps-track :deep(.t-steps-item), .wizard-steps-track :deep(.t-steps-item:last-child) { flex: 1 1 0; margin: 0; }
  .wizard-steps-track :deep(.t-steps-item__inner) { flex-direction: column; align-items: center; width: 100%; text-align: center; }
  .wizard-steps-track :deep(.t-steps-item__icon) { margin: 0 0 4px; }
  .wizard-steps-track :deep(.t-steps-item__title) { padding: 0; font-size: var(--wt-font-size-table); overflow-wrap: anywhere; }
  .wizard-steps-track.t-steps--horizontal.t-steps--default-anchor :deep(.t-steps-item:not(:last-child) .t-steps-item__title::after) { display: none; }
  .wizard-progress { display: block; height: 4px; margin-top: 8px; border-radius: 3px; background: var(--wt-bg-page); overflow: hidden; }
  .wizard-progress > span { display: block; height: 100%; border-radius: inherit; background: var(--wt-primary); }
}
</style>
