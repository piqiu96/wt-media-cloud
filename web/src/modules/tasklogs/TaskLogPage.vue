<script setup>
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { Select, Tooltip } from 'tdesign-vue-next'
import ResourceLogViewer from '../../shared/ui/resource/ResourceLogViewer.vue'
import ResourceStatusBadge from '../../shared/ui/resource/ResourceStatusBadge.vue'
import { formatDurationMs } from '../../shared/utils/units.js'
import { createComposeClient } from '../../shared/api/compose.js'
import { taskStatus } from '../compose/batchActions.js'
import {
  COMPOSE_STAGE_LABELS,
  buildComposeStagePills,
  formatComposeDiagnosticJson,
  formatComposeLogEntry,
} from './composeLogAdapter.js'

const props = defineProps({
  kind: { type: String, default: '' },
  taskId: { type: [String, Number], default: '' },
})

const route = (() => {
  try {
    return useRoute()
  } catch {
    return null
  }
})()

const resolvedKind = computed(() => String(props.kind || route?.params?.kind || '').trim().toLowerCase())
const resolvedTaskId = computed(() => String(props.taskId || route?.params?.id || '').trim())

const composeClient = createComposeClient()
const loading = ref(true)
const error = ref('')
const task = ref(null)
const attempts = ref([])
const selectedAttemptNo = ref(null)
const activeScope = ref('')

let timer = null
let disposed = false
let seq = 0

const statusTones = {
  pending: 'warning',
  running: 'info',
  success: 'success',
  failed: 'danger',
  cancelled: 'neutral',
}

const currentAttempt = computed(() =>
  attempts.value.find((item) => item.attempt === selectedAttemptNo.value) || attempts.value[0] || null,
)

const isRunning = computed(() =>
  resolvedKind.value === 'compose' && (task.value?.status === 'pending' || task.value?.status === 'running'),
)

const taskTitle = computed(() => {
  if (resolvedKind.value === 'compose') {
    const name = task.value?.display_name?.trim()
    return name || (resolvedTaskId.value ? `合成任务 ${resolvedTaskId.value}` : '合成日志')
  }
  return resolvedTaskId.value ? `任务 ${resolvedTaskId.value}` : '任务日志'
})

const headingLabel = computed(() => {
  if (resolvedKind.value === 'compose') {
    return resolvedTaskId.value ? `合成日志 · 任务 ${resolvedTaskId.value}` : '合成日志'
  }
  return '任务日志'
})

const totalDuration = computed(() => {
  const row = task.value
  if (row?.started_at && row?.finished_at) {
    const ms = Date.parse(row.finished_at) - Date.parse(row.started_at)
    if (ms > 0) return formatDurationMs(ms)
  }
  return ''
})

const attemptOptions = computed(() =>
  attempts.value.map((item) => ({
    value: item.attempt,
    label: `第 ${item.attempt} 次执行`,
  })),
)

const stagePills = computed(() =>
  resolvedKind.value === 'compose' ? buildComposeStagePills(currentAttempt.value) : [],
)

const logEntries = computed(() => {
  if (resolvedKind.value !== 'compose') return []
  return (currentAttempt.value?.logs_json || []).map(formatComposeLogEntry)
})

const hintText = computed(() => {
  if (resolvedKind.value !== 'compose') return ''
  if (activeScope.value) {
    return `筛选阶段：${COMPOSE_STAGE_LABELS[activeScope.value] || activeScope.value}（再点取消）`
  }
  if (stagePills.value.length) return '悬停阶段看指标 · 点击按阶段筛选'
  return ''
})

function toggleStage(scope) {
  if (!scope) return
  activeScope.value = activeScope.value === scope ? '' : scope
}

function diagnosticPayload() {
  return formatComposeDiagnosticJson(resolvedTaskId.value, currentAttempt.value)
}

function schedulePoll() {
  clearTimeout(timer)
  if (!disposed && isRunning.value) {
    timer = setTimeout(() => { void load({ quiet: true }) }, 2500)
  }
}

async function load({ quiet = false } = {}) {
  const kind = resolvedKind.value
  const id = resolvedTaskId.value
  const version = ++seq
  if (!kind || !/^[1-9][0-9]*$/.test(id)) {
    loading.value = false
    error.value = '无效的任务日志地址'
    return
  }
  if (kind !== 'compose') {
    loading.value = false
    error.value = `暂不支持的任务日志类型：${kind}`
    return
  }
  if (!quiet) {
    loading.value = true
    error.value = ''
  }
  try {
    const [nextTask, nextAttempts] = await Promise.all([
      composeClient.getComposeTask(Number(id)),
      composeClient.listComposeTaskAttempts(Number(id)),
    ])
    if (disposed || version !== seq) return
    task.value = nextTask
    const sorted = (Array.isArray(nextAttempts) ? nextAttempts : []).sort((a, b) => b.attempt - a.attempt)
    attempts.value = sorted
    if (!sorted.some((item) => item.attempt === selectedAttemptNo.value)) {
      selectedAttemptNo.value = sorted[0]?.attempt ?? null
    }
    error.value = ''
    if (typeof document !== 'undefined') {
      document.title = headingLabel.value
    }
  } catch (cause) {
    if (disposed || version !== seq) return
    error.value = cause?.message || '读取任务日志失败'
  } finally {
    if (!disposed && version === seq) {
      loading.value = false
      schedulePoll()
    }
  }
}

watch([resolvedKind, resolvedTaskId], () => {
  clearTimeout(timer)
  selectedAttemptNo.value = null
  activeScope.value = ''
  task.value = null
  attempts.value = []
  void load()
}, { immediate: true })

onMounted(() => {
  if (typeof document !== 'undefined') document.title = headingLabel.value
})

onBeforeUnmount(() => {
  disposed = true
  clearTimeout(timer)
})
</script>

<template>
  <main class="task-log-page">
    <header class="task-log-page__header">
      <div class="task-log-page__heading">
        <strong class="task-log-page__title">{{ headingLabel }}</strong>
        <span v-if="task?.display_name" class="task-log-page__subtitle" :title="taskTitle">{{ taskTitle }}</span>
      </div>
      <div v-if="task" class="task-log-page__status">
        <ResourceStatusBadge :tone="statusTones[task.status] || 'neutral'" :label="taskStatus(task)" />
        <span v-if="totalDuration" class="task-log-page__duration">耗时 {{ totalDuration }}</span>
      </div>
    </header>

    <section class="task-log-page__body">
      <ResourceLogViewer
        :entries="logEntries"
        :loading="loading"
        :error="error"
        empty-text="暂无结构化日志"
        show-scope
        default-hide-noise
        :active-scope="activeScope"
        :hint-text="hintText"
        :streaming="isRunning"
        :auto-focus-error="task?.status === 'failed'"
        copy-label="复制诊断信息"
        copy-success-message="诊断信息已复制"
        :copy-text="diagnosticPayload"
      >
        <template v-if="attemptOptions.length" #toolbar-left>
          <Select
            class="task-log-page__attempt"
            size="small"
            :value="currentAttempt?.attempt"
            :options="attemptOptions"
            aria-label="选择执行次数"
            @change="value => { selectedAttemptNo = value; activeScope = '' }"
          />
        </template>

        <template v-if="stagePills.length" #summary>
          <div class="task-log-page__stages" role="group" aria-label="阶段耗时">
            <Tooltip
              v-for="pill in stagePills"
              :key="pill.key"
              placement="bottom"
              :content="pill.tooltip || `${pill.label} ${pill.durationText}`"
            >
              <button
                type="button"
                class="task-log-page__stage-pill"
                :class="{
                  'is-active': activeScope === pill.scope,
                  'is-error': pill.state === 'error',
                }"
                @click="toggleStage(pill.scope)"
              >
                <span class="task-log-page__stage-dot" />
                <span>{{ pill.label }}</span>
                <span class="task-log-page__stage-dur">{{ pill.durationText }}</span>
              </button>
            </Tooltip>
          </div>
        </template>
      </ResourceLogViewer>
    </section>
  </main>
</template>

<style scoped>
.task-log-page {
  height: 100vh;
  height: 100dvh;
  display: flex;
  flex-direction: column;
  background: var(--wt-bg-page);
  color: var(--wt-text-primary);
  min-width: 0;
}

.task-log-page__header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px 16px;
  flex-wrap: wrap;
  padding: 12px 20px;
  border-bottom: 1px solid var(--wt-border);
  background: var(--wt-bg-card);
  flex: none;
}

.task-log-page__heading {
  display: flex;
  align-items: baseline;
  gap: 10px;
  min-width: 0;
  flex: 1 1 280px;
}

.task-log-page__title {
  font-size: 15px;
  font-weight: 600;
  color: var(--wt-text-primary);
  white-space: nowrap;
}

.task-log-page__subtitle {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: 13px;
  color: var(--wt-text-tertiary);
}

.task-log-page__status {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  flex: none;
}

.task-log-page__duration {
  font-size: 12px;
  color: var(--wt-text-tertiary);
  font-variant-numeric: tabular-nums;
}

.task-log-page__body {
  flex: 1 1 auto;
  min-height: 0;
  padding: 16px 20px;
  display: flex;
  flex-direction: column;
}

.task-log-page__attempt {
  width: 148px;
}

.task-log-page__stages {
  display: flex;
  align-items: center;
  gap: 8px;
  overflow-x: auto;
  padding-bottom: 2px;
  white-space: nowrap;
}

.task-log-page__stage-pill {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 4px 10px;
  border: 1px solid var(--wt-border);
  border-radius: 999px;
  background: var(--wt-bg-card);
  color: var(--wt-text-primary);
  font-size: 12px;
  line-height: 18px;
  cursor: pointer;
  flex: none;
  transition: border-color 0.15s ease, background-color 0.15s ease;
}

.task-log-page__stage-pill:hover {
  border-color: var(--wt-color-primary-border);
  background: var(--wt-color-bg-preview-action);
}

.task-log-page__stage-pill.is-active {
  border-color: var(--wt-primary);
  background: var(--wt-color-primary-light);
  color: var(--wt-primary);
}

.task-log-page__stage-pill.is-error {
  border-color: var(--wt-color-danger-border);
  color: var(--wt-color-danger-text);
}

.task-log-page__stage-dot {
  width: 6px;
  height: 6px;
  border-radius: 50%;
  background: var(--wt-success);
  flex: none;
}

.task-log-page__stage-pill.is-error .task-log-page__stage-dot {
  background: var(--wt-danger);
}

.task-log-page__stage-dur {
  color: var(--wt-text-tertiary);
  font-variant-numeric: tabular-nums;
}

.task-log-page__stage-pill.is-active .task-log-page__stage-dur {
  color: var(--wt-primary);
}
</style>
