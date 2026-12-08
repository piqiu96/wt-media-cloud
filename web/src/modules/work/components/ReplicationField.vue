<script setup>
import { ref, watchPostEffect } from 'vue';
import FormError from '../../../shared/ui/feedback/FormError.vue';

const props = defineProps({ label: String, required: Boolean, error: String, field: String });
const control = ref(null);
watchPostEffect(() => {
  const input = control.value?.querySelector('input:not([type=hidden])');
  if (!input) return;
  // TDesign 将透传属性放在外层，标签和错误说明需要绑定实际输入框。
  input.id = `replication-${props.field}`;
  input.setAttribute('aria-label', props.label);
  if (props.required) input.setAttribute('aria-required', 'true');
  if (props.error) {
    input.setAttribute('aria-invalid', 'true');
    input.setAttribute('aria-describedby', `replication-${props.field}-error`);
  } else {
    input.removeAttribute('aria-invalid');
    input.removeAttribute('aria-describedby');
  }
});
</script>

<template>
  <t-form-item :label="label" :required-mark="required" :for="`replication-${field}`">
    <div ref="control" class="replication-control"><slot /></div>
    <FormError :id="`replication-${field}-error`" :message="error" />
  </t-form-item>
</template>

<style scoped>
.replication-control { display: grid; gap: 4px; min-width: 0; }
</style>
