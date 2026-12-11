<script setup>
import { onMounted, onUnmounted, ref, watch, computed } from 'vue'
import {
  AppIcon, ChevronDownIcon, CloudUploadIcon, CopyIcon, FolderIcon, FolderOpenIcon, HistoryIcon, ImageIcon, VideoIcon,
} from 'tdesign-icons-vue-next'
import { opColumnWidth } from '../../../shared/ui/resource/opColumnWidth.js'
import { createFilesClient } from '../../../shared/api/files.js'
import { formatDateTime } from '../../../shared/utils/datetime.js'
import { feedback } from '../../../shared/ui/feedback/index.js'
import FeedbackAlert from '../../../shared/ui/feedback/FeedbackAlert.vue'
import ResourceCard from '../../../shared/ui/resource/ResourceCard.vue'
import ResourcePageHeader from '../../../shared/ui/resource/ResourcePageHeader.vue'
import ResourceFilterBar from '../../../shared/ui/resource/ResourceFilterBar.vue'
import ResourceOverlay from '../../../shared/ui/resource/ResourceOverlay.vue'
import ResourceForm from '../../../shared/ui/resource/ResourceForm.vue'
import ResourceRowActions from '../../../shared/ui/resource/ResourceRowActions.vue'
import FileThumbnail from '../../../shared/ui/resource/FileThumbnail.vue'

const props = defineProps({ videoLibrary: Boolean })
const client = createFilesClient()
const pageTitle = computed(() => props.videoLibrary ? '视频库' : '文件管理')
const createLabel = computed(() => props.videoLibrary ? '上传视频' : '新建文件')
const directories = ref([]), selectedDirectory = ref('all')
const collapsedDirectories = ref({})
const directoryRoots = computed(() => directories.value.filter(entry => !entry.parent).map(entry => ({
  ...entry,
  children: directories.value.filter(child => child.parent === entry.id),
})))
const directoryIcons = { all: AppIcon, history: HistoryIcon }
const currentDirectory = computed(() => directories.value.find(entry => entry.id === selectedDirectory.value))
const searchPlaceholder = computed(() => currentDirectory.value && selectedDirectory.value !== 'all'
  ? `在${currentDirectory.value.label}中搜索文件名或 ID`
  : '搜索文件名或 ID')
const lockedType = computed(() => props.videoLibrary ? 'video' : currentDirectory.value?.type)
const typeOptions = [{label:'图片',value:'image'},{label:'视频',value:'video'}]
const originLabels = {
  upload: '用户上传', output_material_cover: '素材封面', output_first_frame: '成片首帧',
  publication_crop: '发布裁剪', publication_template: '模板合成', template_preview: '模板预览',
}
const uploadType = ref(''), uploadedFileId = ref(null)
const registerVisible = ref(false), registerId = ref('')
const referenceReasons = ref({})
function sourceLabel(row) {
  const { origin_type: type, origin_note: note } = row.metadata || {}
  const metadata = row.metadata || {}
  const legacyType = metadata.render_version === 'output-thumbnail.v1'
    ? 'output_first_frame' : metadata.source === 'upload' ? 'upload' : ''
  const title = originLabels[type || legacyType] || '来源未记录'
  return note ? `${title} · ${note}` : title
}
const items = ref([]), loading = ref(false), error = ref('')
const filters = ref({ search: '', type: '' })
const appliedFilters = ref({ ...filters.value })
const hasAppliedFilters = computed(() => !!(appliedFilters.value.search || appliedFilters.value.type))
const page = ref(1), pageSize = ref(10), total = ref(0), uploadMaxBytes = ref(0)
const uploadVisible = ref(false), uploadName = ref(''), uploadFile = ref(null), previewURL = ref('')
const busy = ref(false), formError = ref('')
const renameVisible = ref(false), editing = ref(null), renameName = ref('')
const linkVisible = ref(false), linkValue = ref('')
const columns = [
  { colKey: 'id', title: 'ID', width: 70 },
  { colKey: 'filename', title: '文件名', width: 260, ellipsis: true },
  { colKey: 'type', title: '类型', width: 80 },
  { colKey: 'origin', title: '来源', width: 155, ellipsis: true },
  { colKey: 'size_bytes', title: '大小', width: 100 },
  { colKey: 'owner_name', title: '上传人', width: 120 },
  { colKey: 'team_name', title: '运营团队', width: 130 },
  { colKey: 'created_at', title: '上传时间', width: 160 },
  { colKey: 'op', title: '操作', width: opColumnWidth(['预览', '下载', '编辑', '删除'], { variant: 'text' }), fixed: 'right' },
]
const tableScroll = { x: `${columns.reduce((sum, column) => sum + column.width, 0)}px` }
const imageExtensions = ['png', 'jpg', 'jpeg', 'webp', 'gif']
const videoExtensions = ['mp4', 'm4v', 'mov', 'webm', 'mkv']
const acceptedFiles = computed(() => (uploadType.value === 'video' ? videoExtensions : imageExtensions).map(ext => `.${ext}`).join(','))
let sequence = 0
function sizeLabel(bytes) { return bytes >= 1048576 ? `${(bytes / 1048576).toFixed(1)} MB` : `${(bytes / 1024).toFixed(1)} KB` }
async function load() {
  const current = ++sequence
  loading.value = true; error.value = ''
  try {
    const params = { search: appliedFilters.value.search, page: page.value, page_size: pageSize.value }
    const data = props.videoLibrary ? await client.listVideos(params) : await client.list({
      ...params, type: lockedType.value || appliedFilters.value.type, directory: selectedDirectory.value,
    })
    if (current !== sequence) return
    directories.value = data.directories || []
    items.value = data.items || []; total.value = data.total || 0; uploadMaxBytes.value = data.upload_max_bytes || 0
  } catch (e) { if (current === sequence) error.value = e.message }
  finally { if (current === sequence) loading.value = false }
}
function query() { appliedFilters.value = { ...filters.value }; page.value = 1; load() }
function toggleDirectory(id) {
  collapsedDirectories.value[id] = !collapsedDirectories.value[id]
}
function selectDirectory(id) {
  if (id === selectedDirectory.value) return
  selectedDirectory.value = id
  page.value = 1
  load()
}
function changePageSize() { page.value = 1; load() }
function reset() { filters.value = { search: '', type: '' }; query() }
function clearSelection() {
  if (previewURL.value) URL.revokeObjectURL(previewURL.value)
  previewURL.value = ''; uploadFile.value = null
}
function openUpload() {
  clearSelection(); uploadName.value = ''; formError.value = ''; uploadedFileId.value = null
  uploadType.value = props.videoLibrary ? 'video' : selectedDirectory.value.startsWith('upload/') ? lockedType.value : ''
  uploadVisible.value = true
}
function chooseFile(files) {
  if (busy.value) return
  const file = files?.[0]
  if (!file) return
  const extension = file.name.split('.').pop().toLowerCase()
  if (!file.name.includes('.') || !acceptedFiles.value.split(',').includes(`.${extension}`)) { formError.value = '请选择支持的图片或视频文件'; return }
  if (!file.size) { formError.value = '不能上传空文件'; return }
  if (uploadMaxBytes.value && file.size > uploadMaxBytes.value) { formError.value = `文件不能超过 ${sizeLabel(uploadMaxBytes.value)}`; return }
  clearSelection()
  uploadFile.value = file; uploadName.value = file.name; formError.value = ''
  if (imageExtensions.includes(extension)) previewURL.value = URL.createObjectURL(file)
}
watch(uploadType, () => { if (uploadVisible.value) clearSelection() })
watch(uploadVisible, visible => { if (!visible) clearSelection() })
onUnmounted(clearSelection)
async function upload() {
  if (busy.value) return
  if (!uploadType.value || !uploadName.value.trim() || !uploadFile.value) { formError.value = '请选择目录、文件并填写文件名'; return }
  if (uploadMaxBytes.value && uploadFile.value.size > uploadMaxBytes.value) { formError.value = `文件不能超过 ${sizeLabel(uploadMaxBytes.value)}`; return }
  busy.value = true; formError.value = ''
  try {
    if (!uploadedFileId.value) uploadedFileId.value = (await client.upload(uploadName.value.trim(), uploadFile.value)).id
    if (props.videoLibrary) await client.registerVideo(uploadedFileId.value)
    uploadVisible.value = false; feedback.toast.success(props.videoLibrary ? '视频已入库' : '文件已创建'); page.value = 1; await load()
  } catch (e) { formError.value = e.message }
  finally { busy.value = false }
}
function openRegister() {
  registerId.value = ''; formError.value = ''; registerVisible.value = true
}
async function register() {
  if (busy.value || !/^[1-9]\d*$/.test(registerId.value) || !Number.isSafeInteger(Number(registerId.value))) {
    formError.value = '请填写有效的文件 ID'
    return
  }
  busy.value = true; formError.value = ''
  try {
    await client.registerVideo(registerId.value)
    registerVisible.value = false; page.value = 1
    feedback.toast.success('视频已入库'); await load()
  } catch (e) { formError.value = e.message }
  finally { busy.value = false }
}
function openRename(file) { editing.value = file; renameName.value = file.name; formError.value = ''; renameVisible.value = true }
async function rename() {
  if (busy.value) return
  if (!renameName.value.trim()) { formError.value = '请填写文件名'; return }
  busy.value = true; formError.value = ''
  try { await client.rename(editing.value.id, renameName.value.trim()); renameVisible.value = false; feedback.toast.success('文件已保存'); await load() }
  catch (e) { formError.value = e.message }
  finally { busy.value = false }
}
async function copy(file) {
  try { linkValue.value = client.publicURL(file) }
  catch (e) { feedback.toast.error(e.message); return }
  try { await navigator.clipboard.writeText(linkValue.value); feedback.toast.success('文件链接已复制') }
  catch { linkVisible.value = true }
}
async function remove(file) {
  const removingEntry = props.videoLibrary
  if (!removingEntry && !file.deleted_at) {
    try {
      const { reason } = await client.usage(file.id)
      referenceReasons.value[file.id] = reason
      if (reason) {
        feedback.toast.error(reason)
        return
      }
    } catch (e) { feedback.toast.error(e.message); return }
  }
  const title = removingEntry ? '移出视频库' : '删除文件'
  const message = removingEntry ? `将「${file.filename}」移出视频库？原文件仍可在文件管理中使用。` : `删除「${file.filename}」后，其链接将无法继续使用。`
  if (!await feedback.confirmWarning({ title, message, confirmText: removingEntry ? '移出' : '删除', danger: true })) return
  try {
    if (removingEntry) await client.unregisterVideo(file.id)
    else await client.delete(file.id)
    feedback.toast.success(removingEntry ? '已移出视频库' : '文件已删除')
    if (items.value.length === 1 && page.value > 1) page.value--
    await load()
  } catch (e) {
    if (e.message?.includes('文件正在被')) referenceReasons.value[file.id] = e.message
    feedback.toast.error(e.message); await load()
  }
}
onMounted(load)
</script>

<template>
  <div class="wt-resource-page resource-list-page resource-visual-approved files-page">
    <ResourcePageHeader :title="pageTitle">
      <template #actions>
        <t-button v-if="videoLibrary" variant="outline" @click="openRegister">登记已有视频</t-button>
        <t-button theme="primary" @click="openUpload">{{ createLabel }}</t-button>
      </template>
    </ResourcePageHeader>
    <ResourceCard class="resource-list-panel files-panel" :class="{ 'files-panel--tree': !videoLibrary }">
      <nav v-if="!videoLibrary" class="files-directory" aria-label="文件目录">
        <ul class="files-directory__roots">
          <li v-for="entry in directoryRoots" :key="entry.id">
            <div class="files-directory__row" :class="{ 'files-directory__row--current': entry.id === selectedDirectory }">
              <button v-if="entry.children.length" type="button" class="files-directory__toggle"
                :aria-label="`${collapsedDirectories[entry.id] ? '展开' : '收起'}${entry.label}`"
                :aria-expanded="!collapsedDirectories[entry.id]" :aria-controls="`file-directory-${entry.id}`"
                @click="toggleDirectory(entry.id)">
                <ChevronDownIcon aria-hidden="true" />
              </button>
              <button type="button" class="files-directory__item"
                :aria-current="entry.id === selectedDirectory ? 'true' : undefined" @click="selectDirectory(entry.id)">
                <component :is="directoryIcons[entry.id] || (collapsedDirectories[entry.id] ? FolderIcon : FolderOpenIcon)" aria-hidden="true" />
                {{ entry.label }}
              </button>
            </div>
            <ul v-if="entry.children.length" v-show="!collapsedDirectories[entry.id]" :id="`file-directory-${entry.id}`" class="files-directory__children">
              <li v-for="child in entry.children" :key="child.id">
                <button type="button" class="files-directory__item files-directory__item--child"
                  :aria-current="child.id === selectedDirectory ? 'true' : undefined" @click="selectDirectory(child.id)">
                  <component :is="child.type === 'video' ? VideoIcon : ImageIcon" aria-hidden="true" />
                  {{ child.label }}
                </button>
              </li>
            </ul>
          </li>
        </ul>
      </nav>
      <div class="resource-list-panel files-list">
        <FeedbackAlert v-if="error" theme="error" :message="error"><template #operation><t-button variant="text" :disabled="loading" @click="load">重试</t-button></template></FeedbackAlert>
        <ResourceFilterBar>
          <label class="wt-filter-field wt-filter-field--wide"><span class="wt-filter-field__label">文件搜索</span><t-input v-model="filters.search" clearable :placeholder="searchPlaceholder" @enter="query" /></label>
          <label v-if="!videoLibrary" class="wt-filter-field"><span class="wt-filter-field__label">文件类型</span>
            <t-select v-if="lockedType" :value="lockedType" :options="typeOptions" placeholder="全部" disabled />
            <t-select v-else v-model="filters.type" :options="typeOptions" clearable placeholder="全部" />
          </label>
          <div class="wt-filter-actions"><t-button theme="primary" @click="query">查询</t-button><t-button variant="outline" @click="reset">重置</t-button></div>
        </ResourceFilterBar>
        <div class="table-scroll-wrap resource-data-table"><t-table class="wt-resource-table" :data="items" :columns="columns" row-key="id" :loading="loading" :scroll="tableScroll" size="small" hover>
          <template #empty><t-empty :description="error ? '暂无法加载文件' : hasAppliedFilters ? '未找到符合条件的文件' : '暂无文件'">
            <template v-if="!error && (hasAppliedFilters || videoLibrary)" #action>
              <t-button variant="outline" @click="hasAppliedFilters ? reset() : openUpload()">{{ hasAppliedFilters ? '重置' : createLabel }}</t-button>
            </template>
          </t-empty></template>
          <template #filename="{row}"><span class="file-name-cell"><FileThumbnail v-if="row.type === 'image' && !row.deleted_at" :thumbnail-url="row.thumbnail_url" :public-url="row.public_url" :src="row.resource_path" /><span class="file-name-cell__text" :title="row.filename">{{ row.filename }}</span><t-button v-if="!row.deleted_at && row.public_url" size="small" variant="text" class="file-copy" title="复制文件链接" :aria-label="`复制文件链接：${row.filename}`" @click="copy(row)"><CopyIcon /></t-button></span></template>
          <template #type="{row}"><t-tag variant="light">{{ row.type === 'video' ? '视频' : '图片' }}</t-tag></template>
          <template #origin="{row}"><span :title="sourceLabel(row)">{{ sourceLabel(row) }}</span></template>
          <template #size_bytes="{row}">{{ sizeLabel(row.size_bytes) }}</template>
          <template #owner_name="{row}">{{ row.owner_name || `用户 ${row.owner_id}` }}</template>
          <template #team_name="{row}">{{ row.team_name || '—' }}</template>
          <template #created_at="{row}">{{ formatDateTime(row.created_at) }}</template>
          <template #op="{row}"><ResourceRowActions>
            <t-button v-if="!row.deleted_at" tag="a" size="small" variant="text" :href="client.resourceURL(row)" target="_blank" rel="noopener noreferrer">预览</t-button>
            <t-button v-if="!row.deleted_at" tag="a" size="small" variant="text" :href="row.type === 'video' ? `${client.resourceURL(row)}?download=1` : client.resourceURL(row)" :download="row.type === 'image' ? row.filename : undefined" target="_blank" rel="noopener noreferrer">下载</t-button>
            <t-button v-if="!row.deleted_at" size="small" variant="text" @click="openRename(row)">编辑</t-button>
            <t-button size="small" variant="text" class="is-danger" @click="remove(row)">{{ videoLibrary ? '移出' : row.deleted_at ? '重试删除' : '删除' }}</t-button>
            <span v-if="referenceReasons[row.id]" class="file-help" :title="referenceReasons[row.id]">正在使用</span>
          </ResourceRowActions></template>
        </t-table></div>
        <div class="pagination-bar"><t-pagination v-model:current="page" v-model:page-size="pageSize" :total="total" :show-jumper="false" :page-size-options="[10,20,50]" @current-change="load" @page-size-change="changePageSize" /></div>
      </div>
    </ResourceCard>
    <ResourceOverlay v-model:visible="uploadVisible" :title="createLabel" :busy="busy">
      <FeedbackAlert v-if="formError" theme="error" :message="formError" />
      <ResourceForm>
        <t-form-item v-if="!videoLibrary" label="存储目录" required>
          <t-select v-model="uploadType" :options="typeOptions.map(option => ({ ...option, label: `上传文件 / ${option.label}` }))"
            placeholder="请选择存储目录" :disabled="busy || !!uploadedFileId" />
        </t-form-item>
        <t-form-item label="选择文件" required>
          <div class="file-choice">
            <t-upload class="file-picker" theme="custom" draggable :auto-upload="false" :files="[]" :upload-button="null" :show-upload-progress="false" :use-mock-progress="false" :multiple="false" :disabled="busy || !uploadType || !!uploadedFileId" :accept="acceptedFiles" :input-attributes="{'aria-label':'选择图片或视频'}" @select-change="chooseFile">
              <template #dragContent>
                <div class="file-picker__content">
                  <CloudUploadIcon class="file-picker__icon" />
                  <t-button variant="text" theme="primary" :disabled="busy || !uploadType || !!uploadedFileId">{{ uploadFile ? '重新选择文件' : '点击选择文件' }}</t-button>
                  <span class="file-help">{{ uploadType === 'video' ? '或拖拽视频到这里' : '或拖拽图片到这里' }}</span>
                </div>
              </template>
            </t-upload>
            <div v-if="uploadFile" class="selected-file">
              <img v-if="previewURL" :src="previewURL" alt="所选图片预览" class="selected-file__preview" />
              <div v-else class="selected-file__preview selected-file__video"><VideoIcon /></div>
              <div class="selected-file__info"><strong :title="uploadFile.name">{{ uploadFile.name }}</strong><span>{{ sizeLabel(uploadFile.size) }}</span></div>
              <t-button variant="text" :disabled="busy || !!uploadedFileId" @click="clearSelection">移除</t-button>
            </div>
            <span class="file-help">{{ uploadType === 'video' ? '支持 MP4、MOV、WEBM、MKV' : '支持 PNG、JPG、WEBP、GIF' }}<span v-if="uploadMaxBytes">，单个文件不超过 {{ sizeLabel(uploadMaxBytes) }}</span>。</span>
          </div>
        </t-form-item>
        <t-form-item label="文件名" required><t-input v-model="uploadName" :maxlength="80" :disabled="busy || !!uploadedFileId" placeholder="请填写文件名，可修改预填名称" /></t-form-item>
      </ResourceForm>
      <p v-if="busy" class="file-help" role="status">正在上传并校验文件，请稍候…</p>
      <template #footer><t-button variant="outline" :disabled="busy" @click="uploadVisible = false">取消</t-button><t-button theme="primary" :loading="busy" :disabled="!uploadType || !uploadFile || !uploadName.trim()" @click="upload">保存</t-button></template>
    </ResourceOverlay>
    <ResourceOverlay v-model:visible="registerVisible" title="登记已有视频" :busy="busy">
      <FeedbackAlert v-if="formError" theme="error" :message="formError" />
      <ResourceForm><t-form-item label="文件 ID" required><t-input v-model="registerId" :disabled="busy" placeholder="输入文件管理中的视频 ID" /></t-form-item></ResourceForm>
      <template #footer><t-button variant="outline" :disabled="busy" @click="registerVisible = false">取消</t-button><t-button theme="primary" :loading="busy" :disabled="!registerId.trim()" @click="register">登记</t-button></template>
    </ResourceOverlay>
    <ResourceOverlay v-model:visible="renameVisible" :title="videoLibrary ? '编辑视频' : '编辑文件'" :busy="busy">
      <FeedbackAlert v-if="formError" theme="error" :message="formError" />
      <ResourceForm><t-form-item label="文件名" required><t-input v-model="renameName" :maxlength="80" :disabled="busy" placeholder="请填写文件名" /></t-form-item></ResourceForm>
      <template #footer><t-button variant="outline" :disabled="busy" @click="renameVisible = false">取消</t-button><t-button theme="primary" :loading="busy" @click="rename">保存</t-button></template>
    </ResourceOverlay>
    <ResourceOverlay v-model:visible="linkVisible" title="文件链接" :footer="false"><p>请选择并复制以下链接：</p><t-textarea :value="linkValue" readonly /></ResourceOverlay>
  </div>
</template>

<style scoped>
.files-panel--tree {
  display: grid;
  grid-template-columns: 160px minmax(0, 1fr);
  min-block-size: 384px;
}
.files-directory {
  min-width: 0;
  padding: 12px 10px;
  border-inline-end: 1px solid var(--wt-border);
  background: color-mix(in srgb, var(--wt-bg-page) 65%, var(--wt-bg-card));
}
.files-directory__roots,
.files-directory__children { list-style: none; }
.files-directory__roots { display: grid; gap: 4px; margin: 0; padding: 0; }
.files-directory__row {
  display: grid;
  grid-template-columns: 24px minmax(0, 1fr);
  align-items: center;
  border-radius: var(--wt-radius-sm);
}
.files-directory__toggle,
.files-directory__item {
  display: flex;
  align-items: center;
  border: 0;
  border-radius: var(--wt-radius-sm);
  color: inherit;
  background: transparent;
  font: inherit;
  cursor: pointer;
}
.files-directory__toggle {
  justify-content: center;
  width: 24px;
  min-height: 30px;
  padding: 0;
  color: var(--wt-text-secondary);
}
.files-directory__toggle:hover { background: var(--wt-border); }
.files-directory__toggle[aria-expanded='false'] .t-icon { transform: rotate(-90deg); }
.files-directory__item {
  grid-column: 2;
  gap: 7px;
  min-height: 34px;
  width: 100%;
  padding: 4px 6px;
  text-align: start;
  white-space: nowrap;
}
.files-directory__item .t-icon { flex: none; font-size: 16px; }
.files-directory__row:hover,
.files-directory__item--child:hover { background: var(--wt-bg-page); }
.files-directory__row.files-directory__row--current,
.files-directory__item--child[aria-current] {
  color: var(--wt-primary);
  background: var(--td-brand-color-light);
  font-weight: 400;
}
.files-directory__toggle:focus-visible,
.files-directory__item:focus-visible { outline: 2px solid var(--wt-primary); outline-offset: -2px; }
.files-directory__children {
  margin: 2px 0 4px;
  margin-inline-start: 31px;
  padding: 0 0 0 8px;
  border-inline-start: 1px solid var(--wt-border);
}
.files-directory__item--child { color: var(--wt-text-secondary); }
.files-list { min-width: 0; }
.files-panel--tree .files-list { display: flex; flex-direction: column; }
.files-panel--tree .resource-data-table { flex: 1 0 auto; }
@media (max-width: 760px) {
  .files-panel--tree { grid-template-columns: minmax(0, 1fr); grid-template-rows: auto 1fr; }
  .files-directory { border-inline-end: 0; border-block-end: 1px solid var(--wt-border); }
  .files-directory__roots { grid-template-columns: repeat(auto-fit, minmax(128px, 1fr)); align-items: start; }
}
.file-name-cell{display:flex;align-items:center;gap:6px;min-width:0}
.file-name-cell__text{overflow:hidden;text-overflow:ellipsis;white-space:nowrap;min-width:0}
.file-copy{flex:none;min-width:32px;height:32px;padding:0;color:var(--wt-text-tertiary)}
.file-copy:focus-visible{outline:2px solid var(--wt-primary);outline-offset:2px}

.file-choice{display:flex;flex-direction:column;gap:12px;min-width:0;width:100%}
.file-help{color:var(--wt-text-tertiary);font-size:13px;line-height:1.6}
.file-picker{width:100%}
.file-picker :deep(.t-upload__dragger){width:100%;box-sizing:border-box}
.file-picker__content{display:flex;flex-direction:column;align-items:center;gap:4px;padding:20px 12px}
.file-picker__icon{font-size:28px;color:var(--wt-primary);margin-bottom:4px}
.selected-file{display:flex;align-items:center;gap:12px;padding:12px;border:1px solid var(--wt-border);border-radius:var(--wt-radius-sm);min-width:0}
.selected-file__preview{width:56px;height:56px;flex:none;object-fit:contain;border-radius:var(--wt-radius-sm);background:var(--wt-bg-page)}
.selected-file__video{display:grid;place-items:center;font-size:28px;color:var(--wt-primary)}
.selected-file__info{display:flex;flex:1;min-width:0;flex-direction:column;gap:4px;font-size:13px}
.selected-file__info strong{overflow:hidden;text-overflow:ellipsis;white-space:nowrap;font-weight:400}
.selected-file__info span{color:var(--wt-text-tertiary)}
</style>
