<script setup>
import { computed, onBeforeUnmount, ref } from 'vue';
import { feedback } from '../../../shared/ui/feedback/index.js';
import FeedbackAlert from '../../../shared/ui/feedback/FeedbackAlert.vue';
import FormError from '../../../shared/ui/feedback/FormError.vue';
import ResourceDateTime from '../../../shared/ui/resource/ResourceDateTime.vue';
import ResourceForm from '../../../shared/ui/resource/ResourceForm.vue';
import ResourceOverlay from '../../../shared/ui/resource/ResourceOverlay.vue';
import PublicationCopyPrompt from './PublicationCopyPrompt.vue';
import PublishingCoverEditor from './PublishingCoverEditor.vue';
import { createImageClient } from '../../../shared/api/image.js';
import { createPublicationBatchClient } from '../../../shared/api/publication.js';
import { emptyCoverConfig } from '../coverPreparation.js';
import { platformCoverProfiles, platformGenerationFields } from '../platformContent.js';
import { batchSchedule, generateBatchCopy, prepareBatchCovers } from '../batchContentActions.js';

const props = defineProps({ rows: Array, allRows: Array, platform: String, outputFor: Function, categoryName: Function,
  coverDraftKey: Function, disabled: Boolean });
const emit = defineEmits(['apply', 'schedule', 'work', 'row-result']);
const image = createImageClient();
const batch = createPublicationBatchClient();
const actions = { ai:'批量 AI 生成文案', cover:'批量配封面', schedule:'批量配置定时' };
const mode = ref('');
const overwrite = ref(false);
const ready = ref(false);
const instruction = ref('');
const fields = ref([]);
const method = ref('output');
const configs = ref({});
const start = ref('');
const end = ref('');
const modalError = ref('');
const runError = ref('');
const scheduleErrors = ref({});
const notice = ref('');
const busy = ref('');
let controller;
const previous = {};
const profiles = computed(() => platformCoverProfiles(props.platform));
const fieldOptions = computed(() => Object.entries(platformGenerationFields(props.platform)).map(([value,label]) => ({ value,label })));
const categories = computed(() => [...new Set(props.rows.map(row => props.categoryName(row.category_id)))].join('、'));
const canRun = computed(() => mode.value === 'ai' ? ready.value && instruction.value.trim() && fields.value.length
  : mode.value === 'schedule' ? start.value && end.value
  : method.value !== 'template' || profiles.value.every(profile => configs.value[profile.key]?.template_id && configs.value[profile.key]?.published_revision));

function clearModalErrors() {
  modalError.value = '';
  scheduleErrors.value = {};
}
function close() {
  mode.value = '';
  clearModalErrors();
}
function open(action) {
  mode.value = action;
  clearModalErrors();
  overwrite.value = false;
  fields.value = [props.platform === 'bilibili' ? 'title' : 'description', 'cover_title'];
  instruction.value = '';
  ready.value = false;
  method.value = 'output';
  configs.value = Object.fromEntries(profiles.value.map(profile => [profile.key, { ...emptyCoverConfig(), method: 'template' }]));
  start.value = '';
  end.value = '';
}

async function submit() {
  if (props.disabled || busy.value || !canRun.value || !props.rows.length) return;
  const action = mode.value;
  const rows = [...props.rows];
  const options = { overwrite: overwrite.value, fields: [...fields.value], instruction: instruction.value,
    method: method.value, configs: configs.value };
  let schedules;
  clearModalErrors();
  try {
    if (action === 'schedule') schedules = batchSchedule(rows, start.value, end.value, options.overwrite);
  } catch (failure) {
    if (failure.field) scheduleErrors.value = { [failure.field]: failure.message };
    else modalError.value = failure.message;
    return;
  }
  if (options.overwrite && !await feedback.confirmWarning({ title:'覆盖已有内容？',
    message:`将覆盖这 ${rows.length} 条候选中本次配置涉及的已有字段。`, confirmText:'覆盖', danger:true })) return;
  if (props.disabled || busy.value || mode.value !== action) return;
  close();
  if (schedules) {
    runError.value = '';
    for (const { rowKey, time } of schedules) emit('schedule', rowKey, time);
    notice.value = schedules.length ? `已为 ${schedules.length} 条候选配置定时` : '没有需要配置定时的候选';
    return;
  }
  previous[action] = options;
  await run(action, rows, options);
}

async function run(action, rows, options) {
  busy.value = action;
  emit('work', true);
  runError.value = '';
  notice.value = '';
  controller = new AbortController();
  const { signal } = controller;
  const updated = new Set(), failed = new Map();
  for (const row of rows) emit('row-result', row.row_key, action, '');
  const context = { ...options, rows, signal, platform:props.platform, current:key=>props.allRows.find(row=>row.row_key===key),
    apply(key, patch, covers) { emit('apply', key, patch, covers); updated.add(key); },
    report(key, message) {
      const messages = failed.get(key) || [];
      if (!messages.includes(message)) messages.push(message);
      failed.set(key, messages);
      emit('row-result', key, action, messages.join('；'));
    },
  };
  try {
    if (action === 'ai') await generateBatchCopy({ ...context, send:batch.generate });
    else await prepareBatchCovers({ ...context, image, outputFor:props.outputFor, draftKey:props.coverDraftKey });
    if (!updated.size && !failed.size) notice.value = '没有需要配置的空白字段';
    else notice.value = `已更新 ${updated.size} 条候选`;
  } catch (failure) {
    if (!signal.aborted) runError.value = failure.message || '批量配置中断，请重试';
  } finally {
    if (signal.aborted) notice.value = `已停止，保留 ${updated.size} 条候选的更新`;
    controller = undefined;
    busy.value = '';
    emit('work', false);
  }
}

function retry(action, row) {
  if (!props.disabled && !busy.value && previous[action]) return run(action, [row], previous[action]);
}
defineExpose({ retry });
onBeforeUnmount(() => controller?.abort());
</script>

<template>
  <div class="batch-inline batch-section-actions resource-form-actions">
    <slot name="scope" />
    <t-button v-for="(label, action) in actions" :key="action" theme="default"
      :loading="busy === action" :disabled="disabled || !!busy || !rows.length" @click="open(action)">{{ label }}</t-button>
    <slot />
    <span v-if="busy" class="batch-muted" role="status">正在{{ actions[busy] }}</span>
    <t-button v-if="busy" variant="text" @click="controller?.abort()">停止</t-button>
  </div>
  <p v-if="notice" class="batch-muted" role="status">{{ notice }}</p>
  <FeedbackAlert v-if="runError" class="batch-action-run-error" theme="error" :message="runError" />
  <ResourceOverlay v-if="mode" visible form-actions :title="actions[mode]" :width="mode === 'cover' && method === 'template' ? 640 : 560" @update:visible="!$event && close()">
    <template #alert><FeedbackAlert v-if="modalError" theme="error" :message="modalError" /></template>
    <div class="batch-stack">
      <PublicationCopyPrompt v-if="mode === 'ai'" v-model="instruction" :platform="platform" :category-name="categories" @ready="ready = $event">
        <template #source><strong>{{ rows.length }} 条候选</strong></template>
        <template #fields><t-checkbox-group v-model="fields" :options="fieldOptions" aria-label="生成字段" /></template>
      </PublicationCopyPrompt>
      <template v-else-if="mode === 'cover'">
        <t-radio-group v-model="method" aria-label="封面来源" :options="[{value:'output',label:'成片自带图'},{value:'library',label:'图片库现成封面'},{value:'template',label:'模板合成'}]" />
        <p v-if="method === 'output'" class="batch-cover-rule">自动取每条成片自带封面图，并按平台比例居中裁齐。</p>
        <p v-else-if="method === 'library'" class="batch-cover-rule">按类目优先匹配同比例封面，缺少时从图片库选图居中裁切。</p>
        <template v-else-if="method === 'template'">
          <p class="batch-cover-rule">按下方模板与每条候选的封面短标题批量合成封面。</p>
          <div v-for="profile in profiles" :key="profile.key" class="batch-cover-row">
            <h4>{{ profile.label }}</h4>
            <PublishingCoverEditor :config="configs[profile.key]" :aspect="profile.aspect" :category="rows[0]?.category_id"
              batch-settings template-only group-name="batch-cover" @update:config="configs[profile.key] = $event" />
          </div>
        </template>
      </template>
      <template v-else>
        <p class="batch-muted">按表格顺序为 {{ rows.length }} 条候选错峰设置平台公开时间。</p>
        <ResourceForm @submit="submit">
          <t-form-item label="开始时间（北京时间）" required-mark>
            <ResourceDateTime v-model:value="start" aria-label="开始时间（北京时间）"
              :aria-describedby="scheduleErrors.start ? 'batch-schedule-start-error' : undefined"
              :aria-invalid="scheduleErrors.start ? true : undefined" @change="scheduleErrors = {}" />
            <FormError id="batch-schedule-start-error" :message="scheduleErrors.start" />
          </t-form-item>
          <t-form-item label="结束时间（北京时间）" required-mark>
            <ResourceDateTime v-model:value="end" aria-label="结束时间（北京时间）"
              :aria-describedby="scheduleErrors.end ? 'batch-schedule-end-error' : undefined"
              :aria-invalid="scheduleErrors.end ? true : undefined" @change="scheduleErrors = {}" />
            <FormError id="batch-schedule-end-error" :message="scheduleErrors.end" />
          </t-form-item>
        </ResourceForm>
      </template>
      <t-checkbox v-model="overwrite">覆盖已有{{ mode === 'ai' ? '文案' : mode === 'cover' ? '封面' : '定时' }}</t-checkbox>
    </div>
    <template #footer>
      <t-button theme="default" variant="base" @click="close">取消</t-button>
      <t-button theme="primary" :disabled="!canRun" @click="submit">{{ mode === 'ai' ? '生成文案' : mode === 'cover' ? '配封面' : '保存' }}</t-button>
    </template>
  </ResourceOverlay>
</template>

<style scoped>
.batch-action-run-error { margin-bottom: 12px; }
.batch-cover-rule { margin: 0; padding: 10px 12px; border-radius: 6px; background: var(--wt-color-bg-subtle, #f6f8fb); color: var(--wt-text-secondary); font-size: 13px; }
</style>
