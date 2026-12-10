<script setup>
import { computed, onBeforeUnmount, onMounted, ref } from 'vue';
import { createPublicationBatchClient } from '../../../shared/api/publication.js';
import { feedback } from '../../../shared/ui/feedback/index.js';
import FeedbackAlert from '../../../shared/ui/feedback/FeedbackAlert.vue';
import ResourceOverlay from '../../../shared/ui/resource/ResourceOverlay.vue';
import BatchCandidateEditor from '../../publication/components/BatchCandidateEditor.vue';
import { batchInput, editCandidate, emptyBatch, snapshot } from '../../publication/batchPreparation.js';
import { coverConfigFromReference, emptyCoverConfig } from '../../publication/coverPreparation.js';
import { platformCoverProfiles } from '../../publication/platformContent.js';
import { batchAccountName, batchOutputName, useBatchResourceCatalog } from '../../publication/useBatchResourceCatalog.js';

const props = defineProps({
  batchId: { type: String, required: true },
  initialOutputId: String,
  actor: { type: Object, required: true },
  categoryName: String,
});
const emit = defineEmits(['close', 'saved']);

const api = createPublicationBatchClient();
const catalog = useBatchResourceCatalog();
const loading = ref(true);
const loadError = ref('');
const saving = ref(false);
const saveError = ref('');
const batchDetail = ref(null);
const form = ref(null);
const coverFiles = ref({});
const recipes = ref({});
const editing = ref(null);
let disposed = false;

const rows = computed(() => form.value?.config?.candidates || []);
const coverProfiles = computed(() => form.value ? platformCoverProfiles(form.value.platform) : []);
const currentIndex = computed(() => rows.value.findIndex(row => row.row_key === editing.value?.row?.row_key));
const hasNext = computed(() => currentIndex.value >= 0 && currentIndex.value < rows.value.length - 1);
const activeOutput = computed(() => editing.value ? catalog.outputs.get(editing.value.row.composite_output_id) : null);
const activeAccountName = computed(() => editing.value ? batchAccountName(catalog.accounts.get(editing.value.row.media_account_id)) : '');
const activeOutputName = computed(() => editing.value ? batchOutputName(activeOutput.value) : '');

function hydrateCoverResources(configuration, resources = []) {
  const byID = new Map((resources || []).map(item => [String(item.file_id), item]));
  const profiles = platformCoverProfiles(configuration.platform);
  const next = {};
  for (const row of configuration.config.candidates || []) {
    const entry = {};
    for (const profile of profiles) {
      const id = String(row.content?.[profile.file] || '');
      const resource = byID.get(id);
      if (resource) entry[profile.key] = { ...resource, fileId: id };
    }
    next[row.row_key] = entry;
  }
  coverFiles.value = next;
}

function openRow(row) {
  if (!row) return;
  saveError.value = '';
  editing.value = {
    row: snapshot(row),
    recipes: snapshot(recipes.value[row.row_key] || {}),
    covers: { ...(coverFiles.value[row.row_key] || {}) },
    draftKey: crypto.randomUUID(),
  };
}

async function load() {
  loading.value = true;
  loadError.value = '';
  try {
    const value = await api.get(props.batchId);
    if (disposed) return;
    batchDetail.value = value;
    const configuration = emptyBatch(value);
    form.value = configuration;
    hydrateCoverResources(configuration, value.readiness?.cover_resources);
    await catalog.hydrate(configuration.config, { owner: props.actor.id, platform: configuration.platform });
    if (disposed) return;
    const target = configuration.config.candidates.find(row => String(row.composite_output_id) === String(props.initialOutputId))
      || configuration.config.candidates[0];
    if (!target) throw new Error('未找到可编辑的发布内容');
    openRow(target);
  } catch (error) {
    if (!disposed) loadError.value = error?.message || '读取发布内容失败';
  } finally {
    if (!disposed) loading.value = false;
  }
}

function editDraft(patch) {
  if (!editing.value || saving.value) return;
  editing.value.row = editCandidate(editing.value.row, patch, form.value.platform);
}

function storeRecipe(profileKey, config) {
  const draft = editing.value;
  if (!draft) return;
  const profile = coverProfiles.value.find(item => item.key === profileKey);
  if (!profile) return;
  const render = draft.row.content[profile.render];
  const old = draft.recipes[profileKey] || (render ? coverConfigFromReference(render) : emptyCoverConfig());
  draft.recipes[profileKey] = config;
  const basis = ({ title, ...settings }) => JSON.stringify(settings);
  if (render && basis(old) !== basis(config)) editDraft({ [profile.file]: undefined, [profile.render]: undefined });
}

function applyDraftCover(profile, file, render) {
  const id = String(file.file_id ?? file.id);
  if (!/^[1-9][0-9]*$/.test(id)) return;
  const patch = { [profile.file]: id, [profile.render]: render };
  if (render) patch.cover_title = render.title;
  editing.value.covers[profile.key] = { ...file, fileId: id };
  editDraft(patch);
}

function applyDraftSchedule(time) {
  if (!editing.value) return;
  editing.value.row = { ...editing.value.row, scheduled_publish_at: time || null };
}

async function saveDraft(advance = false) {
  if (!editing.value || !form.value || !batchDetail.value || saving.value) return;
  saving.value = true;
  saveError.value = '';
  try {
    const index = rows.value.findIndex(row => row.row_key === editing.value.row.row_key);
    if (index < 0) throw new Error('当前发布项已不存在，请关闭后重试');
    const updatedRow = {
      ...snapshot(editing.value.row),
      content: { ...snapshot(editing.value.row.content), confirmed: true },
    };
    const nextForm = snapshot(form.value);
    nextForm.config.candidates.splice(index, 1, updatedRow);
    const saved = await api.update(batchDetail.value.id, {
      ...batchInput(nextForm),
      name: nextForm.name.trim(),
      expected_revision: batchDetail.value.revision,
    });
    if (disposed) return;
    recipes.value[updatedRow.row_key] = snapshot(editing.value.recipes);
    coverFiles.value[updatedRow.row_key] = { ...editing.value.covers };
    batchDetail.value = saved;
    form.value = emptyBatch(saved);
    hydrateCoverResources(form.value, saved.readiness?.cover_resources);
    emit('saved');
    if (advance && index < form.value.config.candidates.length - 1) {
      feedback.toast.success('已保存，已切换至下一条');
      openRow(form.value.config.candidates[index + 1]);
      return;
    }
    feedback.toast.success('已更新发布内容');
    emit('close');
  } catch (error) {
    if (!disposed) {
      saveError.value = error?.details?.issue?.message || error?.message || '保存发布内容失败';
    }
  } finally {
    if (!disposed) saving.value = false;
  }
}

onMounted(load);
onBeforeUnmount(() => { disposed = true; });
</script>

<template>
  <BatchCandidateEditor v-if="editing && form && !loading"
    :key="editing.row.row_key"
    :row="editing.row"
    :output="activeOutput"
    :output-name="activeOutputName"
    :category-name="categoryName"
    :account-name="activeAccountName"
    :platform="form.platform"
    :draft-key="editing.draftKey"
    :recipes="editing.recipes"
    :covers="editing.covers"
    :saving="saving"
    :save-error="saveError"
    :has-next="hasNext"
    @edit="editDraft"
    @recipe="storeRecipe"
    @cover="applyDraftCover"
    @schedule="applyDraftSchedule"
    @save="saveDraft"
    @close="!saving && emit('close')" />
  <ResourceOverlay v-else visible kind="drawer" :width="800" title="编辑发布内容" :footer="false" @close="emit('close')">
    <template #alert>
      <FeedbackAlert v-if="!loading && loadError" theme="error" :message="loadError">
        <template #operation><t-button size="small" variant="text" @click="load">重试</t-button></template>
      </FeedbackAlert>
    </template>
    <t-loading v-if="loading" size="small" text="正在加载发布内容" />
  </ResourceOverlay>
</template>
