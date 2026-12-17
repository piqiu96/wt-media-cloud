<script setup>
import { computed, ref, watch } from "vue";
import { PublicationStatus } from "../status.js";
import { publicationPublishedUTC, publicationScheduleInput } from "../dateTime.js";
import ResourceDateTime from "../../../shared/ui/resource/ResourceDateTime.vue";
import ResourceForm from "../../../shared/ui/resource/ResourceForm.vue";
import ResourceOverlay from "../../../shared/ui/resource/ResourceOverlay.vue";
import FeedbackAlert from "../../../shared/ui/feedback/FeedbackAlert.vue";
import FormError from "../../../shared/ui/feedback/FormError.vue";

const props = defineProps({
  visible: Boolean,
  task: Object,
  busy: Boolean,
  error: String,
  management: Boolean,
});
const emit = defineEmits(["update:visible", "submit"]);
const conclusion = ref(PublicationStatus.Published);
const receipt = ref("");
const workUrl = ref("");
const publishedTime = ref("");
const note = ref("");
const fieldError = ref({});
const isWaitingPublic = computed(() => [PublicationStatus.Reviewing, PublicationStatus.Scheduled].includes(props.task?.status));
const supplement = computed(() => props.management && isWaitingPublic.value);
const conclusions = computed(() => {
  if (supplement.value) return [{ label: "已公开", value: PublicationStatus.Published }];
  if (isWaitingPublic.value) {
    return [
      { label: "已公开", value: PublicationStatus.Published },
      { label: "未发布", value: PublicationStatus.Failed },
    ];
  }
  return [
    { label: "已公开", value: PublicationStatus.Published },
    { label: "仍在审核", value: PublicationStatus.Reviewing },
    { label: "未发布", value: PublicationStatus.Failed },
  ];
});
watch(() => [props.visible, props.task?.id], () => {
  if (!props.visible) return;
  const now = new Date();
  conclusion.value = PublicationStatus.Published;
  publishedTime.value = `${publicationScheduleInput(now)}:${now.toISOString().slice(17, 19)}`;
  workUrl.value = props.task?.suggested_work_url || "";
  receipt.value = props.task?.platform_submission_id || "";
  note.value = "";
  fieldError.value = {};
}, { immediate: true });

function submit() {
  if (props.busy || !props.task?.current_attempt_id || props.management && (!supplement.value || conclusion.value !== PublicationStatus.Published)) return;
  fieldError.value = {};
  const input = {
    attempt_id: props.task.current_attempt_id,
    expected_revision: props.task.revision,
    conclusion: conclusion.value,
    evidence: { platform_uid: props.task.platform_account_uid },
  };
  if (note.value.trim()) input.evidence.basis = note.value.trim();
  if (conclusion.value === PublicationStatus.Reviewing) {
    const value = props.task.platform_submission_id || receipt.value.trim();
    if (/^[1-9][0-9]{0,254}$/.test(value)) input.platform_submission_id = value;
    else if (/^https:\/\//.test(value)) input.target_url = value;
    else fieldError.value.receipt = "请输入稿件链接或回执 ID";
  }
  if (conclusion.value === PublicationStatus.Published) {
    input.work_url = workUrl.value.trim();
    if (!/^https:\/\//.test(input.work_url)) fieldError.value.work = "请输入作品链接";
    try {
      input.published_at = publicationPublishedUTC(publishedTime.value);
    } catch (e) {
      fieldError.value.time = e.message;
    }
  }
  if (!Object.keys(fieldError.value).length) emit("submit", input);
}
</script>

<template>
  <ResourceOverlay form-actions :visible="visible" title="补录结果" :width="520" :busy="busy"
    @update:visible="emit('update:visible', $event)">
    <template #alert><FeedbackAlert v-if="error && !Object.keys(fieldError).length" theme="error" :message="error" /></template>
    <ResourceForm @submit="submit">
      <t-form-item label="发布结果" required-mark>
        <t-select v-model="conclusion" aria-label="发布结果" :disabled="busy || supplement" :options="conclusions"
          @change="fieldError = {}" />
      </t-form-item>
      <template v-if="conclusion === PublicationStatus.Published">
        <t-form-item label="作品链接" required-mark>
          <div class="recovery-url-field">
            <t-input v-model="workUrl" aria-label="作品链接" :maxlength="2048" :disabled="busy"
              :aria-describedby="fieldError.work ? 'recovery-work-error' : undefined" @change="delete fieldError.work" />
            <a v-if="task?.preview_url" class="recovery-preview-link" :href="task.preview_url" target="_blank" rel="noopener noreferrer">打开原预览页</a>
          </div>
          <FormError id="recovery-work-error" :message="fieldError.work" />
        </t-form-item>
        <t-form-item label="发布时间" required-mark>
          <ResourceDateTime v-model:value="publishedTime" seconds :disabled="busy" aria-label="发布时间"
            :aria-describedby="fieldError.time ? 'recovery-time-error' : undefined" @change="delete fieldError.time" />
          <FormError id="recovery-time-error" :message="fieldError.time" />
        </t-form-item>
      </template>
      <t-form-item v-if="conclusion === PublicationStatus.Reviewing" label="稿件链接或回执 ID" required-mark>
        <t-input v-model="receipt" aria-label="稿件链接或回执 ID" :maxlength="2048" :disabled="busy"
          :readonly="!!task?.platform_submission_id" :aria-describedby="fieldError.receipt ? 'recovery-receipt-error' : undefined"
          @change="delete fieldError.receipt" />
        <FormError id="recovery-receipt-error" :message="fieldError.receipt" />
      </t-form-item>
      <t-form-item label="备注">
        <t-textarea v-model="note" aria-label="备注" :maxlength="2000" :autosize="{ minRows: 2, maxRows: 4 }"
          :disabled="busy" :placeholder="conclusion === PublicationStatus.Failed ? '选填：简述未发布原因' : '选填'" />
      </t-form-item>
    </ResourceForm>
    <template #footer>
      <t-button theme="default" variant="outline" :disabled="busy" @click="emit('update:visible', false)">取消</t-button>
      <t-button :loading="busy" @click="submit">保存</t-button>
    </template>
  </ResourceOverlay>
</template>

<style scoped>
.recovery-url-field { display: flex; flex-direction: column; gap: 6px; width: 100%; }
.recovery-preview-link { font-size: 13px; color: var(--wt-primary); text-decoration: none; align-self: flex-start; }
.recovery-preview-link:hover { text-decoration: underline; }
</style>
