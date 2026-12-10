<script setup>
import { computed, useAttrs } from 'vue';
import { DatePicker } from 'tdesign-vue-next';
defineOptions({ inheritAttrs: false });
const props = defineProps({ value: { type: String, default: '' }, seconds: Boolean, dateOnly: Boolean });
const emit = defineEmits(['update:value', 'change']);
const attrs = useAttrs();
const pickerFormat = computed(() => props.dateOnly ? 'YYYY-MM-DD' : props.seconds ? 'YYYY-MM-DD HH:mm:ss' : 'YYYY-MM-DD HH:mm');
const pickerValue = computed(() => (props.value || '').replace('T', ' ').slice(0, pickerFormat.value.length));
function bindInputAttributes(wrapper) {
  const input = wrapper.querySelector('input');
  if (!input) return;
  for (const name of ['aria-label', 'aria-invalid', 'aria-describedby']) {
    const value = attrs[name];
    if (value == null) input.removeAttribute(name);
    else input.setAttribute(name, String(value));
  }
}
const vInputAttributes = { mounted: bindInputAttributes, updated: bindInputAttributes };
function change(value) {
  const next = value ? value.replace(' ', 'T') : '';
  emit('update:value', next);
  emit('change', next);
}
</script>
<template>
  <DatePicker v-input-attributes class="resource-date-time" :value="pickerValue" :enable-time-picker="!dateOnly" allow-input :value-type="pickerFormat" :format="pickerFormat" :time-picker-props="{ format: seconds ? 'HH:mm:ss' : 'HH:mm' }" :popup-props="{ attach: 'body', zIndex: 5500, overlayClassName: 'resource-date-time-popup' }" :placeholder="dateOnly ? '请选择日期' : '请选择日期和时间'" clearable v-bind="$attrs" @change="change" />
</template>
<style scoped>
.resource-date-time { width: 100%; min-width: 0; }
.resource-date-time :deep(.t-input) { height: 36px; }
</style>

<style>
@media (max-width: 680px) {
  .resource-date-time-popup .t-date-picker__panel { width: calc(100vw - 32px); max-height: calc(100dvh - 80px); overflow: auto; }
  .resource-date-time-popup .t-date-picker__panel-content { flex-direction: column; }
  .resource-date-time-popup .t-date-picker__panel-date { min-width: 0; width: 100%; }
  .resource-date-time-popup .t-date-picker__panel-time { border-left: 0; border-top: 1px solid var(--wt-color-border); align-items: center; }
  .resource-date-time-popup .t-date-picker__panel-time .t-time-picker__panel-body { height: 120px; }
}
</style>
