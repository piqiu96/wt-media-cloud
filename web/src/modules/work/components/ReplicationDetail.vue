<script setup>
import { computed, ref } from 'vue';
import { createComposeClient } from '../../../shared/api/compose.js';
import { createFilesClient } from '../../../shared/api/files.js';
import { publicObjectReadUrl } from '../../../shared/utils/objectReadUrl.js';
import { platformLabel } from '../../../shared/utils/platforms.js';
import { formatPublicationTime } from '../../publication/dateTime.js';
import FileThumbnail from '../../../shared/ui/resource/FileThumbnail.vue';
import ResourceCard from '../../../shared/ui/resource/ResourceCard.vue';
import ResourceDescriptions from '../../../shared/ui/resource/ResourceDescriptions.vue';
import ResourceDetailPage from '../../../shared/ui/resource/ResourceDetailPage.vue';
import ResourceEmptyState from '../../../shared/ui/resource/ResourceEmptyState.vue';
import ResourceNameLink from '../../../shared/ui/resource/ResourceNameLink.vue';
import ResourceOverlay from '../../../shared/ui/resource/ResourceOverlay.vue';
import ResourceSection from '../../../shared/ui/resource/ResourceSection.vue';
import ResourceStatusBadge from '../../../shared/ui/resource/ResourceStatusBadge.vue';
import FeedbackAlert from '../../../shared/ui/feedback/FeedbackAlert.vue';
import ReplicationPublicationLink from './ReplicationPublicationLink.vue';
import ReplicationProgress from './ReplicationProgress.vue';
import { replicationActions, replicationHttpURL, replicationItemStatus, replicationLinks, replicationModes } from '../replication.js';

const props = defineProps({ task: Object, actor: Object, categoryName: String, strategyName: String, accountNames: Object, busy: Boolean,
  pending: Boolean, waitingForPublish: Boolean });
const emit = defineEmits(['back', 'action', 'replay', 'overlay', 'navigate']);
const compose = createComposeClient(), files = createFilesClient();
const loadCover = (resourcePath, options) => files.readImage({ resource_path: resourcePath }, options);
const links = computed(() => replicationLinks(props.task));
const external = computed(() => replicationHttpURL(props.task.source_url));
const rows = computed(() => [...(props.task.items || [])].sort((a, b) => a.item_order - b.item_order)
  .map(item => ({ ...item, links: replicationLinks(props.task, item) })));
const publicationRows = computed(() => rows.value.filter(item => item.links.publication || item.links.work || item.status === 'publish_ready'));
const actions = computed(() => replicationActions(props.task, props.actor));
const primary = computed(() => actions.value.find(action =>
  ['start', 'publish', 'retry-material', 'degrade-to-publish'].includes(action.key))?.key);
const preview = ref(null), previewURL = ref(''), previewLoading = ref(false), previewError = ref('');
let previewSequence = 0;
const columns = [
  { colKey: 'item_order', title: '序号', width: 64 },
  { colKey: 'account', title: '配对账号', minWidth: 125 },
  { colKey: 'cover', title: '封面', width: 102 },
  { colKey: 'content', title: '标题与成片', minWidth: 194 },
  { colKey: 'status', title: '状态', minWidth: 150 },
  { colKey: 'records', title: '关联记录', minWidth: 135 },
];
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
    </template>
    <ResourceCard class="detail-card">
      <ResourceSection title="任务信息">
        <ResourceDescriptions>
          <t-descriptions-item label="任务 ID">{{ task.id }}</t-descriptions-item>
          <t-descriptions-item label="复刻模式">{{ replicationModes[task.mode] || '—' }}</t-descriptions-item>
          <t-descriptions-item label="目标平台">{{ platformLabel(task.platform) }}</t-descriptions-item>
          <t-descriptions-item label="游戏类目">{{ categoryName }}</t-descriptions-item>
          <t-descriptions-item label="合成策略">{{ strategyName }}</t-descriptions-item>
          <t-descriptions-item label="创建时间">{{ formatPublicationTime(task.created_at) }}</t-descriptions-item>
          <t-descriptions-item label="任务进度" :span="2"><ReplicationProgress :task="task" /></t-descriptions-item>
          <t-descriptions-item v-if="task.error_message && task.status !== 'material_failed'" label="异常原因" :span="2">{{ task.error_message }}</t-descriptions-item>
        </ResourceDescriptions>
      </ResourceSection>
    </ResourceCard>
    <ResourceCard class="detail-card">
      <ResourceSection title="素材准备">
        <ResourceDescriptions>
          <t-descriptions-item label="来源参考" :span="2">
            <router-link v-if="links.source" :to="links.source" @click="emit('navigate')">{{ task.reference_title || `作品 ${task.source_work_id}` }}</router-link>
            <a v-else-if="external" :href="external" target="_blank" rel="noopener noreferrer">{{ task.source_url }}</a>
            <span v-else>—</span>
          </t-descriptions-item>
          <t-descriptions-item v-if="!links.source && task.reference_title" label="参考标题" :span="2">{{ task.reference_title }}</t-descriptions-item>
          <t-descriptions-item label="关联素材">
            <router-link v-if="links.material" :to="links.material" @click="emit('navigate')">素材 {{ task.material_id }}</router-link>
            <span v-else>尚未关联</span>
          </t-descriptions-item>
          <t-descriptions-item v-if="task.uploaded_file_id" label="补传文件">文件 {{ task.uploaded_file_id }}</t-descriptions-item>
          <t-descriptions-item v-if="task.status === 'material_failed' && task.error_message" label="失败原因" :span="2">{{ task.error_message }}</t-descriptions-item>
        </ResourceDescriptions>
      </ResourceSection>
    </ResourceCard>
    <ResourceCard class="detail-card">
      <ResourceSection title="合成与内容预览">
        <template v-if="links.composeBatch" #actions>
          <router-link :to="links.composeBatch" @click="emit('navigate')">合成批次 {{ task.compose_batch_id }}</router-link>
        </template>
        <t-table class="resource-data-table" :data="rows" :columns="columns" row-key="id" size="small">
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
              <router-link v-if="row.links.composeTask" :to="row.links.composeTask" @click="emit('navigate')">合成任务 {{ row.compose_task_id }}</router-link>
              <router-link v-if="row.links.output" :to="row.links.output" @click="emit('navigate')">成片 {{ row.composite_output_id }}</router-link>
              <span v-if="!row.links.composeTask && !row.links.output">—</span>
            </div>
          </template>
          <template #empty><ResourceEmptyState title="暂无成片明细" /></template>
        </t-table>
      </ResourceSection>
    </ResourceCard>
    <ResourceCard class="detail-card">
      <ResourceSection title="发布承接">
        <template v-if="links.batch" #actions>
          <ReplicationPublicationLink :to="links.batch">发布批次 {{ task.publication_batch_id }}</ReplicationPublicationLink>
        </template>
        <div v-if="links.batch" class="replication-publication" role="list" aria-label="发布明细">
          <div v-for="row in publicationRows" :key="row.id" role="listitem">
            <span>{{ accountNames[row.media_account_id] || `账号 ${row.media_account_id}` }}</span>
            <ResourceStatusBadge v-bind="replicationItemStatus(row)" />
            <ReplicationPublicationLink v-if="row.links.publication" :to="row.links.publication">发布任务 {{ row.publication_task_id }}</ReplicationPublicationLink>
            <router-link v-if="row.links.work" :to="row.links.work" @click="emit('navigate')">作品 {{ row.work_id }}</router-link>
          </div>
        </div>
        <span v-else>尚未生成发布批次</span>
      </ResourceSection>
    </ResourceCard>
    <template v-if="actions.length" #footer>
      <span v-if="waitingForPublish" class="resource-footer-status" role="status">发布任务已提交</span>
      <span v-for="action in actions" :key="action.key" :title="action.reason">
        <ReplicationPublicationLink v-if="!action.disabled && !pending && !busy && ['edit-batch', 'process-batch'].includes(action.key)" variant="outline"
          :to="action.key === 'edit-batch' ? links.editBatch : links.batch">{{ action.label }}</ReplicationPublicationLink>
        <t-button v-else :theme="action.key === primary ? 'primary' : 'default'"
          :variant="action.key === primary ? 'base' : 'outline'" :aria-description="action.reason || undefined"
          :disabled="busy || pending || action.disabled || (waitingForPublish && action.key === 'publish')" @click="emit('action', action.key)">{{ action.label }}</t-button>
      </span>
    </template>
  </ResourceDetailPage>
  <ResourceOverlay v-if="preview" visible title="成片预览" :width="960" :footer="false" @close="closePreview">
    <t-loading :loading="previewLoading" size="small">
      <video v-if="previewURL && !previewError" :src="previewURL" controls playsinline preload="none" aria-label="复刻成片" @error="previewError = '成片暂不可播放'" />
      <ResourceEmptyState v-else-if="!previewLoading" title="成片无法预览" :description="previewError">
        <router-link v-if="preview.links.output" :to="preview.links.output" @click="emit('navigate')">成片 {{ preview.composite_output_id }}</router-link>
      </ResourceEmptyState>
    </t-loading>
  </ResourceOverlay>
</template>

<style scoped>
.replication-cover { width: 72px; height: 48px; }
.replication-item-stack { display: grid; justify-items: start; gap: 4px; overflow-wrap: anywhere; }
.replication-publication { display: grid; gap: 8px; }
.replication-publication > div { display: flex; align-items: center; flex-wrap: wrap; gap: 8px 16px; }
video { display: block; width: 100%; max-height: 70vh; background: var(--wt-bg-page); }
</style>
