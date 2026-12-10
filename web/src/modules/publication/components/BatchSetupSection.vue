<script setup>
import ResourceCard from '../../../shared/ui/resource/ResourceCard.vue';
import ResourceSection from '../../../shared/ui/resource/ResourceSection.vue';

defineProps({ title: { type: String, required: true } });
</script>

<template>
  <ResourceCard class="batch-section">
    <ResourceSection :title="title" variant="form">
      <template v-if="$slots.actions" #actions>
        <div class="batch-head-actions"><slot name="actions" /></div>
      </template>
      <slot />
    </ResourceSection>
  </ResourceCard>
</template>

<style scoped>
.batch-section { overflow: hidden; }
.batch-head-actions { display: flex; gap: 8px; flex-wrap: wrap; }
</style>
