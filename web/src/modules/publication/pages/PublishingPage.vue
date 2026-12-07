<script setup>
import { computed, onMounted, onBeforeUnmount, ref, watch, nextTick } from "vue";
import { useRoute, useRouter, onBeforeRouteLeave } from "vue-router";
import ResourcePageHeader from "../../../shared/ui/resource/ResourcePageHeader.vue";
import ResourceStatGrid from "../../../shared/ui/resource/ResourceStatGrid.vue";
import ResourceAdvancedToggle from "../../../shared/ui/resource/ResourceAdvancedToggle.vue";
import ResourceDateRange from "../../../shared/ui/resource/ResourceDateRange.vue";
import { publicationCreatedRangeParams as createdRangeParams, publicationScheduleInput, publicationScheduleUTC, formatPublicationTime as formatDateTime } from "../dateTime.js";
import ResourceCard from "../../../shared/ui/resource/ResourceCard.vue";
import ResourceFilterBar from "../../../shared/ui/resource/ResourceFilterBar.vue";
import ResourceRequiredLabel from "../../../shared/ui/resource/ResourceRequiredLabel.vue";
import ResourceDateTime from "../../../shared/ui/resource/ResourceDateTime.vue";
import ResourceFieldHelp from "../../../shared/ui/resource/ResourceFieldHelp.vue";
import ResourceSection from "../../../shared/ui/resource/ResourceSection.vue";
import ResourceDescriptions from "../../../shared/ui/resource/ResourceDescriptions.vue";
import ResourceOverlay from "../../../shared/ui/resource/ResourceOverlay.vue";
import { publicObjectReadUrl } from "../../../shared/utils/objectReadUrl.js";
import MediaPreview from "../../../shared/ui/media/MediaPreview.vue";
import { platformLabel } from "../../../shared/utils/platforms.js";
import ResourceEditorPage from "../../../shared/ui/resource/ResourceEditorPage.vue";
import ResourceDetailPage from "../../../shared/ui/resource/ResourceDetailPage.vue";
import ResourceNameLink from "../../../shared/ui/resource/ResourceNameLink.vue";
import ComposeRelatedDetail from "../../compose/components/ComposeRelatedDetail.vue";
import PublicationTaskActions from "../components/PublicationTaskActions.vue";
import { batchTaskReturn } from "../batchExecution.js";
import { opColumnWidth } from "../../../shared/ui/resource/opColumnWidth.js";
import BusinessStatus from "../../../shared/ui/BusinessStatus.vue";
import FormError from "../../../shared/ui/feedback/FormError.vue";
import FeedbackAlert from "../../../shared/ui/feedback/FeedbackAlert.vue";
import { feedback } from "../../../shared/ui/feedback/index.js";
import { createPublicationClient } from "../../../shared/api/publication.js";
import { createComposeClient } from "../../../shared/api/compose.js";
import { createMediaAccountClient } from "../../../shared/api/mediaAccounts.js";
import { createSessionClient } from "../../../shared/api/session.js";
import { canRunLocalAgent } from "../../../utils.js";
import { createImageClient } from "../../../shared/api/image.js";
import { nativePublicationDesktop, handlePublicationHuman, prepareManualPublication } from "../../../shared/api/publicationRun.js";
import { createPublicationDraftClient } from "../../../shared/api/publicationDraft.js";
import { choosePublicationDraft, capturePublicationDraft } from "../draftRecovery.js";
import { recordedPublicationEvidence } from "../recordedEvidence.js";
import { accountUnavailable } from "../eligibility.js";
import { createFilesClient } from "../../../shared/api/files.js";
import {
  definitivePublicationRejection,
  contentIssue,
  publicationTextLength,
  outputUnavailable,
} from "../eligibility.js";
import { PublicationStatus, publicationStatuses } from "../status.js";
import { publicationTitleForOutput } from "../title.js";
import BilibiliContentFields from '../components/BilibiliContentFields.vue';
import { usePublicationPlatforms } from '../usePublicationPlatforms.js';
import { generationValues as platformGenerationValues, generationPatch, initialPlatformContent, platformCoverProfiles, publicationTitle, titleField, publicationContentInput } from '../platformContent.js';
import PublicationContentGenerator from "../components/PublicationContentGenerator.vue";
import PublishingCoverEditor from "../components/PublishingCoverEditor.vue";
import PublishingCoverCrop from "../components/PublishingCoverCrop.vue";
import { emptyCoverConfig, coverConfigFromReference, coverReference, coverMatchesRatio, coverMatchesProfile } from "../coverPreparation.js";
import PublishingExecutionHistory from "../components/PublishingExecutionHistory.vue";
import PublishingTaskLog from "../components/PublishingTaskLog.vue";
import { currentPublicationProgress } from "../executionPresentation.js";
import PublishingResourcePicker from "../components/PublishingResourcePicker.vue";
import PublishingRecoveryDialog from "../components/PublishingRecoveryDialog.vue";
import PublishingTerminationDialog from "../components/PublishingTerminationDialog.vue";
import AccountSummaryDialog from "../../accounts/components/AccountSummaryDialog.vue";
import WorkPreviewDialog from "../../work/components/WorkPreviewDialog.vue";
const client = createPublicationClient(),
  compose = createComposeClient(),
  accounts = createMediaAccountClient(),
  files = createFilesClient(),
  route = useRoute(),
  router = useRouter();
const blankFilters = () => ({
  search: "",
  status: "",
  platform: "",
  category_id: "",
  created_range: [],
});
const currentUser = ref(null);
const canPublish = computed(() => canRunLocalAgent(currentUser.value));
async function publicationUser() {
  const user = await createSessionClient().me();
  if (disposed) throw new Error("页面已离开，请重新打开任务列表");
  currentUser.value = user;
  if (!canRunLocalAgent(user)) throw new Error("管理员仅可查看和管理云端记录，不承担发布执行");
  return user;
}
const ownsTask = task => canPublish.value && String(task?.operator_id) === String(currentUser.value?.id);
const ownerReason = task => ownsTask(task) ? "" : "仅任务所属运营可操作，不能使用成员的浏览器现场";
const humanReason = task => ownerReason(task) || (nativePublicationDesktop() ? "" : "请在原任务所属电脑的安装版中处理人工验证");
const automaticScheduleReason = (task) => task.platform === "baidu" && task.scheduled_publish_at &&
  [PublicationStatus.Pending, PublicationStatus.Queued, PublicationStatus.Failed].includes(task.status)
    ? "百家号预约协议待核实，可使用手动发布" : "";
const pendingManualResult = task => task.failure_code === "MANUAL_SUBMISSION_PENDING";
const verificationReason = task => task.status === PublicationStatus.Uncertain ? ownerReason(task) : "";
const cancelReason = task => task.current_attempt_id ? ownerReason(task) : "";
function requireOwner(task) { if (!ownsTask(task)) throw new Error(ownerReason(task)); }
async function refreshActor() { currentUser.value = await createSessionClient().me(); return currentUser.value; }
const recoveryManagement = ref(false), recoveryEvidence = ref(null);
const terminationManagement = ref(false), terminationEvidence = ref(null);
const attempts = ref([]);
const executionHistoryError = ref("");
const refreshInFlight = ref(false);
const accountSummaryVisible = ref(false), accountSummaryId = ref("");
const workPreviewId = ref("");
function viewWork(id) {
  if (id) workPreviewId.value = String(id);
}
function openWorkDetail() {
  const id = workPreviewId.value;
  if (!id) return;
  workPreviewId.value = "";
  return router.push({ path: "/work", query: { work_id: id } });
}
function viewAccount(id) {
  if (!id) return;
  accountSummaryId.value = String(id);
  accountSummaryVisible.value = true;
}
const humanVisible=ref(false),humanTask=ref(null),humanUserId=ref(""),humanError=ref("");
const recoveryVisible=ref(false),recoveryTask=ref(null),recoveryError=ref("");
const terminationVisible = ref(false), terminationTask = ref(null), terminationAction = ref(""), terminationError = ref(""), terminationSubmitted = ref(false);
const summary = ref(null),
  advanced = ref(false);
const metricItems = computed(() => [
  { key: "", label: "全部任务", value: summary.value?.all ?? "—" },
  {
    key: PublicationStatus.AwaitingHuman,
    label: "等待人工",
    value: summary.value?.awaiting_human ?? "—",
    tone: "warning",
  },
  { key: PublicationStatus.Running, label: "执行中", value: summary.value?.running ?? "—" },
  {
    key: PublicationStatus.Uncertain,
    label: "结果待确认",
    value: summary.value?.uncertain ?? "—",
    tone: "warning",
  },
]);
function selectMetric(status) {
  filters.value.status = status;
  query();
}
const rows = ref([]),
  total = ref(0),
  page = ref(1),
  pageSize = ref(10),
  filters = ref(blankFilters()),
  applied = ref({ ...filters.value }),
  loading = ref(false),
  error = ref("");
const pageRoot = ref(null);
let listScroll = 0;
const view = ref("list"),
  detail = ref(null),
  categories = ref([]),
  busy = ref(false),
  formError = ref(""),
  editing = ref(null),
  form = ref(null),
  account = ref(null),
  output = ref(null),
  cover = ref(null),
  schedule = ref(""),
  picker = ref(""),
  baseline = ref(""),
  pendingRequest = ref(null);
const coverConfig = ref(emptyCoverConfig());
const platforms = usePublicationPlatforms();
const primaryProfile = computed(() => platformCoverProfiles(form.value?.platform)[0]);
const secondaryProfile = computed(() => platformCoverProfiles(form.value?.platform)[1]);
const secondaryPrefix = computed(() => form.value?.platform === 'bilibili' ? 'space' : 'portrait');
const portraitCover=ref(null), portraitCoverConfig=ref(emptyCoverConfig()), coverTarget=ref("horizontal");
const cropSource = ref(null);
const editedCoverDraftKey = ref('');
const coverDraftKey = computed(() => editing.value ? editedCoverDraftKey.value : form.value?.request_key);
const primarySlot = computed(() => form.value?.platform === 'bilibili' ? 'bilibili-feed' : 'baidu-landscape');
const secondarySlot = computed(() => form.value?.platform === 'bilibili' ? 'bilibili-space' : 'baidu-portrait');
watch([
  view,
  () => form.value?.request_key,
  () => form.value?.platform,
  () => form.value?.category_id,
  () => form.value?.composite_output_id,
], () => { cropSource.value = null; }, { flush: 'sync' });
const generationContext = computed(() => ({ rowKey: form.value?.request_key || String(editing.value?.id || ''), platform: form.value?.platform, categoryId: form.value?.category_id, outputId: form.value?.composite_output_id, identityKey: JSON.stringify([form.value?.media_account_id,coverConfig.value.method,coverConfig.value.template_id,coverConfig.value.published_revision]) }));
const generationValues = computed(() => platformGenerationValues(form.value?.platform,form.value?.content,coverConfig.value.title || ''));
function patchContent(patch) {
  if (frozen.value || !form.value) return;
  form.value.content = { ...form.value.content, ...patch };
  invalidate();
}
async function changePlatform(platform) {
  if (editing.value || frozen.value || platform === form.value.platform) return;
  if (form.value.media_account_id || publicationTitle(form.value.platform,form.value.content)) {
    const accepted = await feedback.confirmWarning({ title: '切换发布平台？', message: '账号和发布内容需要按新平台重新配置。', confirmText: '切换平台' });
    if (!accepted || frozen.value) return;
  }
  const category = form.value.category_id, previousOutput = output.value;
  form.value = emptyForm(platform);
  form.value.category_id = category;
  account.value = null; output.value = null; cover.value = null; portraitCover.value = null;
  coverConfig.value = emptyCoverConfig(); portraitCoverConfig.value = emptyCoverConfig();
  draftResourceIssue.value = {}; formError.value = ''; validationField.value = '';
  if (previousOutput?.platforms?.includes(platform)) setOutput(previousOutput);
}
function adoptGeneratedContent(field,value) {
 if (frozen.value || !form.value) return;
 if (field === 'cover_title') { updateCoverConfig({ ...coverConfig.value, title: value }); return; }
 try { patchContent(generationPatch(form.value.platform,form.value.content,field,value)); } catch(failure) { formError.value=failure.message; }
}

const videoVisible = ref(false), videoURL = ref(""), videoLoading = ref(false), videoError = ref("");
let videoSequence = 0;
async function previewOutput() {
  if (!output.value || videoLoading.value) return;
  const sequence = ++videoSequence;
  videoURL.value = "";
  videoError.value = "";
  videoLoading.value = true;
  videoVisible.value = true;
  try {
    const link = await compose.getComposeOutputVideoUrl(output.value.id);
    if (sequence === videoSequence && videoVisible.value) videoURL.value = publicObjectReadUrl(link?.url);
  } catch (error) {
    if (sequence === videoSequence && videoVisible.value) videoError.value = error.message || "暂时无法预览，请重试";
  } finally { if (sequence === videoSequence) videoLoading.value = false; }
}
function videoFailed(event) {
  if (videoVisible.value && videoURL.value && event.target.src === videoURL.value) {
    videoError.value = "视频暂时无法读取，请重试预览";
  }
}
function closeVideo(visible) {
  videoVisible.value = visible;
  if (!visible) { videoSequence++; videoLoading.value = false; videoURL.value = ""; }
}
const preview = ref(false);
const previewImages = ref([]);
function previewImage(path, label, originalReclaimed = false) {
  if (!path) return;
  const src = files.resourceURL({ resource_path: path });
  previewImages.value = [{
    src, label,
    downloadUrl: originalReclaimed ? undefined : `${src}?download=1`,
    downloadUnavailable: originalReclaimed ? '任务原图已清理' : '',
  }];
  preview.value = true;
}
const source = ref(false),
  detailReturn = ref("list");
const editingFromDetail = computed(() => !!editing.value && detail.value?.id === editing.value.id);
const outputDetailVisible = ref(false);
watch([view, () => detail.value?.id], () => { outputDetailVisible.value = false; });
const columns = computed(() => [
  { colKey: "id", title: "任务 ID", width: 80 },
  { colKey: "content", title: "发布内容", width: 280 },
  { colKey: "platform", title: "平台 / 类目", width: 120 },
  { colKey: "account", title: "发布账号", width: 180 },
  { colKey: "status", title: "状态", width: 120 },
  { colKey: "created_at", title: "创建时间", width: 170 },
  { colKey: "op", title: "操作", width: taskOperationWidth.value, fixed: "right" },
]);
watch(view, async (next, previous) => {
  const container = pageRoot.value?.closest(".content-area");
  if (previous === "list") listScroll = container?.scrollTop || 0;
  await nextTick();
  if (container) container.scrollTop = next === "list" ? listScroll : 0;
});
const categoryOptions = computed(() =>
  categories.value.map((c) => ({ label: c.name, value: String(c.id) })),
);
const frozen = computed(() => busy.value || !!pendingRequest.value);
const dirty = computed(
  () =>
    form.value &&
    JSON.stringify({ form: form.value, schedule: schedule.value, cover_config:coverConfig.value,portrait_cover_config:portraitCoverConfig.value }) !==
      baseline.value,
);
const statusLabel = (v) => publicationStatuses[v] || v;
const bilibiliVisibilityLabels = { public: "公开可见", private: "仅自己可见" };
const categoryName = (id) =>
  categories.value.find((c) => String(c.id) === String(id))?.name || "—";
const emptyForm = (platform = 'baidu') => ({
  request_key: crypto.randomUUID(),
  platform,
  category_id: "",
  media_account_id: "",
  composite_output_id: "",
  content: {
    description: "",
    cover_file_id: "",
    portrait_cover_file_id: "",
    topics: "",
    declaration: "",
    confirmed: false,
    ...(platform === 'bilibili' ? initialPlatformContent(platform,platforms.ruleFor(platform)) : {}),
  },
});
let loadSequence = 0;
async function load({ background = false } = {}) {
  const n = ++loadSequence;
  if (!background) {
    loading.value = true;
    error.value = "";
  }
  try {
    const data = await client.list({
      ...applied.value,
      ...createdRangeParams(applied.value.created_range),
      created_range: undefined,
      page: page.value,
      page_size: pageSize.value,
    });
    if (n !== loadSequence) return;
    rows.value = data.items;
    total.value = data.total;
    summary.value = data.summary;
    error.value = "";
  } catch (e) {
    if (n === loadSequence) error.value = e.message;
  } finally {
    if (n === loadSequence && !background) loading.value = false;
  }
}
function query() {
  applied.value = { ...filters.value };
  page.value = 1;
  load();
}
function invalidate() {
  formError.value = "";
  validationField.value = "";
  if (form.value) form.value.content.confirmed = false;
}
async function changeCategory(category) {
  if (frozen.value || String(category) === String(form.value.category_id)) return;
  if (account.value || output.value) {
    if (
      !(await feedback.confirmWarning({
        title: "更换发布类目",
        message: "账号、成片和内容将清空，请重新核对。",
        confirmText: "更换",
      }))
    )
      return;
  }
  draftResourceIssue.value = {};
  form.value = emptyForm(form.value.platform);
  form.value.category_id = category;
  account.value = null;
  output.value = null;
  cover.value = null;
  portraitCover.value=null;
  portraitCoverConfig.value=emptyCoverConfig();
  coverConfig.value = emptyCoverConfig();
  schedule.value = "";
}
function initializeCreate() {
  source.value = false;
  editing.value = null;
  detail.value = null;
  attempts.value = [];
  account.value = null;
  output.value = null;
  cover.value = null;
  portraitCover.value=null;
  portraitCoverConfig.value=emptyCoverConfig();
  coverConfig.value = emptyCoverConfig();
  schedule.value = "";
  form.value = emptyForm();
  formError.value = "";
  validationField.value = "";
  pendingRequest.value = null;
  baseline.value = JSON.stringify({ form: form.value, schedule: "", cover_config:coverConfig.value,portrait_cover_config:portraitCoverConfig.value });
  view.value = "form";
}
const validationField = ref("");
const draftPersistent = ref(false), draftReady = ref(false);
const draftResourceIssue = ref({}), draftConflict = ref(false);
let draftClient = null;
function draftPayload() {
  return capturePublicationDraft(form.value, schedule.value, cover.value, pendingRequest.value, coverConfig.value,portraitCover.value,portraitCoverConfig.value);
}
async function openCreate(sourceOutput = null, copyInput = null, copyUserId = null) {
  if (busy.value) return false;
  busy.value = true;
  draftReady.value = false;
  error.value = "";
  try {
    const user = await publicationUser();
    if (disposed) return false;
    if (copyInput && String(user.id) !== String(copyUserId)) throw new Error("登录账号已变化，已丢弃原账号的复制内容，请重新打开任务列表");
    const verifyOwner = async () => {
      const current = await publicationUser();
      if (disposed) throw new Error("页面已离开，已丢弃迟到内容");
      if (String(current.id) !== String(user.id)) throw new Error("登录账号已变化，原草稿和复制内容未写入，请重新打开任务列表");
    };
    draftClient = createPublicationDraftClient({ userId: user.id });
    draftPersistent.value = draftClient.persistent;
    const previous = await draftClient.get();
    let choice = null;
    if (previous.payload) {
      choice = await choosePublicationDraft(previous.saved_at);
      if (!choice) return false;
    }
    await verifyOwner();
    if (choice === "restart") {
      await draftClient.clear();
      await verifyOwner();
    }
    let copiedOutput = null;
    if (choice !== "continue" && copyInput?.composite_output_id) {
      copiedOutput = await readPublicationOutput(copyInput.platform, copyInput.category_id, copyInput.composite_output_id).catch(() => null);
      await verifyOwner();
    }
    initializeCreate();
    draftResourceIssue.value = {};
    draftConflict.value = false;
    if (choice === "continue") await restoreDraft(previous.payload);
    else if (copyInput) {
      form.value.platform = copyInput.platform;
      form.value.category_id = String(copyInput.category_id);
      if (copiedOutput) setOutput(copiedOutput);
      form.value.composite_output_id = String(copyInput.composite_output_id || "");
      form.value.content = { ...form.value.content, ...initialPlatformContent(copyInput.platform,platforms.ruleFor(copyInput.platform)), ...JSON.parse(JSON.stringify(copyInput.content)), confirmed: false };
      updateOutputIssue();
      feedback.toast.info("已带入原成片和发布内容，请选择账号并核对内容。");
    } else if (sourceOutput?.id) {
      source.value = true;
      setOutput(sourceOutput);
      form.value.category_id = String(sourceOutput.category_id);
    }
    baseline.value = JSON.stringify({ form: form.value, schedule: schedule.value, cover_config:coverConfig.value,portrait_cover_config:portraitCoverConfig.value });
    draftReady.value = true;
    return true;
  } catch (e) {
    if (disposed) return false;
    error.value = e.message || "无法读取续编，原输入已保留，请重试";
    if (view.value === "form") formError.value = error.value;
    return false;
  } finally { busy.value = false; }
}
async function readPublicationOutput(platform, category, id) {
  const page = await client.outputs({ platform, category_id: category, output_ids: String(id), page: 1, page_size: 1 });
  const row = page.items.find(item => String(item.composite_output_id ?? item.id) === String(id));
  return typeof row?.occupied === "boolean" ? { ...row, id: String(id) } : null;
}
function updateOutputIssue() {
  if (!form.value.composite_output_id) {
    delete draftResourceIssue.value.output;
    return;
  }
  draftResourceIssue.value.output = output.value
    ? outputUnavailable(output.value, form.value.category_id, account.value, form.value.platform)
    : "原成片不可用，填写内容已保留";
}
async function restoreDraft(payload) {
  if (!payload?.form?.content || !payload.form.request_key || !['baidu','bilibili'].includes(payload.form.platform)) throw new Error("续编输入无法读取，请保留原草稿后核对");
  form.value = capturePublicationDraft(payload.form, payload.schedule, null, null).form;
  coverConfig.value = payload.cover_config || (form.value.content.cover_render ? coverConfigFromReference(form.value.content.cover_render) : emptyCoverConfig());
  portraitCoverConfig.value=payload[secondaryPrefix.value+'_cover_config'] || emptyCoverConfig();
  schedule.value = String(payload.schedule || "");
  pendingRequest.value = payload.pending_request || null;
  // Restoring user input never re-confirms resources or replaces human text.
  if (!pendingRequest.value) form.value.content.confirmed = false;
  const results = await Promise.allSettled([
    form.value.media_account_id ? accounts.get(form.value.media_account_id) : null,
    form.value.composite_output_id ? readPublicationOutput(form.value.platform, form.value.category_id, form.value.composite_output_id) : null,
    payload.image_asset_id ? createImageClient().getImageAsset(payload.image_asset_id) : null,
    form.value.content.cover_render ? createImageClient().getCover(form.value.content.cover_file_id) : null,
  ]);
  const [a, o, c, artwork] = results.map(result => result.status === "fulfilled" ? result.value : null);
  account.value = a;
  output.value = o;
  if (form.value.media_account_id) draftResourceIssue.value.account = !a ? "原账号不可用，请恢复原账号或重新选择" : accountUnavailable(a, form.value.category_id, currentUser.value?.id,form.value.platform);
  updateOutputIssue();
  if (form.value.content.cover_file_id) {
    cover.value = { id: form.value.content.cover_file_id, image_asset_id: String(payload.image_asset_id || ""), origin: String(payload.cover_origin || ""), output_id: String(payload.cover_output_id || ""), name: "原封面暂不可用" };
    const thumbnail = output.value?.thumbnail;
    if (artwork && JSON.stringify(coverReference(artwork)) === JSON.stringify(form.value.content.cover_render)) {
      cover.value = {...artwork.file,origin:"template"};
      coverConfig.value = payload.cover_config || coverConfigFromReference(form.value.content.cover_render, artwork.snapshot);
    } else if (payload.cover_origin === "output" && String(payload.cover_output_id) === form.value.composite_output_id && thumbnail && String(thumbnail.file_id) === form.value.content.cover_file_id) {
      cover.value = { ...thumbnail, id: String(thumbnail.file_id), origin: "output", output_id: form.value.composite_output_id, name: "成片封面" };
    } else if (c && String(c.file_id) === form.value.content.cover_file_id && c.enabled && c.allow_as_cover && (!c.category_ids?.length || c.category_ids.map(String).includes(form.value.category_id))) {
      cover.value = { ...c, id: c.file_id, image_asset_id: c.id };
    } else {
      draftResourceIssue.value.cover = "原封面不可用，请恢复原图片或重新选择";
    }
  }
  await restorePortraitCover(payload);
  feedback.toast.info("已恢复填写，请重新核对内容；不可用资源已在对应位置标明。");
}
async function restorePortraitCover(payload) {
  portraitCover.value = null;
  const id = form.value.content[secondaryProfile.value.file];
  if (!id) return;
  try {
    const ref = form.value.content[secondaryProfile.value.render];
    if (ref) {
      const item = await createImageClient().getCover(id);
      if (JSON.stringify(coverReference(item)) !== JSON.stringify(ref))
        throw new Error();
      portraitCover.value = { ...item.file, origin: "template" };
      portraitCoverConfig.value =
        payload[secondaryPrefix.value+'_cover_config'] ||
        coverConfigFromReference(ref, item.snapshot);
    } else if (
      payload[secondaryPrefix.value+'_cover_origin'] === "output" &&
      String(output.value?.thumbnail?.file_id) === id
    ) {
      portraitCover.value = {
        ...output.value.thumbnail,
        id,
        origin: "output",
        output_id: form.value.composite_output_id,
      };
    } else if (!payload[secondaryPrefix.value+'_image_asset_id'] && ['cropped_output', 'publication_crop'].includes(payload[secondaryPrefix.value+'_cover_origin'])) {
      const origin = payload[secondaryPrefix.value+'_cover_origin'];
      const outputID = payload[secondaryPrefix.value+'_cover_output_id'];
      if (origin === 'cropped_output' && outputID !== form.value.composite_output_id) throw new Error();
      const item = await files.get(id);
      if (item.metadata?.origin_type !== 'publication_crop') throw new Error();
      portraitCover.value = { ...item, ...item.metadata, id, origin, output_id: outputID };
    } else {
      const item = await createImageClient().getImageAsset(
        payload[secondaryPrefix.value+'_image_asset_id'],
      );
      if (
        String(item.file_id) !== id ||
        !item.enabled ||
        !item.allow_as_cover ||
        (item.category_ids?.length &&
          !item.category_ids.map(String).includes(form.value.category_id))
      )
        throw new Error();
      const origin = payload[secondaryPrefix.value+'_cover_origin'];
      const outputID = payload[secondaryPrefix.value+'_cover_output_id'];
      if (origin === "cropped_output" && outputID !== form.value.composite_output_id) throw new Error();
      portraitCover.value = {
        ...item,
        id,
        item_asset_id: item.id,
        image_asset_id: item.id,
        ...(origin === "cropped_output" && { origin, output_id: outputID }),
      };
    }
    if (!coverMatchesRatio(portraitCover.value,...secondaryProfile.value.aspect)) throw new Error();
  } catch {
    draftResourceIssue.value.portrait_cover =
      "原竖版封面不可用，请重新选择或生成";
  }
}
watch([form, schedule, pendingRequest, coverConfig,portraitCoverConfig], () => {
  if (draftReady.value && draftClient && view.value === "form" && !editing.value && !busy.value) {
    const hasInput = form.value.category_id || form.value.media_account_id || form.value.composite_output_id || publicationTitle(form.value.platform,form.value.content) || schedule.value;
    draftClient.remember(hasInput ? draftPayload() : null);
  }
}, { deep: true });
async function saveDraft() {
  if (busy.value || !draftReady.value || editing.value) return false;
  busy.value = true;
  formError.value = "";
  validationField.value = "";
  try {
    await draftClient.save(draftPayload());
    baseline.value = JSON.stringify({ form: form.value, schedule: schedule.value, cover_config:coverConfig.value,portrait_cover_config:portraitCoverConfig.value });
    feedback.toast.success(draftPersistent.value ? "草稿已保存，重启后可继续；不占用成片" : "已暂存当前填写；刷新、关闭或退出后清空");
    return true;
  } catch (e) { draftConflict.value = e.code === "draft_revision_conflict"; formError.value = e.message || "保存失败，填写内容已保留"; return false; }
  finally { busy.value = false; }
}
async function reloadDraft() {
  if (busy.value || editing.value || !draftClient) return;
  if (!(await feedback.confirmWarning({ title: "读取最新草稿？", message: "最新草稿会替换当前填写，当前未保存修改将丢失。", confirmText: "读取最新草稿", cancelText: "保留当前填写" }))) return;
  busy.value = true;
  formError.value = "";
  validationField.value = "";
  try {
    const current = await draftClient.get({ reload: true });
    draftResourceIssue.value = {};
    if (current.payload) await restoreDraft(current.payload);
    else initializeCreate();
    draftConflict.value = false;
    baseline.value = JSON.stringify({ form: form.value, schedule: schedule.value, cover_config:coverConfig.value,portrait_cover_config:portraitCoverConfig.value });
  } catch (e) { formError.value = e.message || "读取失败，填写内容已保留"; }
  finally { busy.value = false; }
}
async function clearCreatedDraft() {
  if (!draftClient || editing.value) return "";
  let warning = "";
  try { await draftClient.clear(); }
  catch (e) { warning = `任务已创建；续编未清除，请重新打开后核对原任务。${e.message || ""}`; }
  draftReady.value = false;
  return warning;
}

async function openDetail(row) {
  loading.value = true;
  error.value = "";
  try {
    const [task, history] = await Promise.all([
      client.get(row.id),
      client.attempt(row.id).then(value => ({ value }), error => ({ error })),
    ]);
    if (detail.value?.id !== task.id) attempts.value = [];
    detail.value = task;
    const batchReturn = batchTaskReturn(route.query);
    if (task.batch_id && batchReturn?.query.id === task.batch_id) detailReturn.value = "batch";
    applyExecutionHistory(history);
    view.value = "detail";
  } catch (e) {
    error.value = e.message;
  } finally {
    loading.value = false;
  }
}
function applyExecutionHistory(history) {
  if (history.error) {
    executionHistoryError.value = history.error.message || '执行记录暂时无法读取';
    return;
  }
  attempts.value = history.value;
  executionHistoryError.value = "";
}
const startable = (task) => task.status === PublicationStatus.Pending && !task.current_attempt_id && !task.authorized_at && !task.cancel_requested_at;
const editable = (task) => startable(task) || task.status === PublicationStatus.Failed && task.can_edit_failed === true;
const retryable = (task) => task.status === PublicationStatus.Failed && !task.cancel_requested_at;
const cancellable = (task) => task.can_cancel === true && !task.cancel_requested_at;
const abandonable = (task) => task.status === PublicationStatus.Failed && !!task.current_attempt_id;
const copyable = (task) => [PublicationStatus.Failed, PublicationStatus.Published, PublicationStatus.Cancelled, PublicationStatus.Abandoned].includes(task.status);
function taskCan(task, action, legacy) {
  return Array.isArray(task.allowed_actions) ? task.allowed_actions.includes(action) : legacy;
}
const manualCheckRunning = task => task?.status === PublicationStatus.Reviewing && !!task.manual_check_requested_at;
const checkRetryAvailable = task => task?.status === PublicationStatus.Reviewing && task.check_retry_available === true;
const displayStatus = task => manualCheckRunning(task) ? PublicationStatus.Running : task.status;
const publicationProgress = computed(() => currentPublicationProgress(detail.value,
  attempts.value.find(attempt => attempt.id === detail.value?.current_attempt_id)));
function taskActions(task, linkedDetail = false) {
  const actions = [];
  function add(key, label, show, { reason = "", primary = false, danger = false } = {}) {
    if (show) actions.push({ key, label, reason, primary, danger, disabled: busy.value || !!reason });
  }
  add("start", "执行", canPublish.value && taskCan(task, "start", startable(task)), { reason: ownerReason(task) || automaticScheduleReason(task), primary: true });
  add("resume", "去处理", canPublish.value && taskCan(task, "resume", task.status === PublicationStatus.AwaitingHuman), {
    reason: humanReason(task), primary: true,
  });
  const rechecking = manualCheckRunning(task);
  add("recheck", rechecking ? "检验中" : "人工检验",
    nativePublicationDesktop() && ownsTask(task) && (rechecking || checkRetryAvailable(task)),
    { reason: rechecking ? "正在核验原稿" : "", primary: true });
  add("resolve", task.status === PublicationStatus.Reviewing || pendingManualResult(task) ? "补录结果" : "核实结果",
    taskCan(task, "resolve", [PublicationStatus.Uncertain, PublicationStatus.Reviewing].includes(task.status)),
    { reason: verificationReason(task), primary: true });
  add("manual_publish", "手动发布", nativePublicationDesktop() && ownsTask(task) && taskCan(task, "manual_publish", false));
  const retryReason = ownerReason(task) || automaticScheduleReason(task) || (platforms.ruleFor(task.platform)?.enabled === false ? "当前平台尚未开放发布" : "");
  add("retry", "重试", canPublish.value && taskCan(task, "retry", retryable(task)), { reason: retryReason, primary: true });
  add("edit", "编辑", taskCan(task, "edit", editable(task)));
  add("cancel", "终止", taskCan(task, "cancel", cancellable(task)), { reason: cancelReason(task), danger: true });
  add("abandon", "放弃", taskCan(task, "abandon", abandonable(task)), { danger: true });
  if (!linkedDetail) {
    add("work", "查看作品", !!task.work_id);
    add("copy", "复制", canPublish.value && taskCan(task, "copy", copyable(task)), { reason: ownerReason(task) });
    add("detail", "详情", true);
  }
  return actions;
}
const taskOperationWidth = computed(() => {
  const failedWidth = opColumnWidth(["重试", "编辑", "放弃", "复制", "详情"], { variant: "text", primary: true });
  return rows.value.reduce((width, row) => {
    const actions = taskActions(row);
    const primaryCount = actions.filter(action => action.primary).length;
    const baseWidth = opColumnWidth(actions.map(action => action.label), {
      variant: "text",
      primary: primaryCount > 0,
    });
    // The width helper includes the wider padding for one primary action.
    return Math.max(width, baseWidth + Math.max(0, primaryCount - 1) * 12);
  }, failedWidth);
});

function detailTaskActions(task) {
  const actions = taskActions(task, true);
  const footerActions = detailReturn.value === "batch"
    ? actions
    : actions.filter(action => action.key === "manual_publish" || (action.key === "resolve" && pendingManualResult(task)) ||
      (task.status === PublicationStatus.Failed && editable(task) && ["edit", "retry"].includes(action.key)));
  return footerActions.sort((left, right) => Number(left.primary) - Number(right.primary));
}

function runTaskAction(key, task) {
  switch (key) {
    case "start": return startExecution(task);
    case "resume": return openHumanScene(task);
    case "manual_publish": return startManualPublication(task);
    case "resolve": return openVerification(task);
    case "recheck": return requestManualCheck(task);
    case "retry": return retryExecution(task);
    case "edit": return edit(task);
    case "cancel": return openTermination(task, "cancel");
    case "abandon": return openTermination(task, "abandon");
    case "work": return viewWork(task.work_id);
    case "copy": return copyTask(task);
    case "detail": detailReturn.value = "list"; return openDetail(task);
  }
}
async function refreshActionResult() {
  if (view.value === "detail" && detail.value?.id) return openDetail(detail.value);
  return load();
}
async function requestManualCheck(task) {
  if (busy.value || !nativePublicationDesktop() || !ownsTask(task) || !checkRetryAvailable(task)) return;
  busy.value = true;
  error.value = "";
  try {
    await client.recheck(task.id, { expected_revision: task.revision });
    if (!disposed) await refreshActionResult();
  } catch (e) {
    if (!disposed) feedback.toast.error(e.message || "人工检验未能发起，请核对任务状态后再试");
  } finally {
    busy.value = false;
  }
}
async function copyTask(row) {
  if (busy.value) return;
  busy.value = true; error.value = '';
  let input, userId;
  try {
    userId = String((await publicationUser()).id);
    if (disposed) return;
    requireOwner(await client.get(row.id));
    input = await client.copy(row.id, row.revision);
  }
  catch (e) { if (!disposed) { await load(); error.value = e.message; } }
  finally { busy.value = false; }
  if (input && !disposed) await openCreate(null, input, userId);
}

async function openTermination(row, action) {
  if (busy.value) return;
  busy.value = true; error.value = '';
  try {
    await refreshActor();
    const task = await client.get(row.id);
    if (action === 'cancel' && cancelReason(task)) throw new Error(cancelReason(task));
    terminationManagement.value = !ownsTask(task);
    terminationEvidence.value = null;
    if (action === 'abandon' && terminationManagement.value) {
      terminationEvidence.value = recordedPublicationEvidence(task, await client.attempt(task.id));
      if (!terminationEvidence.value?.no_publishable_work) throw new Error('原尝试缺少安全结束且未投稿的记录，请由任务所属运营先核实');
    }
    if (task.revision !== row.revision || !(action === 'cancel' ? taskCan(task, 'cancel', cancellable(task)) : action === 'abandon' && taskCan(task, 'abandon', abandonable(task)))) throw new Error('任务内容或状态已变化，请核对更新后的列表再操作');
    terminationTask.value = JSON.parse(JSON.stringify(task));
    terminationAction.value = action; terminationError.value = ''; terminationSubmitted.value = false; terminationVisible.value = true;
  } catch (e) { await load(); feedback.toast.error(e.message); }
  finally { busy.value = false; }
}
async function saveTermination(input) {
  if (busy.value || terminationSubmitted.value || !terminationTask.value) return;
  busy.value = true; terminationError.value = ''; terminationSubmitted.value = true;
  try {
    const action = terminationAction.value;
    const result = await client[action](terminationTask.value.id, input);
    terminationVisible.value = false;
    await refreshActionResult();
    feedback.toast.success(action === 'abandon' ? '已安全放弃，成片占用已释放' : result.status === PublicationStatus.Cancelled ? '已终止任务，保留成片占用' : '已请求安全停止，等待执行端确认；请查看任务结果');
  } catch (e) {
    await load();
    terminationError.value = e.message + '；请保留依据，返回任务列表查询核对结果。';
  } finally { busy.value = false; }
}
async function startExecution(row) {
  if (busy.value) return;
  busy.value = true;
  error.value = "";
  try {
    await publicationUser();
    const task = await client.get(row.id);
    requireOwner(task);
    if (automaticScheduleReason(task)) throw new Error(automaticScheduleReason(task));
    if (!taskCan(task, "start", startable(task)) || task.revision !== row.revision) throw new Error("任务内容或状态已变化，请核对更新后的列表再操作");
    if (!(await feedback.confirmWarning({title:"确认执行发布",message:`将使用账号「${task.resources.account_name}」自动发布此任务。请确认文案、封面和声明；执行后不能再编辑。`,confirmText:"确认执行"}))) return;
    await client.start(task.id, {expected_revision: task.revision});
    await refreshActionResult();
    feedback.toast.success("已授权执行，等待所属用户的 Agent 领取");
  } catch (e) {
    const message = e.message;
    // Read back state after an uncertain response; never resend authorization.
    await load();
    error.value = message;
  } finally { busy.value = false; }
}
async function startManualPublication(row) {
  if (busy.value) return;
  busy.value = true;
  error.value = "";
  try {
    const [task, user] = await Promise.all([client.get(row.id), publicationUser()]);
    if (disposed) return;
    requireOwner(task);
    if (task.revision !== row.revision || !taskCan(task, "manual_publish", false)) {
      throw new Error("任务内容或状态已变化，请刷新后核对");
    }
    if (!(await feedback.confirmWarning({
      title: "手动发布",
      message: "桌面端将打开对应账号的浏览器窗口并上传、填表。请在平台窗口核对内容后手动提交，再回到任务补录结果。",
      confirmText: "手动发布",
    }))) return;
    if (disposed) return;
    await prepareManualPublication({ task, userId: String(user.id) });
    if (disposed) return;
    await refreshActionResult();
    feedback.toast.success("已请求准备手动发布，请留意平台窗口和任务进度");
  } catch (e) {
    if (!disposed) {
      await refreshActionResult();
      error.value = e.message || "无法准备手动发布，请核对当前任务状态";
    }
  } finally {
    busy.value = false;
  }
}
async function openHumanScene(row) {
  if (busy.value) return;
  busy.value=true;error.value='';
  try {
    const [task,user]=await Promise.all([client.get(row.id),publicationUser()]);
    if (disposed) return;
    requireOwner(task);
    if (humanReason(task)) throw new Error(humanReason(task));
    if (!taskCan(task, "resume", task.status===PublicationStatus.AwaitingHuman) || !task.current_attempt_id) throw new Error('任务状态已变化，请刷新后核对');
    await handlePublicationHuman({task,userId:String(user.id)});
    if (disposed) return;
    humanTask.value=task;humanUserId.value=String(user.id);humanError.value='';humanVisible.value=true;
  } catch(e) {if (!disposed) error.value=e.message || '原发布现场不可用，请刷新后核实原任务';}
  finally {busy.value=false;}
}
async function continueHumanScene() {
  if (busy.value || !humanTask.value) return;
  busy.value=true;humanError.value='';
  try {
    const user=await publicationUser();
    if (disposed) return;
    if (String(user.id)!==humanUserId.value) throw new Error('登录身份已变化，请关闭后重新打开原任务');
    requireOwner(humanTask.value);
    await handlePublicationHuman({task:humanTask.value,userId:humanUserId.value,resume:true});
    if (disposed) return;
    humanVisible.value=false;
    feedback.toast.success('已继续原发布尝试，请在任务中查看后续结果');
    await load();
    if (view.value==='detail' && detail.value?.id===humanTask.value.id) detail.value=await client.get(humanTask.value.id);
  } catch(e) {if (!disposed) humanError.value=e.message || '未收到继续确认，请保留原现场后重试';}
  finally {busy.value=false;}
}
async function openVerification(row) {
  if (busy.value) return;
  busy.value = true;
  error.value = "";
  try {
    await refreshActor();
    const task = await client.get(row.id);
    if (verificationReason(task)) throw new Error(verificationReason(task));
    recoveryManagement.value = !ownsTask(task);
    recoveryEvidence.value = null;
    if (recoveryManagement.value) {
      recoveryEvidence.value = recordedPublicationEvidence(task, await client.attempt(task.id));
      if (!recoveryEvidence.value?.scene_closed) throw new Error("原尝试缺少安全结束记录，请由任务所属运营先核实");
    }
    if (!taskCan(task, "resolve", [PublicationStatus.Uncertain,PublicationStatus.Reviewing].includes(task.status))) throw new Error("任务状态已变化，请核对列表后操作");
    recoveryTask.value = JSON.parse(JSON.stringify(task));
    recoveryError.value = "";
    recoveryVisible.value = true;
  } catch (e) {
    const message = e.message;
    await load();
    error.value = message;
  } finally { busy.value = false; }
}
async function saveVerification(input) {
  if(busy.value || !recoveryTask.value)return;
  busy.value=true;recoveryError.value='';
  const task=recoveryTask.value;
  try {
    await client.resolve(task.id,input);
    recoveryVisible.value=false;
    await refreshActionResult();
    feedback.toast.success('已保存核实结果，原尝试与资源占用保留');
  } catch(e) {
    // Preserve the form. A missing response is not a reason to resend a write.
    recoveryError.value=e.message+'；请保留依据，关闭后在任务列表查询核对结果。';
  } finally {busy.value=false;}
}
async function retryExecution(row) {
  if (busy.value) return;
  busy.value = true;
  error.value = "";
  try {
    await publicationUser();
    const task = await client.get(row.id);
    requireOwner(task);
    if (automaticScheduleReason(task)) throw new Error(automaticScheduleReason(task));
    if (!taskCan(task, "retry", retryable(task)) || task.revision !== row.revision) throw new Error("任务内容或状态已变化，请核对更新后的列表再操作");
    if (!(await feedback.confirmWarning({title:"重试任务",message:"确认原尝试无可发布稿件、执行现场已结束。将复查原账号、成片、封面与内容，沿用本任务重新执行；历史尝试与占用保留。",confirmText:"确认重试"}))) return;
    await client.retry(task.id, {expected_revision: task.revision});
    await refreshActionResult();
    feedback.toast.success("原任务已重新排队，等待所属用户的 Agent 领取");
  } catch (e) {
    await refreshActionResult();
    if (!disposed) feedback.toast.error(e.message || "重试未完成，请核对任务状态");
  } finally { busy.value = false; }
}
async function edit(row) {
  busy.value = true;
  error.value = "";
  try {
    const v = await client.get(row.id);
    if (!taskCan(v, "edit", editable(v)))
      throw Error("当前任务已不能编辑，请刷新列表");
    const [a, o] = await Promise.all([
      accounts.get(v.media_account_id),
      compose.getComposeOutput(v.composite_output_id),
    ]);
    draftReady.value = false;
    draftResourceIssue.value = {};
    draftConflict.value = false;
    editing.value = v;
    editedCoverDraftKey.value = crypto.randomUUID();
    account.value = a;
    output.value = o.output;
    cover.value = {
      id: v.content.cover_file_id,
      name: v.resources.cover_name,
      resource_path: v.resources.cover_resource_path,
    };
    coverConfig.value = v.content.cover_render ? coverConfigFromReference(v.content.cover_render,v.resources.cover_render) : emptyCoverConfig();
    if(v.content.cover_render) cover.value.origin="template";
    const secondary = platformCoverProfiles(v.platform)[1];
    const prefix=v.platform === 'bilibili' ? 'space_cover' : 'portrait_cover';
    portraitCover.value={id:v.content[secondary.file],name:v.resources[prefix+'_name'],resource_path:v.resources[prefix+'_resource_path']};
    portraitCoverConfig.value=v.content[secondary.render] ? coverConfigFromReference(v.content[secondary.render],v.resources[secondary.render]) : emptyCoverConfig();
    form.value = {
      request_key: v.request_key,
      platform: v.platform,
      category_id: v.category_id,
      media_account_id: v.media_account_id,
      composite_output_id: v.composite_output_id,
      content: { ...v.content },
    };
    schedule.value = publicationScheduleInput(v.scheduled_publish_at);
    baseline.value = JSON.stringify({
      form: form.value,
      schedule: schedule.value,
      cover_config:coverConfig.value,portrait_cover_config:portraitCoverConfig.value,
    });
    formError.value = "";
  validationField.value = "";
    pendingRequest.value = null;
    view.value = "form";
  } catch (e) {
    error.value = e.message;
  } finally {
    busy.value = false;
  }
}
function setOutput(row) {
  const backgroundChanged=String(output.value?.id || "")!==String(row?.id || "") || String(output.value?.thumbnail?.file_id || "")!==String(row?.thumbnail?.file_id || "");
  const field=titleField(form.value.platform);
  form.value.content[field] = publicationTitleForOutput(form.value.content[field] || '', output.value, row);
  output.value = row;
  if(portraitCoverConfig.value.method==="template" && portraitCoverConfig.value.background_mode==="business" && portraitCoverConfig.value.background_source==="output" && backgroundChanged)clearPortraitCover();
  else if (backgroundChanged && ["output", "cropped_output"].includes(portraitCover.value?.origin)) clearPortraitCover();
  form.value.composite_output_id = row ? String(row.id) : "";
  if (coverConfig.value.method === "template" && coverConfig.value.background_mode === "business" && coverConfig.value.background_source === "output" && backgroundChanged) {
    clearRenderedCover();
  } else if (coverConfig.value.method === "image" && (!cover.value || cover.value.origin === "output")) {
    const thumbnail = row?.thumbnail;
    cover.value = thumbnail?.file_id && coverMatchesRatio(thumbnail,...primaryProfile.value.aspect) ? { ...thumbnail, id: String(thumbnail.file_id), origin: "output", output_id: String(row.id), name: "成片封面" } : null;
    form.value.content.cover_file_id = cover.value ? cover.value.id : "";
    delete draftResourceIssue.value.cover;
  }
}
function clearRenderedCover() {
  cover.value=null;
  form.value.content.cover_file_id="";
  delete form.value.content.cover_render;
  delete draftResourceIssue.value.cover;
  invalidate();
}
function updateCoverConfig(config) {
  if(frozen.value || JSON.stringify(config)===JSON.stringify(coverConfig.value))return;
  coverConfig.value=config;
  clearRenderedCover();
  if(config.method==="image")useOutputCover();
}
function useOutputCover() {
  if(frozen.value || !output.value?.thumbnail?.file_id || !coverMatchesRatio(output.value.thumbnail,...primaryProfile.value.aspect))return;
  const thumbnail=output.value.thumbnail;
  const previous=reviewedInput();
  cover.value={...thumbnail,id:String(thumbnail.file_id),origin:"output",output_id:String(output.value.id),name:"成片封面"};
  form.value.content.cover_file_id=cover.value.id;
  delete form.value.content.cover_render;
  delete draftResourceIssue.value.cover;
  if(reviewedInput()!==previous)invalidate();
}
function useRenderedCover(artwork) {
  if(frozen.value || coverConfig.value.method!=="template")return;
  cover.value={...artwork.file,origin:"template"};
  form.value.content.cover_file_id=String(artwork.file.id);
  form.value.content.cover_render=coverReference(artwork);
  delete draftResourceIssue.value.cover;
  invalidate();
}
function reviewedInput() {
  const { confirmed, ...content } = form.value.content;
  return JSON.stringify({ platform: form.value.platform, category: form.value.category_id, account: form.value.media_account_id, output: form.value.composite_output_id, content });
}
function clearPortraitCover() {
  portraitCover.value = null;
  form.value.content[secondaryProfile.value.file] = "";
  delete form.value.content[secondaryProfile.value.render];
  delete draftResourceIssue.value.portrait_cover;
  invalidate();
}
function updatePortraitConfig(config) {
  if (
    frozen.value ||
    JSON.stringify(config) === JSON.stringify(portraitCoverConfig.value)
  )
    return;
  portraitCoverConfig.value = config;
  clearPortraitCover();
  if (config.method === "image") usePortraitOutput();
}
function choosePortraitOutput() {
  const image = output.value?.thumbnail;
  if (frozen.value || !image?.file_id) return;
  if (coverMatchesRatio(image, ...secondaryProfile.value.aspect)) {
    usePortraitOutput();
  } else if (image.resource_path) {
    cropSource.value = { ...image, origin: "cropped_output", output_id: String(output.value.id) };
  }
}
function usePortraitOutput() {
  const image = output.value?.thumbnail;
  if (frozen.value || !image?.file_id || !coverMatchesRatio(image, ...secondaryProfile.value.aspect)) return;
  setPortraitImage({ ...image, origin: "output", output_id: String(output.value.id) });
}
function setPortraitImage(image) {
  const id = String(image.file_id);
  const previousInput = reviewedInput();
  portraitCover.value = { ...image, id };
  form.value.content[secondaryProfile.value.file] = id;
  delete form.value.content[secondaryProfile.value.render];
  delete draftResourceIssue.value.portrait_cover;
  if (reviewedInput() !== previousInput) invalidate();
  else formError.value = "";
}
function useCroppedPortrait(file) {
  if (!cropSource.value || frozen.value) return;
  const { origin, output_id } = cropSource.value;
  setPortraitImage({ ...file, ...file.metadata, file_id: String(file.id), origin: origin || 'publication_crop', output_id });
  // The same position may now hold different content at the same file ID.
  invalidate();
  cropSource.value = null;
}
function usePortraitArtwork(item) {
  if (frozen.value || portraitCoverConfig.value.method !== "template") return;
  portraitCover.value = { ...item.file, origin: "template" };
  form.value.content[secondaryProfile.value.file] = String(item.file.id);
  form.value.content[secondaryProfile.value.render] = coverReference(item);
  delete draftResourceIssue.value.portrait_cover;
  invalidate();
}
function chooseCoverImage(target) {
  coverTarget.value = target;
  picker.value = "image";
}
function picked(row) {
  const previousInput = reviewedInput();
  if (picker.value === "account") {
    if (String(row.user_id) !== String(currentUser.value?.id)) { feedback.toast.error("只能选择本人账号创建发布任务"); return; }
    delete draftResourceIssue.value.account;
    account.value = row;
    form.value.media_account_id = String(row.id);
    updateOutputIssue();
  } else if (picker.value === "output") {
    setOutput(row);
    updateOutputIssue();
  } else if (coverTarget.value === "portrait") {
    if (coverMatchesProfile(row, secondaryProfile.value, form.value.platform)) {
      setPortraitImage(row);
    } else if (row.file_id && row.resource_path) {
      cropSource.value = row;
    } else {
      feedback.toast.error("图片无法读取，请重新选择");
      return;
    }
    picker.value = "";
    return;
  } else {
    if(!coverMatchesProfile(row,primaryProfile.value,form.value.platform)){feedback.toast.error(form.value.platform === 'bilibili' ? '请选择4:3、PNG或JPEG且不超过5MB的首页推荐封面' : '请选择16:9且不超过5MB的横版封面');return;}
    delete draftResourceIssue.value.cover;
    delete form.value.content.cover_render;
    coverConfig.value = {...coverConfig.value,method:"image"};
    cover.value = row;
    form.value.content.cover_file_id = String(row.id);
  }
  if (reviewedInput() !== previousInput) invalidate();
  else formError.value = "";
  picker.value = "";
}
async function submit() {
  if (busy.value) return;
  formError.value = "";
  validationField.value = "";
  if (!editing.value && account.value && String(account.value.user_id) !== String(currentUser.value?.id)) {
    draftResourceIssue.value.account = "只能选择本人账号创建发布任务";
  }
  const resourceProblem = !editing.value && Object.values(draftResourceIssue.value).find(Boolean);
  const issue = !pendingRequest.value && contentIssue(form.value);
  if (!pendingRequest.value && (resourceProblem || issue)) {
    // Resource restoration already shows the exact reason next to that resource.
    if (!resourceProblem) { formError.value = issue.message; validationField.value = issue.field; }
    return;
  }
  busy.value = true;
  let sent = false;
  const wasPending = !!pendingRequest.value;
  try {
    if (wasPending && !editing.value) {
      let existing = null;
      try { existing = await client.findByRequest(pendingRequest.value.request_key); }
      catch (e) { if (e.errcode !== 18002) throw e; }
      if (existing) {
        const cleanupWarning = await clearCreatedDraft();
        error.value = cleanupWarning;
        pendingRequest.value = null;
        attempts.value = [];
        executionHistoryError.value = "";
        detail.value = existing;
        view.value = "detail";
        try { applyExecutionHistory({ value: await client.attempt(existing.id) }); } catch (error) { applyExecutionHistory({ error }); }
        feedback.toast.success("已找到原任务，未重复创建");
        return;
      }
    }
    const scheduled_publish_at = publicationScheduleUTC(schedule.value);
    const payload =
      pendingRequest.value ||
      (editing.value
        ? {
            expected_revision: editing.value.revision,
            content: publicationContentInput(form.value.platform,form.value.content),
            ...(editing.value.status !== PublicationStatus.Failed && { scheduled_publish_at }),
          }
        : { ...form.value, content: publicationContentInput(form.value.platform,form.value.content), scheduled_publish_at });
    pendingRequest.value = payload;
    if (!editing.value) await draftClient.save(draftPayload());
    sent = true;
    const saved = editing.value
      ? await client.edit(editing.value.id, payload)
      : await client.create(payload);
    const cleanupWarning = await clearCreatedDraft();
    pendingRequest.value = null;
    baseline.value = JSON.stringify({
      form: form.value,
      schedule: schedule.value,
      cover_config:coverConfig.value,portrait_cover_config:portraitCoverConfig.value,
    });
    if (detail.value?.id !== saved.id) attempts.value = [];
    executionHistoryError.value = "";
    detail.value = saved;
    if (saved.current_attempt_id) {
      const history = await client.attempt(saved.id).then(value => ({ value }), error => ({ error }));
      applyExecutionHistory(history);
    } else {
      attempts.value = [];
    }
    view.value = "detail";
    detailReturn.value = source.value ? "source" : saved.batch_id && batchTaskReturn(route.query)?.query.id === saved.batch_id ? "batch" : "list";
    feedback.toast.success(
      editing.value ? "发布内容已保存" : "任务已创建，尚未执行",
    );
    await load();
    if (cleanupWarning) error.value = cleanupWarning;
  } catch (e) {
    formError.value = e.message;
    draftConflict.value = e.code === "draft_revision_conflict";
    if (definitivePublicationRejection(e) || (!sent && !wasPending)) {
      pendingRequest.value = null;
      if (!editing.value && draftClient) {
        draftClient.remember(draftPayload());
        if (sent && definitivePublicationRejection(e)) {
          try { await draftClient.save(draftPayload()); }
          catch (saveError) { draftConflict.value = saveError.code === "draft_revision_conflict"; formError.value += `；本机输入未更新，请保留当前填写。${saveError.message || ""}`; }
        }
      }
    } else formError.value += "。结果尚未确认，原请求和输入已保留；请先查询原任务。";
  } finally {
    busy.value = false;
  }
}
async function canLeave() {
  if (busy.value) return false;
  if (!dirty.value && !pendingRequest.value) return true;
  if (!editing.value && !pendingRequest.value) {
    if (!(await feedback.confirmWarning({ title: "保存草稿后返回？", message: draftPersistent.value ? "保存后重启可继续；不会占用成片或启动任务。" : "当前应用中可继续；刷新、关闭或退出后清空。", confirmText: "保存并返回", cancelText: "继续编辑" }))) return false;
    return saveDraft();
  }
  return feedback.confirmWarning({
    title: "离开发布内容",
    message: pendingRequest.value
      ? "创建结果尚未确认，请优先重试核实。离开后可在任务列表查找。"
      : "当前修改尚未保存，离开后将丢失。",
    confirmText: "离开",
  });
}
async function back() {
  if (busy.value) return;
  if (view.value === "form" && !(await canLeave())) return;
  if (view.value === "form" && editingFromDetail.value) {
    view.value = "detail";
    await refreshExecution({ manual: true });
    return;
  }
  if (detailReturn.value === "batch") {
    const destination = batchTaskReturn(route.query);
    if (destination) return router.push(destination);
  }
  if (source.value || detailReturn.value === "source") {
    view.value = "list";
    await router.push("/finished-media");
    return;
  }
  view.value = "list";
  detail.value = null;
}
onBeforeRouteLeave(async () => !busy.value && (view.value !== "form" || (await canLeave())));
const isExecuting = task => manualCheckRunning(task) || [PublicationStatus.Queued, PublicationStatus.Running].includes(task?.status);
const observedTasks = computed(() => view.value === "list" ? rows.value : view.value === "detail" && detail.value ? [detail.value] : []);
const needsExecutionRefresh = computed(() => observedTasks.value.some(task =>
  isExecuting(task) ||
  [PublicationStatus.AwaitingHuman, PublicationStatus.Reviewing, PublicationStatus.Scheduled].includes(task.status) ||
  (pendingManualResult(task) && !taskCan(task, "resolve", false)),
));
const executionRefreshInterval = computed(() => !needsExecutionRefresh.value ? 0 : observedTasks.value.some(isExecuting) ? 5000 : 30000);
let executionTimer = null, disposed = false;
async function refreshExecution({ manual = false } = {}) {
  if (disposed || (!needsExecutionRefresh.value && !manual) || busy.value || loading.value || recoveryVisible.value || humanVisible.value || terminationVisible.value || refreshInFlight.value
      || (typeof document !== "undefined" && document.hidden)) return;
  refreshInFlight.value = true;
  const originalDetail = detail.value;
  try {
    if (view.value === "list") await load({ background: true });
    else {
      const [task, history] = await Promise.all([
        client.get(originalDetail.id),
        client.attempt(originalDetail.id).then(value => ({ value }), error => ({ error })),
      ]);
      if (!disposed && view.value === "detail" && detail.value === originalDetail && !busy.value && !loading.value && !recoveryVisible.value && !humanVisible.value && !terminationVisible.value) {
        detail.value = task;
        applyExecutionHistory(history);
        error.value = "";
      }
    }
  } catch (e) {
    if (!disposed && view.value === "detail" && detail.value === originalDetail) error.value = e.message;
  } finally { refreshInFlight.value = false; }
}
watch(executionRefreshInterval, interval => {
  if (executionTimer) clearInterval(executionTimer);
  executionTimer = interval ? setInterval(refreshExecution, interval) : null;
});
function invalidateCreation() { disposed = true; }
onBeforeUnmount(() => {
  invalidateCreation();
  if (executionTimer) clearInterval(executionTimer);
  loadSequence++;
});
onMounted(async () => {
  await Promise.all([
    load(),
    createSessionClient().me().then(user => { if (!disposed) currentUser.value = user; }).catch(e => { if (!disposed) error.value = e.message; }),
  ]);
  try {
    categories.value = await compose.listCategories({
      scope: "all",
      enabled: true,
    });
    const publicationId=String(route.query.publication_id||"");
 if(/^[1-9][0-9]*$/.test(publicationId)){await openDetail({id:publicationId});return;}
 const id = String(route.query.output_id || "");
    if (canPublish.value && /^[1-9][0-9]*$/.test(id)) {
      const data = await compose.getComposeOutput(id);
      await openCreate(data.output);
    }
  } catch (e) {
    error.value = e.message;
  }
});
</script>
<template>
  <div ref="pageRoot" class="wt-resource-page resource-visual-approved publishing-page resource-form-actions-scope" :class="{ 'resource-list-page': view === 'list' }">
    <template v-if="view === 'list'">
      <ResourcePageHeader title="发布任务"
        ><template #actions
          ><t-button v-if="canPublish" :loading="busy" @click="openCreate"
            >快速发布</t-button
          ></template
        ></ResourcePageHeader
      >
      <FeedbackAlert v-if="error" theme="error" :message="error" />
      <ResourceStatGrid :items="metricItems" interactive :active-key="applied.status" @select="selectMetric" />
      <ResourceCard class="resource-list-panel">
        <ResourceFilterBar
          ><label class="wt-filter-field wt-filter-field--wide"
            ><span class="wt-filter-field__label">综合搜索</span><t-input
              v-model="filters.search"
              aria-label="任务搜索"
              placeholder="发布标题 / 任务 ID"
              clearable
              @enter="query" /></label
          ><label class="wt-filter-field"
            ><span class="wt-filter-field__label">发布平台</span><t-select
              v-model="filters.platform"
              :options="[
                { label: '百度（百家号）', value: 'baidu' },
                { label: 'B站', value: 'bilibili' },
                { label: '小红书', value: 'xiaohongshu' },
              ]"
              clearable
              placeholder="全部" /></label
          ><label class="wt-filter-field"
            ><span class="wt-filter-field__label">任务状态</span><t-select
              v-model="filters.status"
              :options="
                Object.entries(publicationStatuses).map(([value, label]) => ({
                  value,
                  label,
                }))
              "
              clearable
              placeholder="全部"
          /></label>
          <label class="wt-filter-field"
            ><span class="wt-filter-field__label">内容类目</span><t-select
              v-model="filters.category_id"
              :options="categoryOptions"
              clearable
              placeholder="全部"
          /></label>
          <div class="wt-filter-actions">
            <t-button theme="primary" @click="query">查询</t-button
            ><t-button
              variant="outline"
              @click="
                filters = blankFilters();
                query();
              "
              >重置</t-button
            >
          </div>
          <ResourceAdvancedToggle
            v-model="advanced"
            :count="applied.created_range.length ? 1 : 0"
            controls="publication-advanced" />
          <div
            v-if="advanced"
            id="publication-advanced"
            class="wt-advanced-filters"
          >
            <label class="wt-filter-field"
              ><span class="wt-filter-field__label">创建时间</span><ResourceDateRange v-model="filters.created_range"
            /></label></div
        ></ResourceFilterBar>
        <div class="table-scroll-wrap resource-data-table">
          <t-table
            class="wt-resource-table"
            :columns="columns"
            :data="rows"
            row-key="id"
            :loading="loading"
            :scroll="{ x: columns.reduce((sum, column) => sum + column.width, 0) + 'px' }"
            empty="暂无发布任务"
          >
            <template #content="{ row }"
              ><div class="publication-content-cell">
                <img
                  v-if="row.resources.cover_resource_path"
                  :src="
                    files.resourceURL({
                      resource_path: row.resources.cover_resource_path,
                    })
                  "
                  alt="发布封面"
                  class="publication-thumbnail"
                />
                <div class="publication-content">
                  <strong :title="publicationTitle(row.platform, row.content)">{{ publicationTitle(row.platform, row.content) }}</strong
                  ><small>成片 {{ row.composite_output_id }}</small>
                </div>
              </div></template
            >
            <template #platform="{row}">{{ platformLabel(row.platform) }}<small class="publication-sub">{{categoryName(row.category_id)}}</small></template><template #account="{ row }"
              ><t-button v-if="row.media_account_id" theme="primary" variant="text" size="small" @click.stop="viewAccount(row.media_account_id)">{{ row.resources.account_name || "查看账号" }}</t-button><span v-else>—</span><small class="publication-sub">{{
                row.resources.account_owner || "—"
              }}</small></template
            >
            <template #status="{ row }"
              ><BusinessStatus
                 :status="displayStatus(row)" :label="statusLabel(displayStatus(row))" />
                <small v-if="manualCheckRunning(row)" class="publication-sub">原稿核验</small>
                <small v-else-if="checkRetryAvailable(row)" class="publication-sub">原稿核验未完成</small>
                <small v-else-if="row.verification_required" class="publication-sub">公开结果需人工核实</small><small v-if="row.cancel_requested_at && row.status === PublicationStatus.Running" class="publication-sub">已请求安全停止，等待确认</small></template
            ><template #created_at="{ row }">{{
              formatDateTime(row.created_at)
            }}</template>
            <template #op="{ row }">
              <PublicationTaskActions :actions="taskActions(row)" @action="runTaskAction($event, row)" />
            </template>
          </t-table>
        <div class="pagination-bar">
          <t-pagination
            :current="page"
            :page-size="pageSize"
            :total="total"
            :show-jumper="false"
            :page-size-options="[10, 20, 50]"
            @change="
              page = $event.current;
              pageSize = $event.pageSize;
              load();
            "
          />
        </div>
        </div>
      </ResourceCard>
    </template>
    <ResourceEditorPage
      v-else-if="view === 'form'"
      :title="editing ? '编辑发布内容' : '快速发布'"
      :busy="busy"
      :back-label="editingFromDetail ? '返回发布任务详情' : source ? '返回成片管理' : '返回发布任务列表'"
      @back="back"
    >
      <FeedbackAlert v-if="formError && (!validationField || form?.platform === 'bilibili')" theme="error" :message="formError" />
      <t-button v-if="draftConflict" theme="default" variant="outline" :disabled="busy" @click="reloadDraft">读取最新草稿</t-button>
      <div class="quick-publish">
        <section class="resource-editor-section quick-block">
          <h3>
            <span>01</span>{{ editing ? "发布资源（已锁定）" : "选择发布平台与账号" }}
          </h3>
          <FeedbackAlert v-if="draftResourceIssue.account || draftResourceIssue.output" theme="error" :message="[draftResourceIssue.account, draftResourceIssue.output].filter(Boolean).join('；')" />
          <FormError id="publication-resource-error" v-if="validationField === 'resource'" :message="formError" />
          <div class="quick-resource-grid">
            <label
              ><ResourceRequiredLabel>发布平台</ResourceRequiredLabel><t-select
                :value="form.platform"
                :options="platforms.options.value"
                :disabled="!!editing || frozen || platforms.loading.value" @change="changePlatform" /></label
            ><label
              ><ResourceRequiredLabel>发布类目</ResourceRequiredLabel><t-select
                :value="form.category_id"
                aria-label="发布类目"
                :options="categoryOptions"
                :disabled="!!editing || frozen"
                @change="changeCategory" /></label
            ><div class="quick-account-field"
              ><ResourceRequiredLabel>发布账号</ResourceRequiredLabel><t-input
                :value="account?.platform_name || ''"
                aria-label="发布账号"
                placeholder="请选择发布账号"
                readonly
                :disabled="!form.category_id || !!editing || frozen"
                @click="picker = 'account'"
                ><template #suffix
                  ><t-button
                    variant="text"
                    size="small"
                    :disabled="!form.category_id || !!editing || frozen"
                    @click.stop="picker = 'account'"
                    >选择</t-button
                  ></template
                ></t-input
              ><t-button v-if="account" theme="primary" variant="text" size="small" @click="viewAccount(account.id)">查看账号信息</t-button></div
            >
          </div>
          <div class="quick-selected-asset">
            <div>
              <strong>{{ output?.name || (form.composite_output_id ? `成片 ${form.composite_output_id}` : "选择本次要发布的成片") }}</strong
              ><small>{{
                output
                  ? `成片 ${output.id} · ${categoryName(output.category_id)}`
                  : "只安排账号支持、同平台未占用的成片。"
              }}</small>
            </div>
            <t-button
              variant="outline"
              :disabled="!form.media_account_id || !!editing || frozen"
              @click="picker = 'output'"
              >{{ form.composite_output_id ? "更换成片" : "选择成片" }}</t-button
            ><t-button v-if="output" theme="default" variant="outline" :disabled="busy" @click="previewOutput">预览成片</t-button>
          </div>
        </section>
        <section v-if="output || form.composite_output_id" class="resource-editor-section quick-block">
          <div class="quick-content-heading"><h3><span>02</span>发布内容</h3><PublicationContentGenerator :context="generationContext" :values="generationValues" :output-name="output?.name || `成片 ${form.composite_output_id}`" :category-name="categoryName(form.category_id)" :template="coverConfig.method === 'template'" :disabled="frozen" @adopt="adoptGeneratedContent" /></div>
          <div class="quick-copy-fields">
          <BilibiliContentFields v-if="form.platform === 'bilibili'" :content="form.content" :disabled="frozen" @patch="patchContent" />
          <label v-else
            ><ResourceRequiredLabel>发布标题</ResourceRequiredLabel><t-textarea
              v-model="form.content.description"
              aria-label="发布标题"
              :aria-describedby="validationField === 'text' && formError ? 'publication-text-error' : undefined"
              placeholder="默认带入素材标题，可修改"
              :maxlength="1000"
              :autosize="{ minRows: 3, maxRows: 5 }"
              :disabled="frozen"
              @change="invalidate"
          /></label>
          <FormError id="publication-text-error" v-if="validationField === 'text'" :message="formError" />
          <div class="quick-cover-field">
            <label class="quick-field-heading"><ResourceRequiredLabel>发布封面</ResourceRequiredLabel><ResourceFieldHelp label="发布封面" :content="form.platform === 'bilibili' ? 'B站需要4:3首页推荐封面和16:9个人空间封面；PNG或JPEG，每张不超过5MB。' : '百度需要16:9横版和3:4竖版封面，每张不超过5MB。'" /></label>
            <h4>{{primaryProfile.label}}</h4>
            <FormError id="publication-cover-error" v-if="validationField === 'cover'" :message="formError" />
            <FeedbackAlert v-if="draftResourceIssue.cover" theme="error" :message="draftResourceIssue.cover" />
            <div class="quick-cover-workspace">
              <div class="publication-cover-preview"><button v-if="cover?.resource_path" type="button" class="publication-image-button" aria-label="预览发布封面" @click="previewImage(cover.resource_path, cover.name)"><img :src="files.resourceURL(cover)" alt="当前发布封面" /><span>预览封面</span></button><div v-else class="publication-cover-empty">请选择图片或生成封面</div></div>
              <PublishingCoverEditor :draft-key="coverDraftKey" :slot="primarySlot" :config="coverConfig" :aspect="primaryProfile.aspect" :output="output" :category="form.category_id" :disabled="frozen" @update:config="updateCoverConfig" @rendered="useRenderedCover" @choose-image="chooseCoverImage('horizontal')" @use-output="useOutputCover" />
            </div>
            <h4>{{secondaryProfile.label}}</h4>
            <FormError id="publication-portrait-error" v-if="validationField === 'portrait'" :message="formError" />
            <FeedbackAlert v-if="draftResourceIssue.portrait_cover" theme="error" :message="draftResourceIssue.portrait_cover" />
            <div class="quick-cover-workspace">
              <div class="publication-cover-preview"><button v-if="portraitCover?.resource_path" type="button" class="publication-image-button" :aria-label="'预览'+secondaryProfile.label" @click="previewImage(portraitCover.resource_path, portraitCover.name)"><img :src="files.resourceURL(portraitCover)" :alt="secondaryProfile.label" /><span>预览封面</span></button><div v-else class="publication-cover-empty">请选择图片或生成{{secondaryProfile.label}}</div></div>
              <PublishingCoverEditor :draft-key="coverDraftKey" :slot="secondarySlot" :config="portraitCoverConfig" :aspect="secondaryProfile.aspect" crop-existing :output="output" :category="form.category_id" :disabled="frozen" @update:config="updatePortraitConfig" @rendered="usePortraitArtwork" @choose-image="chooseCoverImage('portrait')" @use-output="choosePortraitOutput" />
            </div>
          </div>
          <label v-if="form.platform === 'baidu'"
            >话题<t-input
              v-model="form.content.topics"
              aria-label="话题" :aria-describedby="validationField === 'text' && formError ? 'publication-text-error' : undefined"
              :maxlength="200"
              :disabled="frozen"
              @change="invalidate"
          /><small>标题与话题合计 {{ publicationTextLength(form.content.description, form.content.topics) }}/50 字（含分隔空格）</small></label>
          <label v-if="form.platform === 'baidu'"
            ><ResourceRequiredLabel>创作声明</ResourceRequiredLabel><t-select
              v-model="form.content.declaration"
              aria-label="创作声明"
              :aria-describedby="validationField === 'declaration' && formError ? 'publication-declaration-error' : undefined"
              :options="[{ label: '无需声明', value: '无需声明' }]"
              placeholder="按内容事实选择"
              :disabled="frozen"
              @change="invalidate"
          /></label>
          <FormError id="publication-declaration-error" v-if="validationField === 'declaration'" :message="formError" />
          </div>
        </section>
        <section v-if="output || form.composite_output_id" class="resource-editor-section quick-block">
          <h3><span>03</span>发布设置</h3>
          <div class="quick-resource-grid two">
            <label>发布方式<t-input value="自动发布" disabled /></label>
            <label><span class="quick-field-heading">预约公开时间<ResourceFieldHelp label="预约公开时间" content="确认执行后即开始上传。留空时按平台流程尽快公开，填写时间时由平台按北京时间预约公开。" /></span><ResourceDateTime v-model:value="schedule" aria-label="预约公开时间" :disabled="frozen || editing?.status === PublicationStatus.Failed" /></label>
          </div>
          <t-checkbox v-model="form.content.confirmed" :disabled="frozen" :aria-describedby="validationField === 'confirmation' && formError ? 'publication-confirmation-error' : undefined" @change="formError = ''"
            >已核对当前文案、封面和声明，确认内容可用</t-checkbox
          >
          <FormError id="publication-confirmation-error" v-if="validationField === 'confirmation'" :message="formError" />
        </section>
      </div>
      <template #footer>
        <t-button v-if="!editing" theme="default" variant="outline" :disabled="busy" @click="saveDraft">保存草稿</t-button>
        <t-button :loading="busy" @click="submit">{{ pendingRequest ? "查询创建结果" : editing ? "保存" : "创建任务" }}</t-button>
      </template>
    </ResourceEditorPage>
    <ResourceDetailPage
      v-else-if="detail"
      title="发布任务详情"
      :busy="busy"
      :back-label="
        detailReturn === 'batch' ? '返回发布批次' : detailReturn === 'source' ? '返回成片管理' : '返回发布任务列表'
      "
      @back="back"
    >
      <FeedbackAlert v-if="error" theme="error" :message="error" />
      <ResourceCard class="detail-card"><ResourceSection title="任务信息">
        <ResourceDescriptions>
          <t-descriptions-item label="任务 ID">{{ detail.id }}</t-descriptions-item>
          <t-descriptions-item label="任务状态"><BusinessStatus :status="displayStatus(detail)" :label="statusLabel(displayStatus(detail))" />
            <small v-if="manualCheckRunning(detail)" class="publication-sub">原稿核验</small>
            <small v-else-if="checkRetryAvailable(detail)" class="publication-sub">原稿核验未完成</small>
            <small v-else-if="detail.verification_required" class="publication-sub">公开结果需人工核实</small><small v-if="detail.cancel_requested_at && detail.status === PublicationStatus.Running" class="publication-sub">已请求安全停止，等待确认</small></t-descriptions-item>
          <t-descriptions-item label="发布平台">{{ platformLabel(detail.platform) }}</t-descriptions-item>
          <t-descriptions-item v-if="detail.execution_group_no" label="执行组">第 {{ detail.execution_group_no }} 组</t-descriptions-item>
          <t-descriptions-item label="内容类目">{{ categoryName(detail.category_id) }}</t-descriptions-item>
          <t-descriptions-item label="发布账号"><t-button v-if="detail.media_account_id" theme="primary" variant="text" size="small" @click="viewAccount(detail.media_account_id)">{{ detail.resources.account_name || "查看账号" }}</t-button><span v-else>—</span></t-descriptions-item>
          <t-descriptions-item label="账号所属用户">{{ detail.resources.account_owner || detail.operator_id }}</t-descriptions-item>
          <t-descriptions-item label="真实 UID">{{ detail.platform_account_uid }}</t-descriptions-item>
          <t-descriptions-item v-if="detail.last_checked_at" label="最近核验">{{formatDateTime(detail.last_checked_at)}}</t-descriptions-item>
          <t-descriptions-item v-if="detail.platform_submission_id" label="投稿回执 ID">{{detail.platform_submission_id}}</t-descriptions-item>
          <t-descriptions-item v-if="detail.work_id" label="关联作品"><t-button variant="text" @click="viewWork(detail.work_id)">作品 {{detail.work_id}}</t-button></t-descriptions-item>
          <t-descriptions-item v-if="detail.published_at" label="平台实际发布时间">{{formatDateTime(detail.published_at)}}</t-descriptions-item>
          <t-descriptions-item label="成片" full>
            <ResourceNameLink v-if="detail.composite_output_id" @click="outputDetailVisible = true">
              {{ detail.resources.output_name || detail.composite_output_id }}
            </ResourceNameLink>
            <span v-else>—</span>
          </t-descriptions-item>
        </ResourceDescriptions>
      </ResourceSection></ResourceCard>
      <ResourceCard class="detail-card"><ResourceSection title="发布内容">
        <ResourceDescriptions>
          <t-descriptions-item label="发布标题" full><span class="publication-description">{{ publicationTitle(detail.platform,detail.content) }}</span></t-descriptions-item>
          <t-descriptions-item label="发布封面" full>
            <div class="publication-cover-summary">
              <button v-if="detail.resources.cover_resource_path" type="button" class="publication-image-button" aria-label="预览最终发布封面" @click="previewImage(detail.resources.cover_resource_path, detail.resources.cover_name, detail.resources.cover_original_reclaimed)"><img :src="files.resourceURL({ resource_path: detail.resources.cover_resource_path })" alt="最终发布封面" /><span>预览封面</span></button>
              <span>{{ detail.resources.cover_name || detail.content.cover_file_id }}</span>
            </div>
          </t-descriptions-item>
          <t-descriptions-item v-if="detail.platform === 'baidu'" label="话题" full>{{ detail.content.topics || "—" }}</t-descriptions-item>
          <t-descriptions-item :label="detail.platform === 'bilibili' ? '个人空间封面' : '竖版封面'" full><button v-if="detail.resources[detail.platform === 'bilibili' ? 'space_cover_resource_path' : 'portrait_cover_resource_path']" type="button" class="publication-image-button" @click="previewImage(detail.resources[detail.platform === 'bilibili' ? 'space_cover_resource_path' : 'portrait_cover_resource_path'],detail.resources[detail.platform === 'bilibili' ? 'space_cover_name' : 'portrait_cover_name'],detail.resources[detail.platform === 'bilibili' ? 'space_cover_original_reclaimed' : 'portrait_cover_original_reclaimed'])"><img :src="files.resourceURL({resource_path:detail.resources[detail.platform === 'bilibili' ? 'space_cover_resource_path' : 'portrait_cover_resource_path']})" :alt="detail.platform === 'bilibili' ? '个人空间封面' : '竖版封面'" /><span>预览封面</span></button><span>{{detail.resources[detail.platform === 'bilibili' ? 'space_cover_name' : 'portrait_cover_name'] || '—'}}</span></t-descriptions-item>
          <t-descriptions-item label="创作声明">{{ detail.platform === 'bilibili' ? detail.content.bilibili?.statement : detail.content.declaration }}</t-descriptions-item>
          <t-descriptions-item v-if="detail.platform === 'bilibili'" label="简介" full>{{detail.content.description || '—'}}</t-descriptions-item>
          <t-descriptions-item v-if="detail.platform === 'bilibili'" label="分区">{{detail.content.bilibili?.partition_name}}</t-descriptions-item>
          <t-descriptions-item v-if="detail.platform === 'bilibili'" label="标签">{{detail.content.bilibili?.tags?.join('，')}}</t-descriptions-item>
          <t-descriptions-item v-if="detail.platform === 'bilibili'" label="可见范围">{{ bilibiliVisibilityLabels[detail.content.bilibili?.visibility] || '—' }}</t-descriptions-item>
        </ResourceDescriptions>
      </ResourceSection></ResourceCard>
      <ResourceCard class="detail-card"><ResourceSection title="发布设置">
        <ResourceDescriptions>
          <t-descriptions-item label="发布方式">自动发布</t-descriptions-item>
          <t-descriptions-item label="预约公开时间">{{ detail.scheduled_publish_at ? formatDateTime(detail.scheduled_publish_at) : "立即公开" }}</t-descriptions-item>
          <t-descriptions-item v-if="detail.not_before" label="最早执行时间">{{ formatDateTime(detail.not_before) }}</t-descriptions-item>
          <t-descriptions-item label="创建时间">{{ formatDateTime(detail.created_at) }}</t-descriptions-item>
          <t-descriptions-item label="修订">{{ detail.revision }}</t-descriptions-item>
        </ResourceDescriptions>
      </ResourceSection></ResourceCard>
      <ResourceCard class="detail-card"><ResourceSection title="发布进度">
        <dl v-if="publicationProgress" class="publication-progress">
          <div><dt>当前阶段</dt><dd>{{ publicationProgress.label }}</dd></div>
          <div v-if="publicationProgress.at"><dt>{{ publicationProgress.timeLabel }}</dt><dd>{{ formatDateTime(publicationProgress.at) }}</dd></div>
        </dl>
        <FeedbackAlert v-if="automaticScheduleReason(detail) || detail.execution_block?.message" theme="info" :message="automaticScheduleReason(detail) || detail.execution_block.message" />
        <FeedbackAlert v-if="executionHistoryError" theme="warning" :message="'执行记录更新失败：' + executionHistoryError" />
        <PublishingExecutionHistory v-if="!executionHistoryError || attempts.length" :task="detail" :attempts="attempts" />
      </ResourceSection></ResourceCard>
      <PublishingTaskLog v-if="nativePublicationDesktop() && ownsTask(detail)" :task-id="String(detail.id)" :user-id="String(currentUser.id)" />
      <ComposeRelatedDetail v-if="outputDetailVisible" v-model:visible="outputDetailVisible"
        kind="output" :entity-id="detail.composite_output_id" output-dialog />
      <template #footer>
        <t-button v-for="action in detailTaskActions(detail)" :key="action.key"
          :theme="action.danger ? 'danger' : action.primary ? 'primary' : 'default'"
          :variant="action.primary && !action.danger ? 'base' : 'outline'"
          :class="{ 'is-primary': action.primary, 'is-danger': action.danger }"
          :disabled="action.disabled" :title="action.reason || undefined"
          @click="runTaskAction(action.key, detail)">{{ action.label }}</t-button>
      </template>
    </ResourceDetailPage>
    <ResourceOverlay :visible="videoVisible" title="成片预览" :width="960" :footer="!!videoError" form-actions @update:visible="closeVideo">
      <t-loading :loading="videoLoading"><video v-if="videoURL" class="publication-video" :src="videoURL" controls preload="metadata" @error="videoFailed" /><FeedbackAlert v-if="videoError" theme="error" :message="videoError" /></t-loading>
      <template #footer><t-button v-if="videoError" theme="default" variant="outline" @click="previewOutput">重试预览</t-button></template>
    </ResourceOverlay>
    <MediaPreview form-actions v-model:visible="preview" :images="previewImages" title="发布封面预览" />
    <PublishingTerminationDialog v-model:visible="terminationVisible" :task="terminationTask" :action="terminationAction" :busy="busy" :error="terminationError" :submitted="terminationSubmitted" :management="terminationManagement" :saved-evidence="terminationEvidence" @submit="saveTermination" />
    <ResourceOverlay :visible="humanVisible" title="处理人工验证" :width="560" :busy="busy" form-actions @update:visible="humanVisible=$event">
      <FeedbackAlert v-if="humanError" theme="error" :message="humanError" />
      <p>请在已打开的原账号页面完成登录或安全验证，然后继续原发布尝试。</p>
      <p v-if="humanTask">任务 {{humanTask.id}} · 账号 {{humanTask.resources?.account_name || humanTask.platform_account_uid}} · 原尝试 {{humanTask.current_attempt_id}}</p>
      <p>请保留原页面，完成验证后不要自行点击平台的发布按钮。继续后会再次核对账号，并按原任务执行。</p>
      <template #footer><t-button theme="default" variant="outline" :disabled="busy" @click="humanVisible=false">暂不处理</t-button><t-button :loading="busy" @click="continueHumanScene">已经处理，继续原尝试</t-button></template>
    </ResourceOverlay>
    <PublishingRecoveryDialog v-model:visible="recoveryVisible" :task="recoveryTask" :busy="busy" :error="recoveryError" :management="recoveryManagement" :saved-evidence="recoveryEvidence" @submit="saveVerification" />
    <PublishingResourcePicker
      :visible="!!picker"
      :kind="picker"
      :user-id="currentUser?.id"
      :platform="form?.platform || 'baidu'"
      :crop-existing="picker === 'image' && coverTarget === 'portrait'"
      :aspect="picker==='image' ? (coverTarget==='portrait' ? secondaryProfile.aspect : primaryProfile.aspect) : undefined"
      :category="form?.category_id"
      :account="account"
      @update:visible="!$event && (picker = '')"
      @selected="picked"
      @view-account="viewAccount"
    />
    <PublishingCoverCrop
      v-if="cropSource && form" :source="cropSource" :aspect="secondaryProfile.aspect"
      :draft-key="coverDraftKey" :slot="secondarySlot"
      @close="cropSource = null" @saved="useCroppedPortrait"
    />
    <AccountSummaryDialog v-model:visible="accountSummaryVisible" :account-id="accountSummaryId" />
    <WorkPreviewDialog :work-id="workPreviewId" @close="workPreviewId = ''" @open-detail="openWorkDetail" />
  </div>
</template>
<style scoped>
.publication-progress { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 16px; margin: 0 0 12px; }
.publication-progress > div { display: flex; flex-wrap: wrap; align-items: baseline; gap: 2px 12px; min-width: 0; }
.publication-progress dt { color: var(--wt-text-tertiary); font-size: 13px; }
.publication-progress dd { margin: 0; color: var(--wt-text-primary); font-size: 14px; overflow-wrap: anywhere; }
.publication-content-cell {
  display: flex;
  align-items: center;
  gap: 12px;
  min-width: 0;
}
.publication-thumbnail {
  flex: none;
  width: 64px;
  height: 48px;
  object-fit: contain;
  border: 1px solid var(--wt-border);
  border-radius: 4px;
  background: var(--wt-color-bg-subtle);
}
.quick-publish {
  container-type: inline-size;
  display: flex;
  flex-direction: column;
  gap: 16px;
  min-width: 0;
}
.quick-block {
  display: flex;
  flex-direction: column;
  gap: 16px;
}
.quick-copy-fields { display: flex; flex-direction: column; gap: 24px; }
.quick-block :deep(.t-input.t-is-disabled), .quick-block :deep(.t-input__inner:disabled) { color: var(--wt-text-secondary); -webkit-text-fill-color: var(--wt-text-secondary); background: var(--wt-color-bg-subtle); }
.quick-content-heading { display: flex; align-items: center; justify-content: space-between; gap: 16px; }
.quick-block h3 {
  margin: 0;
  display: flex;
  gap: 10px;
  align-items: center;
  font-size: 16px;
  font-weight: 500;
}
.quick-block h3 > span {
  font-size: 12px;
  color: var(--wt-color-primary);
  background: var(--wt-color-primary-light);
  width: 24px;
  height: 24px;
  border-radius: 4px;
  display: grid;
  place-items: center;
  font-weight: 500;
}
.quick-block label:not(.t-checkbox), .quick-account-field {
  display: flex;
  flex-direction: column;
  gap: 8px;
  min-width: 0;
  font-size: 13px;
  line-height: 20px;
  font-weight: 500;
}
.quick-block :deep(.t-textarea__inner), .quick-block :deep(.t-input) { font-size: 14px; font-weight: 400; }
.quick-field-heading { display: flex !important; flex-direction: row !important; align-items: center; gap: 6px !important; }
.quick-resource-grid.two { grid-template-columns: repeat(2, minmax(0, 1fr)); }
.quick-resource-grid {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 20px 24px;
}
.quick-selected-asset {
  display: flex;
  align-items: center;
  gap: 16px;
  border: 1px solid var(--wt-border);
  padding: 12px 16px;
  background: var(--wt-color-bg-subtle);
  border-radius: 4px;
}
.quick-selected-asset > div {
  flex: 1;
  display: flex;
  flex-direction: column;
  gap: 6px;
}
.quick-selected-asset small,
.publication-sub {
  display: block;
  color: var(--wt-text-secondary);
  font-size: 12px;
  font-weight: 400;
  line-height: 20px;
}
.quick-cover-field {
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.publication-cover-empty { width:100%;min-height:160px;display:grid;place-items:center;background:var(--td-bg-color-secondarycontainer);color:var(--td-text-color-secondary);font-size:12px; }
.quick-cover-workspace { display: grid; grid-template-columns: 220px minmax(0, 1fr); align-items: start; gap: 24px; min-width: 0; }
.quick-cover-workspace > .publication-cover-preview { display: flex; flex-direction: column; align-items: flex-start; gap: 12px; min-width: 0; }
.quick-cover-workspace strong { font-size: 14px; font-weight: 400; overflow-wrap: anywhere; }
.publication-video { display: block; width: 100%; max-height: 65vh; background: var(--wt-color-bg-subtle); }
.publication-image-button { display: block; padding: 0; border: 1px solid var(--wt-border); border-radius: 4px; overflow: hidden; background: var(--wt-color-bg-subtle); cursor: zoom-in; max-width: 100%; }
.publication-image-button img { display: block; width: 220px; height: 165px; object-fit: contain; max-width: 100%; }
.publication-image-button span { display: block; padding: 8px; color: var(--wt-primary); font-size: 12px; }
.quick-selected-asset .publication-video { display: block; width: 100%; max-height: 65vh; background: var(--wt-color-bg-subtle); }
.publication-image-button { flex: none; }
.quick-selected-asset .publication-image-button img { width: 72px; height: 52px; }
.publication-cover-summary { display: flex; align-items: center; gap: 24px; flex-wrap: wrap; }
.publication-cover-summary > span { overflow-wrap: anywhere; }
.publishing-page .pagination-bar { border-top: 1px solid var(--wt-border); padding: 0; }
.publication-content {
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 4px;
}
.publication-content strong {
  font-weight: 500;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.publication-content small {
  color: var(--wt-text-tertiary);
}
.publication-description {
  overflow-wrap: anywhere;
  white-space: pre-wrap;
}
@media (max-width: 720px) {
  .publishing-page :deep(.t-table__cell--fixed-right) { position: static; }
  .publishing-page :deep(.t-table__cell--fixed-right-first::after) { display: none; }
  .quick-resource-grid,
  .quick-resource-grid.two {
    grid-template-columns: 1fr;
  }
  .quick-cover-workspace { grid-template-columns: 1fr; }
  .quick-selected-asset { flex-wrap: wrap; }
  .quick-selected-asset > div { min-width: 0; flex: 1 1 160px; }
  .quick-selected-asset strong { overflow-wrap: anywhere; }
}
@container (max-width: 560px) {
  .quick-resource-grid, .quick-resource-grid.two, .quick-cover-workspace { grid-template-columns: 1fr; }
  .quick-selected-asset { flex-wrap: wrap; }
  .quick-selected-asset > div { flex: 1 1 100%; }
  .quick-selected-asset strong { overflow-wrap: anywhere; }
}
</style>
