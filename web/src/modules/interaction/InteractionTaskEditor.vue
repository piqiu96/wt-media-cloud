<script setup>
import { computed, ref, watch } from 'vue';
import { createWorkClient } from '../../shared/api/work.js';
import FormError from '../../shared/ui/feedback/FormError.vue';
import FeedbackAlert from '../../shared/ui/feedback/FeedbackAlert.vue';
import { feedback } from '../../shared/ui/feedback/index.js';
import ResourceOverlay from '../../shared/ui/resource/ResourceOverlay.vue';
import ResourceForm from '../../shared/ui/resource/ResourceForm.vue';
import { canRunLocalAgent } from '../../utils.js';
import { platformLabel } from '../../shared/utils/platforms.js';
import TemplateDrawer from './TemplateDrawer.vue';
import { vField } from './CommentsField.js';
import {
  buildInteractionInput, createInteractionTaskClient, interactionActionLabels, interactionLimits, interactionPlatforms,
  interactionTaskActions, isAuthorAction, producesComment, targetsExistingComment, workInteractionReason,
} from './InteractionTask.js';

const props = defineProps({ visible: Boolean, task: Object, work: Object, actor: Object });
const emit = defineEmits(['update:visible', 'saved']);
const client = createInteractionTaskClient(), workClient = createWorkClient();
const busy = ref(false), error = ref(''), submitted = ref(false);
const draft = ref(null), pinFirstComment = ref(false);
const templateStep = ref(null);
const workOptions = ref([]), workLoading = ref(false), workError = ref('');
let requestKey, submittedPayload, keySequence = 0;
let workSequence = 0;
const id = () => ++keySequence;
const newStep = (action = 'first_comment', params = {}) => ({ key: id(), action, params: { ...params } });
const newItem = (workID = '', actions = [newStep()], platform = '') => ({ key: id(), work_id: workID, actions, platform });
const actionOptions = Object.entries(interactionActionLabels).map(([value, label]) => ({ value, label }));
const title = computed(() => props.work ? '发首评/置顶' : props.task ? '编辑互动任务' : '新增互动任务');
const nameError = computed(() => {
  if (!submitted.value) return '';
  const name = draft.value?.name.trim();
  if (!name) return '请输入任务名称';
  return [...name].length > interactionLimits.name ? `任务名称最多 ${interactionLimits.name} 个字符` : '';
});
const intervalError = computed(() => {
  const value = draft.value?.interval_seconds;
  return submitted.value && (!Number.isInteger(value) || value < 0 || value > interactionLimits.interval)
    ? `请输入 0 至 ${interactionLimits.interval} 的整数` : '';
});
const firstCommentError = computed(() => {
  if (!props.work || !submitted.value) return '';
  const content = draft.value.items[0].actions[0].params.content?.trim();
  if (!content) return '请输入评论正文';
  return [...content].length > interactionLimits.content ? `评论正文最多 ${interactionLimits.content} 个字符` : '';
});
function newRequestKey() {
  return globalThis.crypto.randomUUID?.() ?? Array.from(globalThis.crypto.getRandomValues(new Uint8Array(16)), byte => byte.toString(16).padStart(2, '0')).join('');
}
watch(() => props.visible, visible => {
  workSequence++;
  if (!visible) return;
  const { task, work } = props;
  draft.value = {
    name: task?.name ?? (work ? `首评 · 作品 ${work.id}` : ''),
    interval_seconds: task?.interval_seconds ?? 10,
    items: task ? (task.items || []).map(item => newItem(item.work_id, (item.actions || []).map(step => newStep(step.action, step.params)), task.platform)) : [newItem(work?.id)],
  };
  workOptions.value = [];
  workLoading.value = false;
  workError.value = '';
  templateStep.value = null;
  pinFirstComment.value = false;
  submitted.value = false;
  error.value = '';
  requestKey = newRequestKey();
  submittedPayload = undefined;
  if (!work) void searchWorks();
}, { immediate: true });

async function searchWorks(search = '') {
  const sequence = ++workSequence;
  workLoading.value = true;
  workError.value = '';
  try {
    const data = await workClient.list({ search: search.trim(), page: 1, page_size: 20 });
    if (sequence !== workSequence) return;
    workOptions.value = data.items.filter(work => interactionPlatforms.includes(work.platform)).map(work => ({
      label: `${work.title || `作品 ${work.id}`} · ${platformLabel(work.platform)}`,
      value: work.id, platform: work.platform, disabled: Boolean(workInteractionReason(work, props.actor)),
    }));
  } catch (e) {
    if (sequence === workSequence) workError.value = e.message;
  } finally {
    if (sequence === workSequence) workLoading.value = false;
  }
}
function optionsFor(item) {
  if (!item.work_id || workOptions.value.some(option => option.value === item.work_id)) return workOptions.value;
  return [{ label: item.workLabel || `作品 ${item.work_id}`, value: item.work_id }, ...workOptions.value];
}
function selectWork(item, workID) {
  const choice = workOptions.value.find(option => option.value === workID);
  item.work_id = workID || '';
  item.platform = choice?.platform || '';
  item.workLabel = choice?.label;
}
function actionsFor(item, selected) {
  return actionOptions.filter(option => option.value === selected || item.platform !== 'baidu' || !isAuthorAction(option.value));
}
function changeAction(item, index, action) {
  const step = item.actions[index];
  step.action = action;
  step.params = {};
  if (producesComment(action)) return;
  for (const later of item.actions.slice(index + 1)) {
    if (later.params.target_from_step === index + 1) delete later.params.target_from_step;
  }
}
function removeStep(item, index) {
  item.actions.splice(index, 1);
  const removed = index + 1;
  for (const step of item.actions) {
    const from = step.params.target_from_step;
    if (from === removed) delete step.params.target_from_step;
    else if (from > removed) step.params.target_from_step--;
  }
}
function targetOptions(item, index) {
  return [{ label: '已有评论', value: 0 }, ...item.actions.slice(0, index).flatMap((step, offset) =>
    producesComment(step.action) ? [{ label: `步骤 ${offset + 1} · ${interactionActionLabels[step.action]}`, value: offset + 1 }] : [],
  )];
}
function changeTarget(step, from) {
  delete step.params.target_comment_id;
  if (from) step.params.target_from_step = from;
  else delete step.params.target_from_step;
}
function insertTemplate(template) {
  const step = templateStep.value;
  if (!step) return;
  step.params.content = [step.params.content, template.content].filter(Boolean).join('\n');
  templateStep.value = null;
}
async function validateWorks(input) {
  const ids = [...new Set(input.items.map(item => item.work_id))];
  const works = await Promise.all(ids.map(workID => workClient.get(workID)));
  for (const work of works) {
    const reason = workInteractionReason(work, props.actor);
    if (reason) throw new Error(`作品 ${work.id}：${reason}`);
    if (!interactionPlatforms.includes(work.platform)) throw new Error(`作品 ${work.id} 的平台暂不支持互动任务`);
  }
  if (new Set(works.map(work => work.platform)).size > 1) throw new Error('同一任务内请选择同一平台的作品');
  if (works[0]?.platform === 'baidu' && input.items.some(item => item.actions.some(step => isAuthorAction(step.action)))) {
    throw new Error('百度作品暂不支持点赞或收藏');
  }
}
async function save() {
  if (busy.value || templateStep.value || !canRunLocalAgent(props.actor)) return;
  if (props.task && !interactionTaskActions(props.task, props.actor).some(action => action.key === 'edit' && !action.disabled)) return;
  submitted.value = true;
  error.value = '';
  if (nameError.value || intervalError.value || firstCommentError.value) return;
  busy.value = true;
  let creating = false;
  try {
    const source = draft.value;
    const input = props.work && pinFirstComment.value ? {
      ...source,
      items: [{ ...source.items[0], actions: [...source.items[0].actions, { action: 'pin', params: { target_from_step: 1 } }] }],
    } : source;
    const payload = buildInteractionInput(input, requestKey, props.task?.revision);
    const signature = JSON.stringify({ ...payload, request_key: undefined });
    await validateWorks(payload);
    // 同一份草稿重试沿用请求键，避免首次保存应答丢失后生成第二条任务。
    if (submittedPayload && submittedPayload !== signature) {
      throw new Error('保存结果待确认，请恢复上次提交的内容后重试，或到互动任务核对后重新打开表单');
    }
    creating = !props.task;
    if (creating) {
      submittedPayload = signature;
    }
    const saved = creating ? await client.create(payload) : await client.update(props.task.id, payload);
    feedback.toast.success('已保存互动任务');
    emit('saved', saved);
    emit('update:visible', false);
  } catch (e) {
    if (creating && [400, 401, 403, 404, 422].includes(e.status)) submittedPayload = undefined;
    error.value = e.message;
  } finally {
    busy.value = false;
  }
}
</script>

<template>
  <ResourceOverlay :visible="visible" :kind="work ? 'dialog' : 'drawer'" :title="title" :busy="busy || Boolean(templateStep)" form-actions
    @update:visible="emit('update:visible', $event)">
    <template #alert><FeedbackAlert v-if="error" theme="error" :message="error" /></template>
    <ResourceForm v-if="draft" class="interaction-task-fields" @submit="save">
      <template v-if="work">
        <p class="interaction-task-work">{{ work.title || `作品 ${work.id}` }}</p>
        <t-form-item required-mark>
          <template #label><span class="interaction-task-label">评论正文
            <t-button theme="primary" variant="text" size="small" aria-label="选用评论模板" :disabled="busy"
              @click="templateStep = draft.items[0].actions[0]">选用评论模板</t-button>
          </span></template>
          <t-textarea v-model="draft.items[0].actions[0].params.content" :disabled="busy" v-field="{ label: '评论正文', errorId: firstCommentError ? 'interaction-first-comment-error' : '' }" />
          <FormError id="interaction-first-comment-error" :message="firstCommentError" />
        </t-form-item>
        <t-checkbox v-model="pinFirstComment" :disabled="busy">同时置顶</t-checkbox>
      </template>
      <template v-else>
        <div class="interaction-task-basics">
          <t-form-item label="任务名称" required-mark>
            <t-input v-model="draft.name" :disabled="busy" v-field="{ label: '任务名称', errorId: nameError ? 'interaction-name-error' : '' }" />
            <FormError id="interaction-name-error" :message="nameError" />
          </t-form-item>
          <t-form-item label="明细间隔（秒）" required-mark>
            <t-input-number v-model="draft.interval_seconds" theme="normal" :min="0" :max="interactionLimits.interval" :step="1"
              :disabled="busy" v-field="{ label: '明细间隔（秒）', errorId: intervalError ? 'interaction-interval-error' : '' }" />
            <FormError id="interaction-interval-error" :message="intervalError" />
          </t-form-item>
        </div>
        <section v-for="(item, itemIndex) in draft.items" :key="item.key" class="interaction-task-item">
          <header class="interaction-task-heading">
            <strong>明细 {{ itemIndex + 1 }}</strong>
            <t-button v-if="draft.items.length > 1" variant="text" theme="danger" :disabled="busy"
              @click="draft.items.splice(itemIndex, 1)">删除</t-button>
          </header>
          <t-form-item label="作品" required-mark>
            <t-select :value="item.work_id" remote filterable clearable :options="optionsFor(item)" :disabled="busy" :loading="workLoading"
              placeholder="输入作品名称或 ID" v-field="{ label: `明细 ${itemIndex + 1} 作品`, errorId: workError ? `interaction-work-${item.key}-error` : '' }"
              @search="searchWorks" @change="selectWork(item, $event)" />
            <FormError v-if="workError" :id="`interaction-work-${item.key}-error`" :message="workError" />
          </t-form-item>
          <section v-for="(step, index) in item.actions" :key="step.key" class="interaction-task-step">
            <header class="interaction-task-heading">
              <strong>步骤 {{ index + 1 }}</strong>
              <t-button v-if="item.actions.length > 1" variant="text" theme="danger" :disabled="busy"
                @click="removeStep(item, index)">删除</t-button>
            </header>
            <t-form-item label="动作" required-mark>
              <t-select :value="step.action" :options="actionsFor(item, step.action)" :disabled="busy" v-field="{ label: `步骤 ${index + 1} 动作` }"
                @change="changeAction(item, index, $event)" />
            </t-form-item>
            <t-form-item v-if="producesComment(step.action)" required-mark>
              <template #label><span class="interaction-task-label">评论正文
                <t-button theme="primary" variant="text" size="small" aria-label="选用评论模板" :disabled="busy"
                  @click="templateStep = step">选用评论模板</t-button>
              </span></template>
              <t-textarea v-model="step.params.content" :disabled="busy" v-field="{ label: `步骤 ${index + 1} 评论正文` }" />
            </t-form-item>
            <template v-if="targetsExistingComment(step.action)">
              <t-form-item v-if="targetOptions(item, index).length > 1" label="目标评论">
                <t-select :value="step.params.target_from_step || 0" :options="targetOptions(item, index)" :disabled="busy"
                  v-field="{ label: `步骤 ${index + 1} 目标评论` }" @change="changeTarget(step, $event)" />
              </t-form-item>
              <t-form-item v-if="!step.params.target_from_step" label="平台评论 ID" required-mark>
                <t-input v-model="step.params.target_comment_id" :disabled="busy" v-field="{ label: `步骤 ${index + 1} 平台评论 ID` }" />
              </t-form-item>
            </template>
          </section>
          <t-button class="interaction-task-add-step" theme="primary" variant="text" size="small"
            :disabled="busy || item.actions.length >= interactionLimits.steps" @click="item.actions.push(newStep())">+ 添加步骤</t-button>
        </section>
        <t-button variant="dashed" block :disabled="busy || draft.items.length >= interactionLimits.items"
          @click="draft.items.push(newItem())">+ 添加明细</t-button>
      </template>
    </ResourceForm>
    <template #footer>
      <t-button theme="default" variant="outline" :disabled="busy" @click="emit('update:visible', false)">取消</t-button>
      <t-button :loading="busy" :disabled="busy" @click="save">保存</t-button>
    </template>
  </ResourceOverlay>
  <TemplateDrawer v-if="visible && templateStep" :visible="true" :actor="actor"
    :template-type="templateStep.action === 'reply' ? 'reply' : 'first_comment'"
    @update:visible="show => { if (!show) templateStep = null }" @select="insertTemplate" />
</template>

<style scoped>
.interaction-task-fields, .interaction-task-item, .interaction-task-step { display: grid; gap: 16px; }
.interaction-task-basics { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 16px; }
.interaction-task-fields :deep(.t-form__item) { margin-bottom: 0; }
.interaction-task-item { background: var(--wt-bg-card); border: 1px solid var(--wt-border); border-radius: 8px; padding: 16px; }
.interaction-task-step { background: var(--wt-color-bg-subtle); border-radius: 6px; padding: 12px; }
.interaction-task-heading, .interaction-task-label { display: flex; align-items: center; justify-content: space-between; gap: 8px; }
.interaction-task-label { display: inline-flex; width: calc(100% - 12px); white-space: nowrap; }
.interaction-task-add-step { justify-self: start; }
.interaction-task-work { margin: 0; overflow-wrap: anywhere; }
@media (max-width: 560px) {
  .interaction-task-basics { grid-template-columns: minmax(0, 1fr); }
}
</style>
