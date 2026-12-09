<script setup>
import { computed, ref } from "vue";
import ResourceDateTime from "../../../shared/ui/resource/ResourceDateTime.vue";
import ResourceForm from "../../../shared/ui/resource/ResourceForm.vue";
import ResourceOverlay from "../../../shared/ui/resource/ResourceOverlay.vue";
import ResourceSection from "../../../shared/ui/resource/ResourceSection.vue";
import FeedbackAlert from "../../../shared/ui/feedback/FeedbackAlert.vue";
import FormError from "../../../shared/ui/feedback/FormError.vue";
import PublicationContentGenerator from "./PublicationContentGenerator.vue";
import BilibiliContentFields from "./BilibiliContentFields.vue";
import PublishingCoverEditor from "./PublishingCoverEditor.vue";
import PublishingResourcePicker from "./PublishingResourcePicker.vue";
import { createFilesClient } from "../../../shared/api/files.js";
import { coverConfigFromReference, coverMatchesProfile, coverReference, coverRenderInput, coverResultMatches, emptyCoverConfig, publicationCoverSlot } from "../coverPreparation.js";
import { generationPatch, generationValues, platformCoverProfiles } from "../platformContent.js";
import { publicationScheduleInput, publicationScheduleUTC } from '../dateTime.js';
import { contentIssue, publicationTextLength } from "../eligibility.js";

const props = defineProps({
  row: { type: Object, required: true },
  output: Object,
  outputName: String,
  categoryName: String,
  accountName: String,
  platform: String,
  draftKey: { type: String, required: true },
  recipes: { type: Object, required: true },
  covers: { type: Object, required: true },
  disabled: Boolean,
  saving: Boolean,
  saveError: String,
});
const emit = defineEmits(["close", "edit", "recipe", "cover", "schedule", "save"]);
const files = createFilesClient();
const selection = ref(null);
const error = ref("");
const schedule = ref(publicationScheduleInput(props.row.scheduled_publish_at));
const scheduleError = ref('');
const coverProfiles = computed(() => platformCoverProfiles(props.platform));
const values = computed(() => generationValues(props.platform, props.row.content, props.row.cover_title || ''));
const check = computed(() => contentIssue({ ...props.row, platform: props.platform, content: {
  ...props.row.content,
  description: props.row.content.description || "",
  cover_file_id: props.row.content.cover_file_id === "0" ? "" : props.row.content.cover_file_id,
  portrait_cover_file_id: props.row.content.portrait_cover_file_id === "0" ? "" : props.row.content.portrait_cover_file_id,
} }));
function save() {
  try {
    const time = publicationScheduleUTC(schedule.value);
    if (time && time !== props.row.scheduled_publish_at && Date.parse(time) <= Date.now()) throw new Error('请选择未来的发布时间');
    scheduleError.value = '';
    emit('schedule', time);
    emit('save');
  } catch (failure) { scheduleError.value = failure.message; }
}
function adopt(field, value) {
  try { emit('edit', generationPatch(props.platform, props.row.content, field, value)); error.value = ''; }
  catch (failure) { error.value = failure.message; }
}
const generationContext = computed(() => ({
  rowKey: props.row.row_key, platform: props.platform, categoryId: props.row.category_id,
  outputId: props.row.composite_output_id, identityKey: props.row.input_revision,
}));

function url(file) {
  try { return files.resourceURL(file); } catch { return undefined; }
}
const configs = computed(() => Object.fromEntries(coverProfiles.value.map(profile => {
  const saved = props.row.content[profile.render];
  const recipe = props.recipes[profile.key] || (saved ? coverConfigFromReference(saved) : emptyCoverConfig());
  return [profile.key, { ...recipe, title: props.row.cover_title || "" }];
})));
function setRecipe(profile, config) {
  if (config.title !== (props.row.cover_title || "")) emit("edit", { cover_title: config.title });
  emit("recipe", profile.key, config);
}
function useOutput(profile) {
  const thumbnail = props.output?.thumbnail;
  if (thumbnail?.file_id && coverMatchesProfile({ ...thumbnail, format: "png" }, profile, props.platform)) {
    emit("cover", profile, thumbnail, undefined);
  }
}
function selectedImage(file) {
  if (!selection.value || !coverMatchesProfile(file,selection.value,props.platform)) return;
  emit("cover", selection.value, { ...file, file_id: file.id }, undefined);
  selection.value = null;
}
function matchesCurrentRender(profile, result) {
  const config = configs.value[profile.key];
  if (config.method !== "template" || !result || !coverMatchesProfile(result.file,profile,props.platform)) return false;
  try {
    return coverResultMatches(result, coverRenderInput(config, props.output, result.row_key, result.input_revision));
  } catch {
    return false;
  }
}
function applyArtwork(profile, result) {
  if (props.disabled || !matchesCurrentRender(profile, result)) {
    error.value = "封面产物与当前规格不符，请重新生成";
    return;
  }
  error.value = "";
  emit("cover", profile, result.file, coverReference(result));
}
</script>

<template>
  <ResourceOverlay form-actions :visible="true" :width="960" title="编辑发布内容" :busy="saving"
    @update:visible="!$event && emit('close')">
    <template #alert>
      <FeedbackAlert v-if="saveError || error" theme="error" :message="[saveError, error].filter(Boolean).join('；')" />
    </template>
    <div class="batch-stack">
      <div class="batch-content-source"><div><small>发布账号</small><strong>{{accountName}}</strong><span>{{platform === 'bilibili' ? 'B站' : '百家号'}}</span></div><div><small>发布成片</small><strong :title="outputName">{{outputName}}</strong><span>成片 ID：{{row.composite_output_id}}</span></div></div>
      <ResourceSection title="文案与创作声明" class="candidate-copy-section">
        <template #title-extra><PublicationContentGenerator :context="generationContext" :values="values" :output-name="outputName" :category-name="categoryName" :template="Object.values(configs).some(config => config.method === 'template')" :disabled="disabled" @adopt="adopt" /></template>
        <BilibiliContentFields v-if="platform === 'bilibili'" :content="row.content" :disabled="disabled" @patch="emit('edit', $event)" />
        <div v-else class="batch-form-grid">
          <label class="batch-form-wide">发布文案
            <t-textarea :value="row.content.description || ''" :maxlength="50" aria-label="发布文案" :disabled="disabled"
              @change="emit('edit', { description: $event })" />
          </label>
          <label>话题<t-input :value="row.content.topics || ''" :maxlength="50" aria-label="话题" :disabled="disabled"
            @change="emit('edit', { topics: $event })" /></label>
          <label>封面短标题<t-input :value="row.cover_title || ''" :maxlength="100" aria-label="封面短标题" :disabled="disabled"
            @change="emit('edit', { cover_title: $event })" /></label>
          <small class="batch-form-wide" :class="publicationTextLength(row.content.description,row.content.topics)>50 ? 'batch-text-error' : 'batch-muted'" role="status">文案和话题合计 {{ publicationTextLength(row.content.description, row.content.topics) }}/50 字（含分隔空格） · {{publicationTextLength(row.content.description,row.content.topics)>50 ? '已超出，请缩短后确认' : '剩余 '+(50-publicationTextLength(row.content.description,row.content.topics))+' 字'}}</small>
          <label>创作声明
            <t-select :value="row.content.declaration || ''" :options="[{ label: '无需声明', value: '无需声明' }]"
              clearable placeholder="按内容事实选择" aria-label="创作声明" :disabled="disabled"
              @change="emit('edit', { declaration: $event || '' })" />
          </label>
        </div>
        <label v-if="platform === 'bilibili'">封面短标题<t-input :value="row.cover_title || ''" :maxlength="100" aria-label="封面短标题" :disabled="disabled" @change="emit('edit', { cover_title: $event })" /></label>
      </ResourceSection>
      <ResourceSection title="封面">
        <div v-for="profile in coverProfiles" :key="profile.key" class="batch-cover-row">
          <h4>{{ profile.label }}</h4>
          <div class="batch-cover-panes">
            <div class="batch-cover-figure">
              <img v-if="url(covers[profile.key]?.fileId === row.content[profile.file] ? covers[profile.key] : null)" :src="url(covers[profile.key]?.fileId === row.content[profile.file] ? covers[profile.key] : null)" :alt="`已采用${profile.label}`" />
              <p v-else class="batch-muted">{{ row.content[profile.file] && row.content[profile.file] !== "0" ? "已选择封面，预览暂不可用" : "未选择封面" }}</p>
            </div>
            <PublishingCoverEditor :config="configs[profile.key]" :aspect="profile.aspect" :output="output"
              :category="row.category_id" :disabled="disabled" :group-name="row.row_key"
              :draft-key="draftKey" :slot="publicationCoverSlot(platform, profile)"
              @update:config="setRecipe(profile, $event)" @rendered="applyArtwork(profile, $event)"
              @use-output="useOutput(profile)" @choose-image="selection = profile" />
          </div>
        </div>
      </ResourceSection>
      <ResourceForm @submit="save">
        <t-form-item label="平台定时发布时间（北京时间）">
          <ResourceDateTime v-model:value="schedule" :disabled="disabled" aria-label="平台定时发布时间（北京时间）"
            :aria-describedby="scheduleError ? 'candidate-schedule-error' : 'candidate-schedule-hint'"
            :aria-invalid="scheduleError ? true : undefined" @change="scheduleError = ''" />
          <FormError id="candidate-schedule-error" :message="scheduleError" />
          <small v-if="!scheduleError" id="candidate-schedule-hint" class="batch-muted">留空即立即公开</small>
        </t-form-item>
      </ResourceForm>
      <small v-if="check && check.field !== 'confirmation'" class="batch-muted">{{ check.message }}</small>
    </div>
    <template #footer>
      <t-button variant="outline" :disabled="saving" @click="emit('close')">取消</t-button>
      <t-button theme="primary" :loading="saving" :disabled="disabled" @click="save">保存</t-button>
    </template>
  </ResourceOverlay>
  <PublishingResourcePicker v-if="selection" visible kind="image" :platform="platform" :category="row.category_id" :aspect="selection.aspect"
    @selected="selectedImage" @update:visible="selection = null" />
</template>
<style scoped>
.candidate-copy-section :deep(.resource-section__header h3) { width:100%; }
.candidate-copy-section :deep(.publication-copy-trigger) { margin-left:auto; }
</style>
