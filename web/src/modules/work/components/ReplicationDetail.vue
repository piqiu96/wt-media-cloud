<script setup>
import { computed, ref } from 'vue';
import { createComposeClient } from '../../../shared/api/compose.js';
import { createFilesClient } from '../../../shared/api/files.js';
import { publicObjectReadUrl } from '../../../shared/utils/objectReadUrl.js';
import { platformLabel } from '../../../shared/utils/platforms.js';
import { formatPublicationTime } from '../../publication/dateTime.js';
import FileThumbnail from '../../../shared/ui/resource/FileThumbnail.vue';
import ResourceAuditStrip from '../../../shared/ui/resource/ResourceAuditStrip.vue';
import ResourceCard from '../../../shared/ui/resource/ResourceCard.vue';
import ResourceDescriptions from '../../../shared/ui/resource/ResourceDescriptions.vue';
import ResourceDetailPage from '../../../shared/ui/resource/ResourceDetailPage.vue';
import ResourceEmptyState from '../../../shared/ui/resource/ResourceEmptyState.vue';
import ResourceNameLink from '../../../shared/ui/resource/ResourceNameLink.vue';
import ResourceOverlay from '../../../shared/ui/resource/ResourceOverlay.vue';
import ResourceSection from '../../../shared/ui/resource/ResourceSection.vue';
import ResourceStatGrid from '../../../shared/ui/resource/ResourceStatGrid.vue';
import ResourceStatusBadge from '../../../shared/ui/resource/ResourceStatusBadge.vue';
import ResourceWizardSteps from '../../../shared/ui/resource/ResourceWizardSteps.vue';
import FeedbackAlert from '../../../shared/ui/feedback/FeedbackAlert.vue';
import ReplicationPublicationLink from './ReplicationPublicationLink.vue';
import ReplicationReferenceLink from './ReplicationReferenceLink.vue';
import {
  canWriteReplication, isReplicationID, replicationActions, replicationCompositionFailures, replicationDegradeCount, replicationHttpURL, replicationItemStatus,
  replicationLinks, replicationModes, replicationStage, replicationStatus,
} from '../replication.js';

const props = defineProps({ task: Object, actor: Object, categoryName: String, strategyName: String, accountNames: Object, busy: Boolean,
  pending: Boolean, waitingForPublish: Boolean, dependencyError: String });
const emit = defineEmits(['back', 'action', 'edit-item', 'replay', 'overlay', 'navigate', 'retry-dependencies']);
const compose = createComposeClient(), files = createFilesClient();
const loadCover = (resourcePath, options) => files.readImage({ resource_path: resourcePath }, options);
const links = computed(() => replicationLinks(props.task));
const rows = computed(() => [...(props.task.items || [])].sort((a, b) => a.item_order - b.item_order)
  .map(item => ({ ...item, links: replicationLinks(props.task, item) })));
const steps = [{ title: '素材准备' }, { title: '合成与配内容' }, { title: '确认并发布' }];
const stats = computed(() => [
  { key: 'target', label: '目标成片', value: props.task.target_count },
  { key: 'composed', label: '已合成就绪', value: props.task.composed_count },
  { key: 'failed', label: '合成失败', value: replicationCompositionFailures(props.task) },
  { key: 'published', label: '已公开作品', value: props.task.published_count },
]);
const auditItems = computed(() => [
  { label: '任务 ID', value: props.task.id },
  { label: '创建时间', value: formatPublicationTime(props.task.created_at) },
]);
const actions = computed(() => replicationActions(props.task, props.actor));
const primary = computed(() => actions.value.find(action =>
  ['start', 'publish', 'retry-material', 'degrade-to-publish'].includes(action.key))?.key);
const footerActions = computed(() => [
  ...actions.value.filter(action => action.key !== primary.value),
  ...actions.value.filter(action => action.key === primary.value),
]);
const reducedCount = computed(() => replicationDegradeCount(props.task));
const canEditReadyItems = computed(() =>
  props.task.status === 'publish_ready' &&
  isReplicationID(props.task.publication_batch_id) &&
  canWriteReplication(props.actor) &&
  props.task.operator_id === String(props.actor?.id),
);
const preview = ref(null), previewURL = ref(''), previewLoading = ref(false), previewError = ref('');
let previewSequence = 0;
const columns = computed(() => [
  { colKey: 'item_order', title: '序号', width: 64 },
  { colKey: 'account', title: '配对账号', minWidth: 125 },
  { colKey: 'cover', title: '封面', width: 102 },
  { colKey: 'content', title: 'AI 标题与成片', minWidth: 194 },
  { colKey: 'status', title: '状态与失败原因', minWidth: 160 },
  { colKey: 'records', title: '关联记录', minWidth: 150 },
  ...(canEditReadyItems.value ? [{ colKey: 'op', title: '操作', width: 88, fixed: 'right' }] : []),
]);
function footerLabel(action) {
  if (action.key === 'degrade-to-publish' && reducedCount.value) return `按现有 ${reducedCount.value} 条发布`;
  if (action.key === 'edit-batch') return '批量调整内容';
  if (action.key === 'publish') return '确认发布';
  if (action.key === 'process-batch' && !props.task.has_exception) return '查看批次';
  return action.label;
}
async function openPreview(item) {
  const current = ++previewSequence;
  preview.value = item;
  emit('overlay', true);
  previewError.value = '';
  previewURL.value = replicationHttpURL(item.video_url);
  previewLoading.value = !previewURL.value && Boolean(item.links.output);
  if (!previewLoading.value) return;
  try {
    const result = await compose.getComposeOutputVideoUrl(item.composite_output_id);
    if (current !== previewSequence) return;
    previewURL.value = replicationHttpURL(publicObjectReadUrl(result?.url));
    if (!previewURL.value) throw new Error('当前成片缺少可播放地址');
  } catch (error) {
    if (current === previewSequence) previewError.value = error.message || '成片加载失败';
  } finally {
    if (current === previewSequence) previewLoading.value = false;
  }
}
function closePreview() {
  previewSequence++;
  preview.value = null;
  emit('overlay', false);
}
</script>

<template>
  <ResourceDetailPage :title="task.name" back-label="返回复刻任务列表" :busy="busy" @back="emit('back')">
    <template #alert>
      <FeedbackAlert v-if="pending" theme="warning" message="操作结果待确认">
        <template #operation><t-button size="small" variant="text" :disabled="busy" @click="emit('replay')">核实结果</t-button></template>
      </FeedbackAlert>
      <FeedbackAlert v-else-if="dependencyError" theme="warning" :message="dependencyError">
        <template #operation><t-button size="small" variant="text" @click="emit('retry-dependencies')">重试</t-button></template>
      </FeedbackAlert>
    </template>
    <ResourceWizardSteps :steps="steps" :current="replicationStage(task)" :allow-step-jump="false" />
    <ResourceCard class="detail-card">
      <ResourceSection title="任务信息">
        <ResourceDescriptions :columns="2">
          <t-descriptions-item label="任务名称" :span="2">{{ task.name }}</t-descriptions-item>
          <t-descriptions-item label="任务状态">
            <ResourceStatusBadge v-bind="replicationStatus(task.status)" />
            <span v-if="task.has_exception && ['composing', 'publishing'].includes(task.status)" class="replication-task-exception">有异常</span>
          </t-descriptions-item>
          <t-descriptions-item label="复刻模式">{{ replicationModes[task.mode] || '—' }}</t-descriptions-item>
          <t-descriptions-item label="目标平台">{{ platformLabel(task.platform) }}</t-descriptions-item>
          <t-descriptions-item label="游戏类目">{{ categoryName }}</t-descriptions-item>
          <t-descriptions-item label="合成策略">{{ strategyName }}</t-descriptions-item>
          <t-descriptions-item v-if="links.batch" label="发布批次">
            <ReplicationPublicationLink :to="links.batch">批次 {{ task.publication_batch_id }}</ReplicationPublicationLink>
          </t-descriptions-item>
          <t-descriptions-item label="来源视频" :span="2">
            <ReplicationReferenceLink :task="task" @overlay="emit('overlay', $event)" @navigate="emit('navigate')" />
          </t-descriptions-item>
          <t-descriptions-item label="关联素材">
            <ReplicationReferenceLink :task="task" material @overlay="emit('overlay', $event)" @navigate="emit('navigate')" />
          </t-descriptions-item>
          <t-descriptions-item v-if="task.uploaded_file_id" label="补传文件">文件 {{ task.uploaded_file_id }}</t-descriptions-item>
          <t-descriptions-item v-if="task.error_message" label="异常原因" :span="2">{{ task.error_message }}</t-descriptions-item>
        </ResourceDescriptions>
        <ResourceAuditStrip :items="auditItems" />
      </ResourceSection>
    </ResourceCard>
    <ResourceCard class="detail-card">
      <ResourceSection title="合成进度与成片明细">
        <template v-if="links.composeBatch" #actions>
          <ResourceNameLink as="router-link" :to="links.composeBatch" @click="emit('navigate')">查看合成批次</ResourceNameLink>
        </template>
        <ResourceStatGrid :items="stats" inset />
        <t-table class="resource-data-table resource-embedded-table" :data="rows" :columns="columns" row-key="id" size="small">
          <template #account="{ row }">{{ accountNames[row.media_account_id] || `账号 ${row.media_account_id}` }}</template>
          <template #cover="{ row }">
            <FileThumbnail v-if="row.cover_url" class="replication-cover" :id="row.id" :sha256="row.cover_version || row.cover_url" :retry-key="row.cover_url"
              :preferred-src="replicationHttpURL(row.cover_url)" :load-thumbnail="(_, options) => loadCover(row.cover_url, options)" />
            <span v-else>—</span>
          </template>
          <template #content="{ row }">
            <div class="replication-item-stack">
              <span>{{ row.title || '—' }}</span>
              <ResourceNameLink v-if="replicationHttpURL(row.video_url) || row.links.output" behavior="preview" @click="openPreview(row)">预览成片</ResourceNameLink>
            </div>
          </template>
          <template #status="{ row }">
            <div class="replication-item-stack">
              <ResourceStatusBadge v-bind="replicationItemStatus(row)" />
              <span v-if="row.error_message">{{ row.error_message }}</span>
              <span v-for="action in replicationActions(task, actor, row)" :key="action.key" :title="action.reason" >
                <t-button theme="primary" variant="text" size="small" :disabled="busy || pending || action.disabled" :aria-description="action.reason || undefined" @click="emit('action', action.key, row)">{{ action.label }}</t-button>
              </span>
            </div>
          </template>
          <template #records="{ row }">
            <div class="replication-item-stack">
              <ResourceNameLink v-if="row.links.composeTask" as="router-link" :to="row.links.composeTask" @click="emit('navigate')">合成任务 {{ row.compose_task_id }}</ResourceNameLink>
              <ResourceNameLink v-if="row.links.output" as="router-link" :to="row.links.output" @click="emit('navigate')">成片 {{ row.composite_output_id }}</ResourceNameLink>
              <ReplicationPublicationLink v-if="row.links.publication" :to="row.links.publication">发布任务 {{ row.publication_task_id }}</ReplicationPublicationLink>
              <ResourceNameLink v-if="row.links.work" as="router-link" :to="row.links.work" @click="emit('navigate')">作品 {{ row.work_id }}</ResourceNameLink>
              <span v-if="!row.links.composeTask && !row.links.output && !row.links.publication && !row.links.work">—</span>
            </div>
          </template>
          <template #op="{ row }">
            <t-button v-if="row.status === 'publish_ready' && isReplicationID(row.composite_output_id)"
              theme="primary" variant="text" size="small" :disabled="busy || pending" @click="emit('edit-item', row)">编辑</t-button>
            <span v-else>—</span>
          </template>
          <template #empty><ResourceEmptyState title="暂无成片明细" /></template>
        </t-table>
      </ResourceSection>
    </ResourceCard>
    <template v-if="footerActions.length" #footer>
      <span v-if="waitingForPublish" class="resource-footer-status" role="status">发布任务已提交</span>
      <span v-for="action in footerActions" :key="action.key" :title="action.reason">
        <ReplicationPublicationLink v-if="!action.disabled && !pending && !busy && ['edit-batch', 'process-batch'].includes(action.key)" variant="outline"
          :to="action.key === 'edit-batch' ? links.editBatch : links.batch">{{ footerLabel(action) }}</ReplicationPublicationLink>
        <t-button v-else :theme="action.key === 'cancel' ? 'danger' : action.key === primary ? 'primary' : 'default'"
          :variant="action.key === primary ? 'base' : 'outline'" :aria-description="action.reason || undefined"
          :disabled="busy || pending || action.disabled || (waitingForPublish && action.key === 'publish')" @click="emit('action', action.key)">{{ footerLabel(action) }}</t-button>
      </span>
    </template>
  </ResourceDetailPage>
  <ResourceOverlay v-if="preview" visible title="成片预览" :width="960" :footer="false" @close="closePreview">
    <t-loading :loading="previewLoading" size="small">
      <video v-if="previewURL && !previewError" :src="previewURL" controls playsinline preload="none" aria-label="复刻成片" @error="previewError = '成片暂不可播放'" />
      <ResourceEmptyState v-else-if="!previewLoading" title="成片无法预览" :description="previewError">
        <ResourceNameLink v-if="preview.links.output" as="router-link" :to="preview.links.output" @click="emit('navigate')">成片 {{ preview.composite_output_id }}</ResourceNameLink>
      </ResourceEmptyState>
    </t-loading>
  </ResourceOverlay>
</template>

<style scoped>
.replication-cover { width: 72px; height: 48px; }
.replication-item-stack { display: grid; justify-items: start; gap: 4px; overflow-wrap: anywhere; }
.replication-task-exception { margin-inline-start: 8px; }
video { display: block; width: 100%; max-height: 70vh; background: var(--wt-bg-page); }
</style>
