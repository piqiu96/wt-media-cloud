<script setup>
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { formatDurationMs } from "../../../shared/utils/units.js";
import ResourceFilterBar from "../../../shared/ui/resource/ResourceFilterBar.vue";
import ResourceCard from "../../../shared/ui/resource/ResourceCard.vue";
import ResourceSection from "../../../shared/ui/resource/ResourceSection.vue";
import ResourceOverlay from "../../../shared/ui/resource/ResourceOverlay.vue";
import ResourceDateTime from "../../../shared/ui/resource/ResourceDateTime.vue";
import ResourceRowActions from "../../../shared/ui/resource/ResourceRowActions.vue";
import { opColumnWidth } from "../../../shared/ui/resource/opColumnWidth.js";
import ResourceStatusBadge from "../../../shared/ui/resource/ResourceStatusBadge.vue";
import ResourceNameLink from "../../../shared/ui/resource/ResourceNameLink.vue";
import FeedbackAlert from "../../../shared/ui/feedback/FeedbackAlert.vue";
import FormError from "../../../shared/ui/feedback/FormError.vue";
import PublishingResourcePicker from "./PublishingResourcePicker.vue";
import BatchCandidateEditor from "./BatchCandidateEditor.vue";
import BatchContentActions from "./BatchContentActions.vue";
import { createPublicationBatchClient } from "../../../shared/api/publication.js";
import { createComposeClient } from "../../../shared/api/compose.js";
import { publicObjectReadUrl } from "../../../shared/utils/objectReadUrl.js";
import { createFilesClient } from "../../../shared/api/files.js";
import { feedback } from "../../../shared/ui/feedback/index.js";
import { batchAccountName, batchOutputID, batchOutputName, batchOutputProblem } from "../useBatchResourceCatalog.js";
import { batchInput, editCandidate, moveEntry, newCandidate, pairOf, replaceCandidatePair, reviewSelectedConfirmations, snapshot } from "../batchPreparation.js";
import { coverConfigFromReference, coverMatchesProfile, coverProfileProblem, emptyCoverConfig, publicationCoverSlot } from "../coverPreparation.js";
import { coverCropRect, encodeCoverCrop } from "../coverCrop.js";
import { writePublicationCover } from "../publicationCoverEdits.js";
import { presentBatchIssues, localContentIssue } from "../batchIssuePresentation.js";
import { usePublicationPlatforms } from '../usePublicationPlatforms.js';
import { platformCoverProfiles, publicationTitle, titleField } from '../platformContent.js';
import { contentIssues, publicationTextLength } from '../eligibility.js';
import { formatPublicationTime, publicationScheduleInput, publicationScheduleUTC } from '../dateTime.js';
import { publicationTitleForOutput } from '../title.js';
import { useMediaQuery } from "../../../shared/composables/useMediaQuery.js";

const props = defineProps({ form: Object, catalog: Object, categories: Array, actor: Object, recipes: Object, coverFiles: Object, coverDraftKey: Function, focusKey: String, validationContext: Object, disabled: Boolean, resourcesLocked: Boolean, resourceOnly: Boolean, embedded:Boolean, reviewOnly: Boolean, preparedSources: Set, validationIssues: {type:Array,default:()=>[]} });
const emit = defineEmits(["work", "changed"]);
const compose = createComposeClient();
const platforms = usePublicationPlatforms();
const batch = createPublicationBatchClient();
const files = createFilesClient();
const selection = ref([]);
const editing = ref(null);
const inline = ref(null);
const contentTable = ref(null);
const contentActions = ref(null);
const batchErrors = ref({});
const checking = ref(false);
const pairing = ref(null);
const picker = ref("");
const preview = ref(null);
const replacingKey=ref('');
const replacing=computed(()=>rows.value.find(row=>row.row_key===replacingKey.value));
const pairError = ref("");
const confirmationRows = ref({});
const defaultsController = new AbortController();
const preparingDefaults = ref(false);
let previewSequence = 0;
const resourceCategory=ref('');
const activeResourceCategory=computed({get:()=>props.form.targets.some(t=>t.category_id===resourceCategory.value)?resourceCategory.value:props.form.targets[0]?.category_id,set:value=>{resourceCategory.value=value}});
const resourceRows=computed(()=>rows.value.filter(row=>row.category_id===activeResourceCategory.value));
const narrowViewport = useMediaQuery("(max-width: 680px)");
function describeInlineError(wrapper, { value }) {
  const input = wrapper.querySelector("input");
  if (!input) return;
  if (value) {
    input.setAttribute("aria-invalid", "true");
    input.setAttribute("aria-describedby", "batch-inline-copy-error");
  } else {
    input.removeAttribute("aria-invalid");
    input.removeAttribute("aria-describedby");
  }
}
const vInlineError = { mounted: describeInlineError, updated: describeInlineError };
const resourceColumns = [
 {colKey:'order',title:'序号',width:72},{colKey:'account',title:'发布账号',width:180},{colKey:'video',title:'成片资源',width:280},{colKey:'source',title:'匹配来源',width:110},{colKey:'resourceStatus',title:'资源检查',width:160},{colKey:'op',title:'操作',width:220,fixed:'right'},
];
const resourceIssue = row => !props.catalog.accounts.has(row.media_account_id) || !props.catalog.outputs.has(row.composite_output_id) ? '资源待核实' : props.catalog.accounts.get(row.media_account_id)?.eligible===false ? props.catalog.accounts.get(row.media_account_id)?.reason || '账号不可用' : props.catalog.accounts.get(row.media_account_id)?.eligible!==true ? '账号状态待核实' : batchOutputProblem(props.catalog.outputs.get(row.composite_output_id),row.category_id,props.actor.team_id,props.form.platform,props.validationContext?.batch_id);
const rows = computed(() => props.form.config.candidates);
const coverProfiles = computed(() => platformCoverProfiles(props.form.platform));
const active = computed(() => editing.value?.row);
const selected = computed(() => rows.value.filter(row => selection.value.includes(row.row_key)));
const scopedRows = computed(() => selected.value.length ? selected.value : rows.value);
const outputFor = row => props.catalog.outputs.get(row?.composite_output_id);
const accountName = row => batchAccountName(props.catalog.accounts.get(row?.media_account_id));
const categoryName = id => props.categories.find(item => item.value === id)?.label || "原类目暂不可用";
const outputName = row => batchOutputName(outputFor(row));
const search=ref(''),categoryFilter=ref(''),stateFilter=ref(''),applied=ref({}),page=ref(1),pageSize=ref(10);
const rowIssues=row=>{
 const issues=props.validationIssues.filter(issue=>issue.row_key===row.row_key);
 const resource=resourceIssue(row);
 if(resource) issues.push({row_key:row.row_key,field:'composite_output_id',message:resource});
 issues.push(...contentIssues({...row,platform:props.form.platform,content:{...row.content,cover_file_id:row.content.cover_file_id==='0'?'':row.content.cover_file_id,portrait_cover_file_id:row.content.portrait_cover_file_id==='0'?'':row.content.portrait_cover_file_id}}).map(issue=>localContentIssue(issue,row.row_key)));
 const live = confirmationRows.value[row.row_key];
 if (live?.version === JSON.stringify(row)) issues.unshift({ ...live, row_key:row.row_key });
 return presentBatchIssues(issues,props.form.platform).map(issue=>issue.message);
};
const rowState=row=>rowIssues(row).length ? rowIssues(row).every(v=>/确认/.test(v))?'待确认':'待完善' : '已就绪';
const pendingConfirmations = computed(() => rows.value.some(row => !row.content.confirmed && rowState(row) === '待确认'));
const filteredRows=computed(()=>rows.value.filter(row=>
 (!applied.value.search||[publicationTitle(props.form.platform,row.content),outputName(row),accountName(row),row.composite_output_id].join(' ').includes(applied.value.search))&&
 (!applied.value.category||row.category_id===applied.value.category)&&(!applied.value.status||rowState(row)===applied.value.status)));
function query(){applied.value={search:search.value.trim(),category:categoryFilter.value,status:stateFilter.value};page.value=1}
const columns=computed(()=>[
 ...(!props.reviewOnly?[{colKey:'selected',type:'multiple',width:52,fixed:'left'}]:[]),
 {colKey:'content',title:'发布内容',width:300},
 {colKey:'account',title:'发布账号',width:140},
 {colKey:'video',title:'发布成片',width:200},
 {colKey:'schedule',title:'平台定时发布时间',width:236},
 {colKey:'status',title:'配置状态',width:220},
 {colKey:'op',title:'操作',width:opColumnWidth(props.reviewOnly || props.resourcesLocked
   ? ['编辑'] : ['编辑', '调整配对', '上移', '下移', '移除'], { variant: 'text' }),
   fixed: narrowViewport.value ? undefined : 'right'},
]);
function candidateCover(row, profile) {
  const file = props.coverFiles?.[row.row_key]?.[profile.key];
  try { return file?.fileId === row.content[profile.file] && file.resource_path ? files.resourceURL(file) : null; }
  catch { return null; }
}

function isManual(row) {
  return props.form.config.manual_pairs.some(pair => pair.composite_output_id === row.composite_output_id);
}
function thumb(row) {
  try { return files.resourceURL(outputFor(row)?.thumbnail); } catch { return undefined; }
}

async function showVideo(row) {
  const run = ++previewSequence;
  preview.value = { label: outputName(row), url: "", loading: true, error: "" };
  try {
    const data = await compose.getComposeOutputVideoUrl(row.composite_output_id);
    if (run === previewSequence) preview.value.url = publicObjectReadUrl(data.url);
  } catch (error) {
    if (run === previewSequence) preview.value.error = error.message || "成片暂时无法预览";
  } finally {
    if (run === previewSequence) preview.value.loading = false;
  }
}
function closePreview() {
  previewSequence++;
  preview.value = null;
}
function openPair(row = null) {
  if (props.resourcesLocked || props.disabled) return;
  pairError.value = "";
  pairing.value = row ? { row_key: row.row_key, ...pairOf(row) } : {
    row_key: "", category_id: props.form.targets.length === 1 ? props.form.targets[0].category_id : "",
    media_account_id: "", composite_output_id: "",
  };
}
function choosePairResource(row) {
  if (!pairing.value) return;
  props.catalog.remember(picker.value, row);
  if (picker.value === "account") pairing.value.media_account_id = String(row.id);
  else pairing.value.composite_output_id = batchOutputID(row);
}
function selectPairCategory(category) {
  if (category === pairing.value.category_id) return;
  pairing.value.category_id = category;
  pairing.value.media_account_id = "";
  pairing.value.composite_output_id = "";
}
const blockedOutputIds = computed(() => rows.value.filter(row => row.row_key !== pairing.value?.row_key).map(row => row.composite_output_id));

function accountOptions(row) {
  const ids=new Set([...props.form.config.accounts.map(item=>item.media_account_id),row.media_account_id]);
  return [...ids].flatMap(id=>{
    const account=props.catalog.accounts.get(id);
    if(!account || (id!==row.media_account_id && !account.category_ids?.map(String).includes(row.category_id))) return [];
    return [{value:id,label:batchAccountName(account),disabled:account.eligible!==true}];
  });
}
function changeAccount(row,id) {
  // Table slots may retain the previous row object after an immutable replacement.
  const current = rows.value.find(item => item.row_key === row.row_key);
  if (props.disabled || !current || !id || id === current.media_account_id) return;
  pairing.value = { row_key: current.row_key, ...pairOf(current), media_account_id: id };
  acceptPair();
}
function replaceVideo(output) {
  const row=replacing.value;
  if(props.disabled || !row)return;
  props.catalog.remember('output',output);
  pairing.value={row_key:row.row_key,...pairOf(row),composite_output_id:batchOutputID(output)};
  acceptPair();
  replacingKey.value='';
}
function acceptPair() {
  if (props.resourcesLocked || props.disabled) return;
  if (!pairing.value?.category_id || !pairing.value.media_account_id || !pairing.value.composite_output_id) return;
  if (blockedOutputIds.value.includes(pairing.value.composite_output_id)) {
    pairError.value = "该成片已在此批次候选中";
    return;
  }
  const config = props.form.config;
  const index = rows.value.findIndex(row => row.row_key === pairing.value.row_key);
  const current = rows.value[index];
  const pair = pairOf(pairing.value);
  const output = outputFor(pair);
  if (output) {
    const problem = batchOutputProblem(output, pair.category_id, props.actor.team_id, props.form.platform, props.validationContext?.batch_id);
    if (problem) { pairError.value = problem; return; }
  }
  const carried = rows.value.filter(row => row.row_key !== current?.row_key && row.media_account_id === pair.media_account_id).length;
  const account = config.accounts.find(row => row.media_account_id === pair.media_account_id);
  if (account && carried >= account.limit && current?.media_account_id !== pair.media_account_id) {
    pairError.value = "该账号已达到本批上限，请到资源配置调整上限";
    return;
  }
  // When a copied batch has no allocation inventory, seed it from all retained rows.
  for (const row of rows.value) {
    if (!config.accounts.some(item => item.media_account_id === row.media_account_id)) {
      const count = rows.value.filter(item => item.media_account_id === row.media_account_id).length;
      config.accounts.push({ media_account_id: row.media_account_id, limit: count });
    }
    if (!config.output_ids.includes(row.composite_output_id)) config.output_ids.push(row.composite_output_id);
  }
  if (!config.accounts.some(row => row.media_account_id === pair.media_account_id))
    config.accounts.push({ media_account_id: pair.media_account_id, limit: 1 });
  if (!config.output_ids.includes(pair.composite_output_id)) config.output_ids.push(pair.composite_output_id);
  config.manual_pairs = config.manual_pairs.filter(row => row.composite_output_id !== current?.composite_output_id);
  config.manual_pairs.push(pair);
  if (!current) rows.value.push(newCandidate(pair,props.form.platform,platforms.ruleFor(props.form.platform)));
  else {
    let updated = replaceCandidatePair(current, pair);
    if (current.composite_output_id !== updated.composite_output_id || current.category_id !== updated.category_id) {
      delete props.recipes[current.row_key];
      delete props.coverFiles[current.row_key];
      const field_revisions = { ...updated.field_revisions };
      for (const profile of coverProfiles.value) delete field_revisions[profile.file];
      updated = { ...updated, field_revisions };
      const platform = props.form.platform;
      const title = publicationTitleForOutput(publicationTitle(platform, updated.content), outputFor(current), output);
      if (title !== publicationTitle(platform, updated.content)) updated = editCandidate(updated, { [titleField(platform)]: title }, platform);
    }
    rows.value.splice(index, 1, updated);
  }
  pairing.value = null;
}

async function remove(row) {
  if (props.resourcesLocked || props.disabled) return;
  const accepted = await feedback.confirmWarning({ title: "移除候选", message: `确定移除「${outputName(row)}」？`, confirmText: "移除", danger: true });
  if (!accepted || props.disabled) return;
  const index = rows.value.findIndex(item => item.row_key === row.row_key);
  if (index < 0) return;
  rows.value.splice(index, 1);
  props.form.config.manual_pairs = props.form.config.manual_pairs.filter(pair => pair.composite_output_id !== row.composite_output_id);
  selection.value = selection.value.filter(key => key !== row.row_key);
  delete props.recipes[row.row_key];
  delete props.coverFiles[row.row_key];
}
function edit(key, patch) {
  const index = rows.value.findIndex(row => row.row_key === key);
  if (index >= 0) { rows.value.splice(index, 1, editCandidate(rows.value[index], patch, props.form.platform)); emit("changed"); }
}
const nextCandidate = computed(() => {
  const index = filteredRows.value.findIndex(row => row.row_key === active.value?.row_key);
  return index < 0 ? undefined : filteredRows.value[index + 1];
});
function openEditor(row) {
  if (props.disabled || !row) return;
  inline.value = null;
  editing.value = {
    row: snapshot(row), recipes: snapshot(props.recipes[row.row_key] || {}),
    covers: { ...props.coverFiles[row.row_key] }, draftKey: crypto.randomUUID(), error: '',
  };
}
watch([() => props.focusKey, contentTable], async ([key, table]) => {
  const index = rows.value.findIndex(row => row.row_key === key);
  if (props.resourceOnly || index < 0 || !table) return;
  search.value = categoryFilter.value = stateFilter.value = "";
  query();
  page.value = Math.floor(index / pageSize.value) + 1;
  await nextTick();
  const row = [...table.querySelectorAll("[data-batch-row]")]
    .find(element => element.dataset.batchRow === key);
  row?.scrollIntoView({ block: "center", inline: "nearest" });
  row?.focus({ preventScroll: true });
}, { flush: "post" });

function editDraft(patch) {
  if (!editing.value || checking.value) return;
  editing.value.row = editCandidate(editing.value.row, patch, props.form.platform);
}
function storeRecipe(profileKey, config) {
  const draft = editing.value;
  const profile = coverProfiles.value.find(item => item.key === profileKey);
  const render = draft.row.content[profile.render];
  const old = draft.recipes[profileKey] || (render ? coverConfigFromReference(render) : emptyCoverConfig());
  draft.recipes[profileKey] = config;
  const basis = ({ title, ...settings }) => JSON.stringify(settings);
  if (render && basis(old) !== basis(config)) editDraft({ [profile.file]: undefined, [profile.render]: undefined });
}
function coverPatch(covers, previewFiles) {
  const patch = {};
  for (const {profile, file, render} of covers) {
    const id = String(file.file_id ?? file.id);
    if (!/^[1-9][0-9]*$/.test(id)) continue;
    if (render) patch.cover_title = render.title;
    patch[profile.file] = id;
    patch[profile.render] = render;
    previewFiles[profile.key] = { ...file, fileId: id };
  }
  return patch;
}
function applyDraftCover(profile, file, render) {
  editDraft(coverPatch([{ profile, file, render }], editing.value.covers));
}
function scheduleCandidate(row, time) {
  if ((row.scheduled_publish_at || null) === time) return row;
  return { ...row, scheduled_publish_at:time, content:{ ...row.content, confirmed:false } };
}
function applySchedule(key, time) {
  const index = rows.value.findIndex(row => row.row_key === key);
  if (index < 0) return;
  rows.value.splice(index, 1, scheduleCandidate(rows.value[index], time));
  emit('changed');
}
function applyBulk(key, patch, covers) {
  if (covers.length) {
    const resources = { ...props.coverFiles[key] };
    Object.assign(patch, coverPatch(covers, resources));
    props.coverFiles[key] = resources;
  }
  edit(key, patch);
}
const missingCover = (row, profile) => (!row.content[profile.file] || row.content[profile.file] === "0") &&
  !row.content[profile.render] && !row.field_revisions?.[profile.file];

async function prepareDefaults() {
  if (!props.preparedSources || props.resourceOnly || props.reviewOnly || props.disabled) return;
  const platform = props.form.platform;
  const work = rows.value.flatMap(row => {
    const output = outputFor(row);
    const key = `${platform}:${row.row_key}:${row.composite_output_id}`;
    if (!output || props.preparedSources.has(key)) return [];
    return [{ row, output, key }];
  });
  if (!work.length) return;
  const { signal } = defaultsController;
  preparingDefaults.value = true;
  emit("work", true);
  try {
    for (const { row, output, key } of work) {
      if (signal.aborted) return;
      const field = titleField(platform);
      const source = output.thumbnail;
      const missing = source?.file_id && source.resource_path ? coverProfiles.value.filter(profile => missingCover(row, profile)) : [];
      const currentRow = () => {
        const candidate = rows.value.find(item => item.row_key === row.row_key);
        if (!signal.aborted && candidate?.input_revision === row.input_revision &&
          candidate?.composite_output_id === row.composite_output_id) return candidate;
      };
      const stillMissing = profile => {
        const candidate = currentRow();
        return candidate && missingCover(candidate, profile);
      };
      let bitmap;
      try {
        const covers = [];
        for (const profile of missing) {
          if (!stillMissing(profile)) continue;
          try {
            let file = { ...source, origin: "output", output_id: row.composite_output_id };
            if (!coverMatchesProfile({ ...source, format: "png" }, profile, platform)) {
              if (!bitmap) bitmap = await createImageBitmap(new Blob([await files.readImage(source, { signal })]));
              if (signal.aborted) return;
              const crop = coverCropRect(bitmap.width, bitmap.height, profile.aspect);
              const problem = coverProfileProblem({ ...crop, format: "jpeg" }, profile, platform);
              if (problem) throw new Error(problem);
              const blob = await encodeCoverCrop(bitmap, crop, profile.aspect);
              if (signal.aborted) return;
              const draft = props.coverDraftKey(row);
              const slot = publicationCoverSlot(platform, profile);
              const saved = await writePublicationCover(draft, slot, () => stillMissing(profile),
                () => files.savePublicationCrop(draft, slot, blob));
              if (!stillMissing(profile)) continue;
              file = { ...saved, ...saved?.metadata, origin: "cropped_output", output_id: row.composite_output_id };
              if (!file.id || !file.resource_path || !coverMatchesProfile(file, profile, platform))
                throw new Error("裁切封面与发布规格不符");
            }
            covers.push({ profile, file });
          } catch (error) {
            if (stillMissing(profile)) recordBatchError(row.row_key, profile.key, `${profile.label} · ${error.message || "封面带入失败"}`);
          }
        }
        const current = currentRow();
        if (!current) continue;
        const title = publicationTitleForOutput("", null, output);
        const titlePatch = title && !publicationTitle(platform, current.content) && !current.field_revisions?.[field] ? { [field]: title } : {};
        const applicable = covers.filter(({ profile }) => missingCover(current, profile));
        // 按当前配对一次提交文案和双比例封面，期间人工填写的字段优先。
        if (Object.hasOwn(titlePatch, field) || applicable.length) applyBulk(row.row_key, titlePatch, applicable);
        props.preparedSources.add(key);
      } finally {
        bitmap?.close();
      }
    }
  } finally {
    preparingDefaults.value = false;
    emit("work", false);
  }
}
onMounted(prepareDefaults);
onBeforeUnmount(() => defaultsController.abort());
function recordBatchError(key, action, message) {
  const problems = batchErrors.value[key] || (batchErrors.value[key] = {});
  if (message) problems[action] = message;
  else delete problems[action];
}

async function checkConfirmation(configuration, candidates) {
  const input = batchInput(configuration);
  // 内容检查也发生在执行设置之前，校验用的上限无需保存到批次。
  input.execution_setting.exception_task_limit ??= 1;
  const result = await batch.validate({ ...input, ...props.validationContext });
  return reviewSelectedConfirmations(candidates, result.issues);
}
function setRowIssue(row, problem) {
  if (problem) confirmationRows.value[row.row_key] = { message:problem, version:JSON.stringify(row) };
  else delete confirmationRows.value[row.row_key];
}
async function confirmAll() {
  if (props.disabled || checking.value || !pendingConfirmations.value) return;
  checking.value = true;
  emit('work', true);
  const candidateRows = rows.value.filter(row => !row.content.confirmed);
  const version = JSON.stringify(batchInput(props.form));
  try {
    const { confirmable, blocked } = await checkConfirmation(props.form, candidateRows);
    if (JSON.stringify(batchInput(props.form)) !== version) throw new Error('候选配置已变化，请重新核对后确认');
    for (const entry of blocked) setRowIssue(candidateRows.find(row => row.row_key === entry.rowKey), entry.message);
    for (const key of confirmable) {
      delete confirmationRows.value[key];
      edit(key, { confirmed:true });
    }
    const message = blocked.length ? `已确认 ${confirmable.length} 条，${blocked.length} 条待完善` : `已确认 ${confirmable.length} 条候选内容`;
    feedback.toast[blocked.length ? "info" : "success"](message);
  } catch (error) {
    feedback.toast.error(error?.details?.issue?.message || error.message || "核对失败，候选内容已保留");
  } finally {
    checking.value = false;
    emit('work', false);
  }
}
async function checkAndSave(candidate) {
  const index = rows.value.findIndex(row => row.row_key === candidate.row_key);
  if (index < 0) return;
  const version = JSON.stringify(batchInput(props.form));
  const candidates = [...rows.value];
  candidates[index] = candidate;
  const toConfirm = { ...candidate, content: { ...candidate.content, confirmed: false } };
  checking.value = true;
  emit('work', true);
  try {
    const { confirmable, blocked } = await checkConfirmation({ ...props.form, config:{ ...props.form.config, candidates } }, [toConfirm]);
    if (JSON.stringify(batchInput(props.form)) !== version) throw new Error('候选配置已变化，请重新编辑');
    const row = editCandidate(candidate, { confirmed: !!confirmable.length }, props.form.platform);
    rows.value.splice(index, 1, row);
    setRowIssue(row, blocked[0]?.message);
    emit('changed');
    return row;
  } finally {
    checking.value = false;
    emit('work', false);
  }
}
function saveProblem(error) {
  return error?.details?.issue?.message || error.message || "核对失败，请重试保存";
}
async function saveEditor(advance = false) {
  if (props.disabled || checking.value || !editing.value) return;
  const draft = editing.value;
  const following = advance ? nextCandidate.value : null;
  draft.error = "";
  try {
    const row = await checkAndSave(draft.row);
    if (!row) return;
    props.recipes[row.row_key] = draft.recipes;
    props.coverFiles[row.row_key] = draft.covers;
    delete batchErrors.value[row.row_key];
    editing.value = null;
    if (following) {
      await nextTick();
      openEditor(following);
    }
  } catch (error) {
    draft.error = saveProblem(error);
  }
}
function openInline(row, field) {
  if (props.disabled) return;
  inline.value = { key: row.row_key, field, error: "", value: field === "copy"
    ? publicationTitle(props.form.platform, row.content)
    : publicationScheduleInput(row.scheduled_publish_at) };
}
async function saveInline() {
  if (props.disabled || checking.value || !inline.value) return;
  const draft = inline.value;
  const row = rows.value.find(item => item.row_key === draft.key);
  if (!row) return;
  draft.error = "";
  try {
    const platform = props.form.platform;
    let updated;
    if (draft.field === "copy") {
      const value = draft.value.trim();
      if (!value) throw new Error("请输入发布文案");
      if (platform === "bilibili" ? value.length > 80 : publicationTextLength(value, row.content.topics) > 50)
        throw new Error(platform === "bilibili" ? "发布标题最多 80 字" : "发布文案与话题合计最多 50 字");
      updated = editCandidate(row, { [titleField(platform)]: value }, platform);
    } else {
      const time = draft.value === publicationScheduleInput(row.scheduled_publish_at)
        ? row.scheduled_publish_at || null
        : publicationScheduleUTC(draft.value);
      if (time && time !== row.scheduled_publish_at && Date.parse(time) <= Date.now()) throw new Error("请选择未来的发布时间");
      updated = scheduleCandidate(row, time);
    }
    if (updated !== row) await checkAndSave(updated);
    inline.value = null;
  } catch (error) {
    draft.error = saveProblem(error);
  }
}
</script>

<template>
  <component :is="embedded?'div':ResourceCard" :class="{'batch-content-card': !resourceOnly}">
    <component :is="embedded?'div':ResourceSection" :variant="resourceOnly?'detail':'form'" :title="resourceOnly ? '账号与成片匹配' : reviewOnly ? '发布内容' : '内容配置'">
      <div v-if="resourceOnly" class="batch-inline batch-section-actions">
        <t-button theme="default" variant="outline" :disabled="disabled || !form.targets.length" @click="openPair()">添加候选</t-button>
        <ResourceStatusBadge :label="'已匹配 '+rows.length+' / '+form.targets.reduce((n,t)=>n+t.target_count,0)"/><span class="batch-muted">账号 {{new Set(rows.map(r=>r.media_account_id)).size}} 个 · 成片 {{rows.length}} 条</span>
      </div>
      <ResourceFilterBar v-if="!resourceOnly && !reviewOnly" class="batch-content-filters">
        <label class="wt-filter-field wt-filter-field--wide"><span class="wt-filter-field__label">发布内容 / 账号 / 成片</span><t-input v-model="search" aria-label="搜索候选内容" placeholder="输入标题、账号或成片编号" clearable @enter="query"/></label>
        <label class="wt-filter-field"><span class="wt-filter-field__label">发布类目</span><t-select v-model="categoryFilter" :options="categories.filter(c=>form.targets.some(t=>t.category_id===c.value))" aria-label="筛选候选类目" placeholder="全部" clearable filterable/></label>
        <label class="wt-filter-field"><span class="wt-filter-field__label">配置状态</span><t-select v-model="stateFilter" :options="['待完善','待确认','已就绪'].map(value=>({value,label:value}))" aria-label="筛选候选状态" placeholder="全部" clearable/></label>
        <div class="wt-filter-actions"><t-button theme="primary" @click="query">查询</t-button><t-button variant="outline" @click="search='';categoryFilter='';stateFilter='';query()">重置</t-button></div>
      </ResourceFilterBar>
      <BatchContentActions v-if="!resourceOnly && !reviewOnly" ref="contentActions" :rows="scopedRows" :all-rows="rows" :platform="form.platform"
        :output-for="outputFor" :category-name="categoryName" :cover-draft-key="coverDraftKey" :disabled="disabled || checking"
        @apply="applyBulk" @schedule="applySchedule" @work="emit('work', $event)" @row-result="recordBatchError">
        <template #scope>
          <span class="batch-muted">{{ selected.length ? '已选 ' + selected.length + ' 条' : '全部 ' + rows.length + ' 条' }}</span>
          <t-button v-if="selection.length" variant="text" :disabled="disabled" @click="selection = []">取消选择</t-button>
        </template>
        <t-button v-if="pendingConfirmations" theme="primary" :loading="checking" :disabled="disabled || checking" @click="confirmAll">一键全部确认</t-button>
      </BatchContentActions>

      <p v-if="preparingDefaults" role="status" class="batch-muted">正在带入成片封面</p>
      <t-tabs v-if="resourceOnly" v-model="activeResourceCategory"><t-tab-panel v-for="target in form.targets" :key="target.category_id" :value="target.category_id" :label="categoryName(target.category_id)+'（'+rows.filter(row=>row.category_id===target.category_id).length+'）'"/></t-tabs>
      <div ref="contentTable" class="table-scroll-wrap resource-data-table">
        <t-table class="wt-resource-table" :data="resourceOnly?resourceRows:filteredRows" :columns="resourceOnly?resourceColumns:columns" row-key="row_key" :selected-row-keys="selection" :reserve-selected-row-on-paginate="true" :pagination="resourceOnly?undefined:{current:page,pageSize,total:filteredRows.length,pageSizeOptions:[10,20,50],showJumper:false}" @page-change="value=>{page=value.current;pageSize=value.pageSize}"
          :row-attributes="({ row }) => ({ 'data-batch-row': row.row_key, tabindex: -1 })"
          :scroll="{ x: resourceOnly ? '1102px' : `${columns.reduce((width, column) => width + column.width, 0)}px` }" empty="暂无候选，请先完成资源配对"
          @select-change="keys=>{const visible=new Set(filteredRows.map(row=>row.row_key));selection=[...new Set([...selection.filter(key=>!visible.has(key)),...keys])]}">
          <template #content="{row}">
            <div v-if="inline?.key === row.row_key && inline.field === 'copy'" class="batch-inline-editor">
              <label>发布文案<t-input v-model="inline.value" v-inline-error="inline.error" :disabled="disabled" @enter="saveInline" /></label>
              <FormError id="batch-inline-copy-error" :message="inline.error" />
              <div class="batch-inline">
                <t-button theme="primary" size="small" :loading="checking" :disabled="disabled" @click="saveInline">保存</t-button>
                <t-button theme="default" size="small" :disabled="disabled" @click="inline = null">取消</t-button>
              </div>
            </div>
            <div v-else class="batch-content-identity">
              <div class="batch-cover-strip">
                <template v-for="profile in coverProfiles" :key="profile.key">
                  <button v-if="candidateCover(row, profile)" class="batch-cover-preview" type="button" :aria-label="'预览' + profile.label"
                    @click="preview = {label:profile.label,image:true,url:candidateCover(row, profile)}"><img :src="candidateCover(row, profile)" :alt="profile.label" /></button>
                </template>
                <span v-if="!coverProfiles.some(profile=>candidateCover(row, profile))" class="batch-content-cover-placeholder">{{ row.content.cover_file_id && row.content.cover_file_id !== '0' ? '封面不可预览' : '未选封面' }}</span>
              </div>
              <div>
                <span class="batch-content-name" :title="publicationTitle(form.platform,row.content)">{{ publicationTitle(form.platform,row.content) || '待填写发布文案' }}</span>
                <small class="batch-muted batch-task-block">{{ categoryName(row.category_id) }}</small>
                <small v-if="row.cover_title" class="batch-muted batch-task-block">封面短标题 {{ row.cover_title }}</small>
                <small v-if="form.platform === 'bilibili' && row.content.description" class="batch-muted batch-content-name" :title="row.content.description">{{ row.content.description }}</small>
                <small v-if="row.content.topics || row.content.bilibili?.tags?.length" class="batch-muted batch-content-name">{{ row.content.topics || row.content.bilibili.tags.join('、') }}</small>
                <t-button v-if="!reviewOnly" theme="primary" variant="text" size="small" :disabled="disabled" @click="openInline(row, 'copy')">修改文案</t-button>
              </div>
            </div>
          </template>
          <template #schedule="{row}">
            <div v-if="inline?.key === row.row_key && inline.field === 'schedule'" class="batch-inline-editor">
              <ResourceDateTime v-model:value="inline.value" aria-label="平台定时发布时间" :disabled="disabled"
                :aria-describedby="inline.error ? 'batch-inline-schedule-error' : undefined" :aria-invalid="inline.error ? true : undefined" />
              <FormError id="batch-inline-schedule-error" :message="inline.error" />
              <div class="batch-inline">
                <t-button theme="primary" size="small" :loading="checking" :disabled="disabled" @click="saveInline">保存</t-button>
                <t-button theme="default" size="small" :disabled="disabled" @click="inline = null">取消</t-button>
              </div>
            </div>
            <div v-else>
              <span>{{ row.scheduled_publish_at ? formatPublicationTime(row.scheduled_publish_at) : '立即公开' }}</span>
              <t-button v-if="!reviewOnly" theme="primary" variant="text" size="small" :disabled="disabled" @click="openInline(row, 'schedule')">修改定时</t-button>
            </div>
          </template>
          <template #video="{ row }">
            <div class="batch-video-cell">
              <img v-if="resourceOnly && thumb(row)" :src="thumb(row)" alt="" />
              <div>
                <ResourceNameLink v-if="outputFor(row)" behavior="preview" :title="outputName(row)" @click="showVideo(row)"><span :class="{'batch-content-asset':!resourceOnly}" :title="outputName(row)">{{ outputName(row) }}</span></ResourceNameLink>
                <span v-else :class="{'batch-content-asset':!resourceOnly}" :title="outputName(row)">{{ outputName(row) }}</span>
                <small v-if="!resourceOnly" class="batch-muted batch-task-block">成片 ID：{{row.composite_output_id}} · 时长：{{ formatDurationMs(outputFor(row)?.media?.duration_ms) }}</small>
                <small v-if="isManual(row)" class="batch-muted">人工配对</small>
              </div>
            </div>
          </template>
          <template #order="{rowIndex}">{{rowIndex+1}}</template>
          <template #source="{row}"><ResourceStatusBadge :label="isManual(row)?'人工指定':'系统匹配'" :tone="isManual(row)?'info':'neutral'"/></template>
          <template #resourceStatus="{row}"><ResourceStatusBadge :label="resourceIssue(row)||'有效'" :tone="resourceIssue(row)?'warning':'success'"/></template>
          <template #account="{ row }"><t-select v-if="resourceOnly" :value="row.media_account_id" :options="accountOptions(row)" :disabled="disabled" :aria-label="'第'+(rows.indexOf(row)+1)+'条发布账号'" @change="changeAccount(row,$event)"/><span v-else class="batch-content-asset" :title="accountName(row)">{{accountName(row)}}</span></template>
          <template #category="{ row }">{{ categoryName(row.category_id) }}</template>
          <template #status="{row}"><ResourceStatusBadge :tone="rowIssues(row).length?'warning':'success'" :label="rowState(row)"/><small v-if="rowIssues(row).length" class="batch-content-problem">{{rowIssues(row)[0]}}</small>
            <t-popup v-if="rowIssues(row).length > 1" trigger="click" placement="bottom">
              <t-button variant="text" theme="primary" size="small">另 {{ rowIssues(row).length - 1 }} 项</t-button>
              <template #content><ul class="batch-content-issues"><li v-for="message in rowIssues(row).slice(1)" :key="message">{{ message }}</li></ul></template>
            </t-popup>
            <div v-for="(message, action) in batchErrors[row.row_key]" :key="action">
              <small class="batch-content-problem">{{ message }}</small>
              <t-button v-if="action === 'ai' || action === 'cover'" variant="text" size="small" :disabled="disabled" @click="contentActions?.retry(action, row)">{{ action === 'ai' ? '重试文案' : '重试封面' }}</t-button>
            </div>
          </template>
          <template #op="{ row, rowIndex }"><ResourceRowActions>
            <t-button v-if="!resourceOnly" size="small" variant="text" :disabled="disabled" @click="openEditor(row)">编辑</t-button>
            <template v-if="resourceOnly"><t-button size="small" variant="text" :disabled="disabled" @click="replacingKey=row.row_key">更换成片</t-button><t-button size="small" variant="text" theme="danger" :disabled="disabled" @click="remove(row)">移出</t-button></template>
            <template v-else-if="!reviewOnly && !resourcesLocked">
              <t-button size="small" variant="text" :disabled="disabled" @click="openPair(row)">调整配对</t-button>
              <t-button size="small" variant="text" :disabled="disabled || rows.indexOf(row) === 0" @click="moveEntry(rows, rows.indexOf(row), -1)">上移</t-button>
              <t-button size="small" variant="text" :disabled="disabled || rows.indexOf(row) === rows.length - 1" @click="moveEntry(rows, rows.indexOf(row), 1)">下移</t-button>
              <t-button size="small" variant="text" theme="danger" :disabled="disabled" @click="remove(row)">移除</t-button>
            </template>
          </ResourceRowActions></template>
        </t-table>
      </div>
    </component>
  </component>

  <BatchCandidateEditor v-if="active && !resourceOnly" :key="active.row_key" :row="active"
    :output="outputFor(active) && { ...outputFor(active), id: active.composite_output_id }" :platform="form.platform"
    :output-name="outputName(active)" :category-name="categoryName(active.category_id)" :account-name="accountName(active)"
    :recipes="editing.recipes" :covers="editing.covers" :draft-key="editing.draftKey" :disabled="disabled || checking" :saving="checking" :save-error="editing.error"
    :has-next="!!nextCandidate"
    @edit="editDraft" @recipe="storeRecipe" @cover="applyDraftCover" @schedule="editing.row = scheduleCandidate(active, $event)"
    @close="editing = null" @save="saveEditor" />

  <ResourceOverlay v-if="pairing && !reviewOnly" form-actions :visible="true" :title="pairing.row_key ? '调整候选配对' : '添加候选'"
    :width="640" @update:visible="!$event && (pairing = null)">
    <template #alert><FeedbackAlert v-if="pairError" theme="error" :message="pairError" /></template>
    <div class="batch-stack">
      <label>类目<t-select :value="pairing.category_id" aria-label="候选类目" :options="categories.filter(item => form.targets.some(target => target.category_id === item.value))"
        placeholder="选择目标类目" @change="selectPairCategory" /></label>
      <div class="batch-form-grid">
        <div class="batch-stack">
          <div>发布账号 · {{ pairing.media_account_id ? batchAccountName(catalog.accounts.get(pairing.media_account_id)) : '未选择' }}</div>
          <t-button variant="outline" theme="default" :disabled="!pairing.category_id" @click="picker = 'account'">选择发布账号</t-button>
        </div>
        <div class="batch-stack">
          <div>成片 · {{ pairing.composite_output_id ? batchOutputName(catalog.outputs.get(pairing.composite_output_id)) : '未选择' }}</div>
          <t-button variant="outline" theme="default" :disabled="!pairing.category_id" @click="picker = 'output'">选择成片</t-button>
        </div>
      </div>
    </div>
    <template #footer><t-button theme="primary" :disabled="!pairing.category_id || !pairing.media_account_id || !pairing.composite_output_id" @click="acceptPair">应用配对</t-button></template>
  </ResourceOverlay>
  <PublishingResourcePicker v-if="replacing" batch visible :batch-id="validationContext?.batch_id" kind="output" :platform="form.platform" :category="replacing.category_id" :team-id="String(actor.team_id || '')" :excluded-ids="rows.filter(row=>row.row_key!==replacing.row_key).map(row=>row.composite_output_id)" @selected="replaceVideo" @update:visible="replacingKey=''"/>
  <PublishingResourcePicker v-if="picker && pairing && !reviewOnly" batch visible :batch-id="validationContext?.batch_id" :kind="picker" :platform="form.platform"
    :category="pairing.category_id" :team-id="String(actor.team_id || '')" :excluded-ids="picker === 'output' ? blockedOutputIds : []"
    @selected="choosePairResource" @update:visible="picker = ''" />
  <ResourceOverlay v-if="preview" visible :title="preview.label" :width="880" :footer="false" @update:visible="!$event && closePreview()">
    <template #alert><FeedbackAlert v-if="!preview.loading && preview.error" theme="error" :message="preview.error" /></template>
    <p v-if="preview.loading" role="status">正在读取成片</p>
    <img v-else-if="!preview.error && preview.image && preview.url" :src="preview.url" class="batch-preview-image" alt="实际发布封面" @error="preview.error='封面暂时无法读取'"/>
    <video v-else-if="!preview.error && preview.url" :src="preview.url" class="batch-preview-video" controls preload="metadata" @error="preview.error = '成片暂时无法读取'" />
  </ResourceOverlay>
</template>

<style scoped>
.batch-content-card :deep(.resource-section__header){margin-bottom:20px}.batch-content-card :deep(.table-scroll-wrap){margin-inline:calc(-1 * var(--wt-space-card,24px));width:calc(100% + 2 * var(--wt-space-card,24px));max-width:none;border-inline:0;border-radius:0}.batch-content-card :deep(.resource-filter-bar){border-bottom:0;padding-bottom:20px;margin-bottom:0}.batch-content-card :deep(.resource-section__header h3){font-weight:500}
.batch-content-identity{display:flex;align-items:flex-start;gap:12px;min-width:0}.batch-content-identity>div:last-child{flex:1;min-width:0;overflow:hidden}.batch-content-identity>img{width:64px;height:48px;flex:none;object-fit:contain;border:1px solid var(--wt-border);border-radius:4px}.batch-content-name,.batch-content-problem{display:-webkit-box;-webkit-line-clamp:2;-webkit-box-orient:vertical;overflow:hidden;overflow-wrap:anywhere}.batch-content-name{font-weight:400}.batch-content-problem,.batch-content-issues{font-size:12px;line-height:20px;color:var(--wt-text-tertiary)}.batch-content-issues summary{cursor:pointer;color:var(--wt-primary)}.batch-content-filters{margin-top:16px}.batch-content-filters :deep(.wt-filter-field--wide){flex:1.6 1 280px;max-width:none}
.batch-content-issues { max-width: min(320px, 75vw); padding-inline-start: 16px; margin: 0; }
.batch-content-asset{display:-webkit-box;-webkit-line-clamp:2;-webkit-box-orient:vertical;overflow:hidden;overflow-wrap:anywhere;font-weight:400;text-align:left}
.batch-inline-editor, .batch-inline-editor > label { display: grid; gap: 4px; min-width: 0; }
.wt-resource-table :deep(tr:focus-visible) { outline: 2px solid var(--wt-primary); outline-offset: -2px; }
.batch-content-cover-placeholder{display:grid;place-items:center;flex:none;width:64px;height:48px;padding:4px;box-sizing:border-box;border:1px dashed var(--wt-border);border-radius:4px;font-size:11px;line-height:14px;text-align:center;color:var(--wt-text-tertiary)}
@media(max-width:680px){.batch-content-card :deep(.table-scroll-wrap){margin-inline:-16px;width:calc(100% + 32px)}}
.batch-cover-strip{display:flex;flex-direction:column;gap:4px;flex:none;width:64px}.batch-cover-preview{width:64px;height:40px;flex:none;padding:0;border:1px solid var(--wt-border);border-radius:4px;background:var(--wt-bg-card);cursor:zoom-in}.batch-cover-preview img{width:100%;height:100%;object-fit:contain}.batch-preview-image{display:block;max-width:100%;max-height:65vh;margin:auto;object-fit:contain}
</style>
