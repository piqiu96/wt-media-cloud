<script setup>
import { onBeforeUnmount, ref } from 'vue'
import coverUrl from '../../public/images/home/hero.png?url'
import FeedbackAlert from '../../src/shared/ui/feedback/FeedbackAlert.vue'
import OperationProgressDialog from '../../src/shared/ui/feedback/OperationProgressDialog.vue'
import { feedback } from '../../src/shared/ui/feedback/index.js'
import ResourceCard from '../../src/shared/ui/resource/ResourceCard.vue'
import ResourceEmptyState from '../../src/shared/ui/resource/ResourceEmptyState.vue'
import ResourceNameLink from '../../src/shared/ui/resource/ResourceNameLink.vue'
import ResourceOverlay from '../../src/shared/ui/resource/ResourceOverlay.vue'
import ResourcePageLayout from '../../src/shared/ui/resource/ResourcePageLayout.vue'
import ResourceSection from '../../src/shared/ui/resource/ResourceSection.vue'

const loadFailed = ref(true)
const retryingLoad = ref(false)
let retryTimer

function retryLoad() {
  if (retryingLoad.value) return
  retryingLoad.value = true
  retryTimer = setTimeout(() => {
    loadFailed.value = false
    retryingLoad.value = false
  }, 450)
}

const coverExists = ref(true)
const previewVisible = ref(false)
const deleteVisible = ref(false)

function deleteCover() {
  coverExists.value = false
  previewVisible.value = false
  deleteVisible.value = false
  feedback.toast.success('素材已删除')
}

const batchVisible = ref(false)
const batchPhase = ref('running')
const batchItems = ref([])
let batchTimer
const detectionChecks = [
  { key: 'cover', label: '活动封面', status: 'success', reason: '文件可读取' },
  { key: 'trailer', label: '活动预告', status: 'failed', reason: '读取超时，可重试' },
  { key: 'old', label: '旧版封面', status: 'skipped', reason: '素材已归档' },
  { key: 'poster', label: '活动海报', status: 'unconfirmed', reason: '检测结果尚未返回' },
  { key: 'ending', label: '片尾画面', status: 'success', reason: '文件可读取' },
  { key: 'portrait', label: '竖版封面', status: 'pending', reason: '检测连接已断开' },
]

function runChecks(checks) {
  batchPhase.value = 'running'
  let index = 0
  function next() {
    const check = checks[index++]
    if (!check) {
      batchPhase.value = 'result'
      return
    }
    const item = batchItems.value.find(item => item.key === check.key)
    if (check.status === 'pending') {
      item.reason = check.reason
      batchPhase.value = 'result'
      return
    }
    item.status = 'processing'
    item.reason = ''
    // Keep all six observable states on screen while the fifth check is in flight.
    batchTimer = setTimeout(() => {
      item.status = check.status
      item.reason = check.reason
      next()
    }, check.key === 'ending' ? 2400 : 450)
  }
  next()
}

function startBatch() {
  const checks = detectionChecks.filter(check => check.key !== 'cover' || coverExists.value)
  batchItems.value = checks.map(({ key, label }) => ({ key, label, status: 'pending', reason: '' }))
  batchVisible.value = true
  runChecks(checks)
}

function retryBatch() {
  const failedChecks = batchItems.value.filter(item => item.status === 'failed')
  runChecks(failedChecks.map(item => ({ key: item.key, status: 'success', reason: '重试后文件可读取' })))
}

function verifyBatch() {
  for (const item of batchItems.value) {
    if (item.status !== 'unconfirmed') continue
    item.status = 'success'
    item.reason = '已核实文件可读取'
  }
}

onBeforeUnmount(() => {
  clearTimeout(retryTimer)
  clearTimeout(batchTimer)
})
</script>

<template>
  <ResourcePageLayout title="操作反馈">
    <template v-if="!loadFailed" #actions>
      <t-button theme="primary" @click="startBatch">批量检测</t-button>
    </template>
    <template v-if="loadFailed" #alert>
      <FeedbackAlert theme="error" message="操作反馈页面加载失败">
        <template #operation>
          <t-button theme="primary" variant="text" :loading="retryingLoad" @click="retryLoad">重试</t-button>
        </template>
      </FeedbackAlert>
    </template>

    <ResourceCard v-if="!loadFailed">
      <ResourceSection title="检测配置">
        <t-button theme="default" @click="feedback.toast.success('配置已保存')">保存配置</t-button>
      </ResourceSection>
      <ResourceSection title="封面素材">
        <div v-if="coverExists" class="feedback-scene-media-actions">
          <t-popup v-model:visible="previewVisible" trigger="click" placement="bottom-left" attach="body">
            <ResourceNameLink behavior="preview" :aria-expanded="previewVisible" @keydown.esc="previewVisible = false">预览活动封面</ResourceNameLink>
            <template #content>
              <div role="dialog" aria-label="预览活动封面">
                <img class="feedback-scene-cover" :src="coverUrl" alt="活动封面" />
              </div>
            </template>
          </t-popup>
          <t-tooltip content="素材正在归档，归档完成后可下载" placement="bottom">
            <span class="feedback-scene-tooltip-trigger" tabindex="0" data-testid="feedback-disabled-download"
              aria-label="素材正在归档，归档完成后可下载">
              <t-button theme="default" disabled>下载原图</t-button>
            </span>
          </t-tooltip>
          <t-button theme="danger" variant="text" @click="deleteVisible = true">删除素材</t-button>
        </div>
        <ResourceEmptyState v-else variant="empty" title="暂无封面素材" />
      </ResourceSection>
    </ResourceCard>
  </ResourcePageLayout>

  <ResourceOverlay v-model:visible="deleteVisible" title="删除素材" :width="440">
    <p class="feedback-scene-deletion">将删除「活动封面」及其预览图。已发布作品和其他素材会保留。删除后无法恢复。</p>
    <template #footer>
      <t-button theme="default" @click="deleteVisible = false">取消</t-button>
      <t-button theme="danger" variant="base" @click="deleteCover">删除</t-button>
    </template>
  </ResourceOverlay>

  <OperationProgressDialog :visible="batchVisible" title="批量检测进度" :phase="batchPhase" :items="batchItems" done-label="关闭"
    @retry="retryBatch" @verify="verifyBatch" @done="batchVisible = false" />
</template>

<style scoped>
.feedback-scene-media-actions { display: flex; flex-wrap: wrap; align-items: center; gap: 12px; }
.feedback-scene-cover { display: block; width: min(360px, calc(100vw - 64px)); height: auto; max-height: 240px; object-fit: contain; }
.feedback-scene-tooltip-trigger { display: inline-flex; }
.feedback-scene-deletion { margin: 0; }
</style>
