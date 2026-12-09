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
import PublishingCoverPanel from "./PublishingCoverPanel.vue";
import { coverConfigFromReference, coverMatchesProfile, coverReference, coverRenderInput, coverResultMatches, emptyCoverConfig } from "../coverPreparation.js";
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
  hasNext: Boolean,
});
const emit = defineEmits(["close", "edit", "recipe", "cover", "schedule", "save"]);
const coverBusy = ref(false);
const locked = computed(() => props.disabled || coverBusy.value);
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
function save(advance = false) {
  if (locked.value) return;
  try {
    const time = schedule.value === publicationScheduleInput(props.row.scheduled_publish_at)
      ? props.row.scheduled_publish_at || null
      : publicationScheduleUTC(schedule.value);
    if (time && time !== props.row.scheduled_publish_at && Date.parse(time) <= Date.now()) throw new Error('请选择未来的发布时间');
    scheduleError.value = '';
    emit('schedule', time);
    emit('save', advance);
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

const configs = computed(() => Object.fromEntries(coverProfiles.value.map(profile => {
  const saved = props.row.content[profile.render];
  const recipe = props.recipes[profile.key] || (saved ? coverConfigFromReference(saved) : emptyCoverConfig());
  return [profile.key, { ...recipe, title: props.row.cover_title || "" }];
})));
const selectedCovers = computed(() => Object.fromEntries(coverProfiles.value.flatMap(profile => {
  const fileId = props.row.content[profile.file];
  if (!fileId || fileId === "0") return [];
  const resource = props.covers[profile.key];
  return [[profile.key, resource?.fileId === fileId ? resource : { fileId }]];
})));
function setRecipe(profile, config) {
  if (config.title !== (props.row.cover_title || "")) emit("edit", { cover_title: config.title });
  emit("recipe", profile.key, config);
}
function selectCover(profile, file) {
  if (coverMatchesProfile(file, profile, props.platform)) {
    error.value = "";
    emit("cover", profile, file, undefined);
  } else {
    error.value = "封面与发布规格不符";
  }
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
  <ResourceOverlay form-actions :visible="true" kind="drawer" :width="800" title="编辑发布内容" :busy="saving || coverBusy"
    @update:visible="!$event && emit('close')">
    <template #alert>
      <FeedbackAlert v-if="saveError || error" theme="error" :message="[saveError, error].filter(Boolean).join('；')" />
    </template>
    <div class="batch-stack">
      <div class="batch-content-source"><div><small>发布账号</small><strong>{{accountName}}</strong><span>{{platform === 'bilibili' ? 'B站' : '百家号'}}</span></div><div><small>发布成片</small><strong :title="outputName">{{outputName}}</strong><span>成片 ID：{{row.composite_output_id}}</span></div></div>
      <ResourceSection title="文案与创作声明">
        <template #actions><PublicationContentGenerator :context="generationContext" :values="values" :output-name="outputName" :category-name="categoryName" :template="Object.values(configs).some(config => config.method === 'template')" :disabled="locked" @adopt="adopt" /></template>
        <BilibiliContentFields v-if="platform === 'bilibili'" :content="row.content" :disabled="locked" @patch="emit('edit', $event)" />
        <div v-else class="batch-form-grid">
          <label class="batch-form-wide">发布文案
            <t-textarea :value="row.content.description || ''" :maxlength="50" aria-label="发布文案" :disabled="locked"
              @change="emit('edit', { description: $event })" />
          </label>
          <label>话题<t-input :value="row.content.topics || ''" :maxlength="50" aria-label="话题" :disabled="locked"
            @change="emit('edit', { topics: $event })" /></label>
          <small class="batch-form-wide" :class="publicationTextLength(row.content.description,row.content.topics)>50 ? 'batch-text-error' : 'batch-muted'" role="status">文案和话题合计 {{ publicationTextLength(row.content.description, row.content.topics) }}/50 字（含分隔空格） · {{publicationTextLength(row.content.description,row.content.topics)>50 ? '已超出，请缩短后确认' : '剩余 '+(50-publicationTextLength(row.content.description,row.content.topics))+' 字'}}</small>
          <label>创作声明
            <t-select :value="row.content.declaration || ''" :options="[{ label: '无需声明', value: '无需声明' }]"
              clearable placeholder="按内容事实选择" aria-label="创作声明" :disabled="locked"
              @change="emit('edit', { declaration: $event || '' })" />
          </label>
        </div>
      </ResourceSection>
      <ResourceSection title="封面">
        <PublishingCoverPanel :profiles="coverProfiles" :platform="platform" :configs="configs" :covers="selectedCovers"
          :output="output" :category="row.category_id" :draft-key="draftKey" :disabled="disabled" :group-name="row.row_key"
          @update:config="setRecipe" @selected="selectCover" @rendered="applyArtwork" @busy-change="coverBusy = $event" />
      </ResourceSection>
      <ResourceForm @submit="save()">
        <t-form-item label="平台定时发布时间（北京时间）">
          <ResourceDateTime v-model:value="schedule" :disabled="locked" aria-label="平台定时发布时间（北京时间）"
            :aria-describedby="scheduleError ? 'candidate-schedule-error' : 'candidate-schedule-hint'"
            :aria-invalid="scheduleError ? true : undefined" @change="scheduleError = ''" />
          <FormError id="candidate-schedule-error" :message="scheduleError" />
          <small v-if="!scheduleError" id="candidate-schedule-hint" class="batch-muted">留空即立即公开</small>
        </t-form-item>
      </ResourceForm>
      <small v-if="check && check.field !== 'confirmation'" class="batch-muted">{{ check.message }}</small>
    </div>
    <template #footer>
      <t-button theme="default" :disabled="saving || coverBusy" @click="emit('close')">取消</t-button>
      <t-button :theme="hasNext ? 'default' : 'primary'" :loading="saving && !hasNext" :disabled="locked" @click="save()">保存</t-button>
      <t-button v-if="hasNext" theme="primary" :loading="saving" :disabled="locked" @click="save(true)">保存并下一条</t-button>
    </template>
  </ResourceOverlay>
</template>
