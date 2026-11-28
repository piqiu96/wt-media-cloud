<script setup>
import ResourceFilterBar from '../../../../src/shared/ui/resource/ResourceFilterBar.vue'
const emit = defineEmits(['apply', 'reset'])
</script>

<template>
  <form role="search" @submit.prevent="emit('apply')">
    <ResourceFilterBar>
      <slot />
      <div class="wt-filter-actions">
        <t-button type="submit">查询</t-button>
        <t-button theme="default" variant="outline" @click="emit('reset')">重置</t-button>
      </div>
      <slot name="advanced" />
    </ResourceFilterBar>
  </form>
</template>
