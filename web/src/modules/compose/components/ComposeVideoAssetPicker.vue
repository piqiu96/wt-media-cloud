<script setup>
import { computed, ref, watch } from 'vue'
import { createFilesClient } from '../../../shared/api/files.js'
import { createImageClient } from '../../../shared/api/image.js'
import FeedbackAlert from '../../../shared/ui/feedback/FeedbackAlert.vue'
import ResourceFilterBar from '../../../shared/ui/resource/ResourceFilterBar.vue'
import ResourceOverlay from '../../../shared/ui/resource/ResourceOverlay.vue'
import ResourceRowActions from '../../../shared/ui/resource/ResourceRowActions.vue'
import { formatDateTime } from '../../../shared/utils/datetime.js'
import { assetText } from '../strategySettings.js'

const props = defineProps({ aspect: String, modelValue: Number, kind: String, teamId: Number, assets: Object })
const emit = defineEmits(['update:modelValue', 'asset'])
const files = createFilesClient()
const images = createImageClient()
const video = computed(() => props.kind === 'video')
const label = computed(() => video.value ? '视频' : '图片')
const visible = ref(false)
const loading = ref(false)
const error = ref('')
const search = ref('')
const page = ref(1)
const total = ref(0)
const rows = ref([])
const selected = computed(() => video.value && props.assets?.[props.modelValue])
const columns = computed(() => [
  { colKey: 'id', title: 'ID', width: 80 },
  { colKey: 'filename', title: '文件名', ellipsis: true },
  ...(video.value ? [{ colKey: 'duration', title: '时长', width: 96 }] : []),
  { colKey: 'resolution', title: '分辨率', width: 126 },
  { colKey: 'size_bytes', title: '大小', width: 100 },
  { colKey: 'created_at', title: '上传时间', width: 164 },
  { colKey: 'op', title: '操作', width: 120, fixed: 'right' },
])
let sequence = 0
watch(() => props.teamId, () => {
  visible.value = false
  sequence++
})
async function load(current = 1) {
  const request = ++sequence
  loading.value = true
  error.value = ''
  page.value = current
  rows.value = []
  try {
    const params = { search: search.value.trim(), page: current, page_size: 10 }
    const data = video.value
      ? await files.listVideos({ ...params, aspect: props.aspect, team_id: props.teamId })
      : await images.listImageAsset(params)
    if (request !== sequence) return
    rows.value = data.items.map(row => ({ ...row, ...row.metadata, filename: row.filename || row.name }))
    total.value = data.total
  } catch (err) {
    if (request === sequence) error.value = err.message
  } finally {
    if (request === sequence) loading.value = false
  }
}
function openPicker() {
  visible.value = true
  search.value = ''
  load(1)
}
function reset() {
  search.value = ''
  load(1)
}
function preview(row) {
  if (!row?.resource_path) return
  window.open(files.resourceURL(row), '_blank', 'noopener')
}
function choose(row) {
  if (video.value) emit('asset', row)
  emit('update:modelValue', Number(video.value ? row.id : row.file_id))
  visible.value = false
}
</script>

<template>
  <div class="asset-picker">
    <template v-if="modelValue">
      <span>{{ assetText({ resource_type: kind }, modelValue, { video_assets: assets }) }}</span>
      <t-link v-if="selected?.resource_path" theme="primary" :href="files.resourceURL(selected)" target="_blank">预览</t-link>
    </template>
    <t-button variant="outline" :disabled="video && !teamId" @click="openPicker">
      {{ modelValue ? '更换' : `从${label}库选择${label}` }}
    </t-button>
    <t-link v-if="modelValue" theme="primary" @click="emit('update:modelValue', null)">清空</t-link>
    <Teleport to="body">
      <ResourceOverlay v-model:visible="visible" form-actions :title="`从${label}库选择${label}`" :width="960" :footer="false">
        <template #alert><FeedbackAlert v-if="error" theme="error" :message="error" /></template>
        <ResourceFilterBar>
          <label class="wt-filter-field wt-filter-field--wide">
            <span class="wt-filter-field__label">文件搜索</span>
            <t-input v-model="search" placeholder="搜索文件名或 ID" clearable @enter="load(1)" @clear="load(1)" />
          </label>
          <div class="wt-filter-actions">
            <t-button theme="primary" @click="load(1)">查询</t-button>
            <t-button variant="outline" @click="reset">重置</t-button>
          </div>
        </ResourceFilterBar>
        <div class="table-scroll-wrap resource-data-table resource-embedded-table is-flush">
          <t-table
            class="wt-resource-table"
            row-key="id"
            :columns="columns"
            :data="rows"
            :loading="loading"
            :empty="`暂无可选${label}`"
          >
            <template #duration="{ row }">{{ row.duration ? `${Number(row.duration.toFixed(2))} 秒` : '—' }}</template>
            <template #resolution="{ row }">{{ row.width && row.height ? `${row.width} × ${row.height}` : '—' }}</template>
            <template #size_bytes="{ row }">{{ row.size_bytes ? `${(row.size_bytes / 1048576).toFixed(2)} MB` : '—' }}</template>
            <template #created_at="{ row }">{{ formatDateTime(row.created_at) }}</template>
            <template #op="{ row }">
              <ResourceRowActions>
                <t-button v-if="row.resource_path" size="small" variant="text" @click="preview(row)">预览</t-button>
                <t-button size="small" variant="text" @click="choose(row)">选择</t-button>
              </ResourceRowActions>
            </template>
          </t-table>
        </div>
        <div class="pagination-bar">
          <t-pagination :current="page" :total="total" :page-size="10" :show-jumper="false" :show-page-size="false" @current-change="load" />
        </div>
      </ResourceOverlay>
    </Teleport>
  </div>
</template>

<style scoped>
.asset-picker { display: flex; gap: 12px; align-items: center; flex-wrap: wrap; overflow-wrap: anywhere; }
</style>
