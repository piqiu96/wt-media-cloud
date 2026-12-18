<script setup>
import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue'
import { Button, Checkbox, Switch } from 'tdesign-vue-next'
import { CheckIcon, CopyIcon } from 'tdesign-icons-vue-next'
import FeedbackAlert from '../feedback/FeedbackAlert.vue'
import { feedback } from '../feedback/index.js'
import {
  countNoiseEntries,
  filterLogEntries,
  formatPlainLogText,
  normalizeLogLevel,
} from './logEntries.js'

const props = defineProps({
  entries: { type: Array, default: () => [] },
  loading: { type: Boolean, default: false },
  error: { type: String, default: '' },
  emptyText: { type: String, default: '暂无日志记录' },
  showScope: { type: Boolean, default: false },
  defaultHideNoise: { type: Boolean, default: true },
  noiseLabel: { type: String, default: '隐藏进度刷屏' },
  activeScope: { type: String, default: '' },
  hintText: { type: String, default: '' },
  streaming: { type: Boolean, default: false },
  copyLabel: { type: String, default: '复制日志' },
  copySuccessMessage: { type: String, default: '日志已复制' },
  copyText: { type: Function, default: null },
  autoFocusError: { type: Boolean, default: false },
})

const levelFilter = ref('all')
const hideNoise = ref(props.defaultHideNoise)
const follow = ref(props.streaming)
const copied = ref(false)
const viewport = ref(null)
let copyTimer = null

const totalCount = computed(() => (Array.isArray(props.entries) ? props.entries.length : 0))
const noiseCount = computed(() => countNoiseEntries(props.entries))
const hasNoise = computed(() => noiseCount.value > 0)

const visibleEntries = computed(() =>
  filterLogEntries(props.entries, {
    level: levelFilter.value,
    hideNoise: hasNoise.value && hideNoise.value,
    scope: props.activeScope,
  }),
)

const countSummary = computed(() => {
  const base = `显示 ${visibleEntries.value.length} / ${totalCount.value} 条`
  if (hasNoise.value && hideNoise.value) {
    return `${base}（已折叠 ${noiseCount.value} 条进度行）`
  }
  return base
})

function scrollToBottom() {
  if (props.streaming) follow.value = true
  const pane = viewport.value
  if (pane) pane.scrollTop = pane.scrollHeight
}

function focusLatestOrError() {
  const pane = viewport.value
  if (!pane) return
  if (props.autoFocusError) {
    const errRow = pane.querySelector('.resource-log-viewer__row.is-error')
    if (errRow) {
      errRow.scrollIntoView({ block: 'center' })
      return
    }
  }
  pane.scrollTop = pane.scrollHeight
}

function onViewportScroll() {
  if (!props.streaming) return
  const pane = viewport.value
  if (pane && pane.scrollHeight - pane.clientHeight - pane.scrollTop > 12) {
    follow.value = false
  }
}

function onFollowChange(value) {
  if (value) scrollToBottom()
  else follow.value = false
}

async function copyAll() {
  const payload = typeof props.copyText === 'function'
    ? props.copyText(props.entries, visibleEntries.value)
    : formatPlainLogText(props.entries)
  if (!payload) return
  try {
    await navigator.clipboard.writeText(payload)
    copied.value = true
    clearTimeout(copyTimer)
    copyTimer = setTimeout(() => { copied.value = false }, 1500)
    feedback.toast.success(props.copySuccessMessage)
  } catch {
    feedback.toast.error('复制失败，请手动复制')
  }
}

watch(
  () => props.streaming,
  (next) => {
    if (next) follow.value = true
  },
)

watch(
  () => [visibleEntries.value.length, props.autoFocusError],
  async ([len], prev = []) => {
    const [prevLen] = prev
    if (!len) return
    await nextTick()
    if (props.streaming && follow.value) {
      scrollToBottom()
    } else if (!prevLen && props.autoFocusError) {
      focusLatestOrError()
    }
  },
  { immediate: true },
)

onBeforeUnmount(() => {
  clearTimeout(copyTimer)
})

defineExpose({ scrollToBottom, focusLatestOrError })
</script>

<template>
  <div class="resource-log-viewer">
    <div class="resource-log-viewer__toolbar">
      <div class="resource-log-viewer__group">
        <slot name="toolbar-left" />
        <div class="resource-log-viewer__segment" role="group" aria-label="日志级别筛选">
          <button
            type="button"
            class="resource-log-viewer__seg-btn"
            :class="{ 'is-active': levelFilter === 'all' }"
            @click="levelFilter = 'all'"
          >全部</button>
          <button
            type="button"
            class="resource-log-viewer__seg-btn"
            :class="{ 'is-active': levelFilter === 'warn' }"
            @click="levelFilter = 'warn'"
          >仅告警/错误</button>
        </div>
        <Checkbox v-if="hasNoise" v-model="hideNoise" class="resource-log-viewer__noise">
          {{ noiseLabel }}
        </Checkbox>
      </div>

      <div class="resource-log-viewer__group resource-log-viewer__actions">
        <label v-if="streaming" class="resource-log-viewer__follow">
          <Switch :value="follow" size="small" @change="onFollowChange" />
          <span>自动滚动</span>
        </label>
        <Button
          size="small"
          variant="outline"
          :disabled="!totalCount"
          @click="copyAll"
        >
          <template #icon>
            <CheckIcon v-if="copied" />
            <CopyIcon v-else />
          </template>
          {{ copied ? '已复制' : copyLabel }}
        </Button>
        <Button
          size="small"
          variant="outline"
          :disabled="!visibleEntries.length"
          @click="scrollToBottom"
        >回到底部</Button>
        <slot name="toolbar-right" />
      </div>
    </div>

    <div v-if="$slots.summary" class="resource-log-viewer__summary">
      <slot name="summary" />
    </div>

    <FeedbackAlert v-if="error" theme="error" :message="error" />

    <div class="resource-log-viewer__box">
      <div class="resource-log-viewer__meta">
        <span>{{ countSummary }}</span>
        <span v-if="hintText" class="resource-log-viewer__hint">{{ hintText }}</span>
      </div>

      <div
        ref="viewport"
        class="resource-log-viewer__viewport"
        tabindex="0"
        aria-label="日志内容"
        @scroll.passive="onViewportScroll"
      >
        <div v-if="loading && !totalCount" class="resource-log-viewer__empty">正在读取日志…</div>
        <div v-else-if="!visibleEntries.length" class="resource-log-viewer__empty">
          {{ totalCount ? '当前筛选条件下无日志记录' : emptyText }}
        </div>
        <div
          v-else
          v-for="(entry, index) in visibleEntries"
          :key="entry.key ?? index"
          class="resource-log-viewer__row"
          :class="`is-${normalizeLogLevel(entry.level)}`"
        >
          <span v-if="entry.ts" class="resource-log-viewer__ts">{{ entry.ts }}</span>
          <span class="resource-log-viewer__level" :class="`is-${normalizeLogLevel(entry.level)}`">
            {{ normalizeLogLevel(entry.level).toUpperCase() }}
          </span>
          <span v-if="showScope" class="resource-log-viewer__scope">
            {{ entry.scopeLabel || entry.scope || '—' }}
          </span>
          <span class="resource-log-viewer__message">{{ entry.message }}</span>
        </div>
      </div>
    </div>
  </div>
</template>

<style scoped>
.resource-log-viewer {
  display: flex;
  flex-direction: column;
  gap: 12px;
  min-width: 0;
  min-height: 0;
  flex: 1 1 auto;
  height: 100%;
}

.resource-log-viewer__toolbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px 12px;
  flex-wrap: wrap;
  flex: none;
}

.resource-log-viewer__group {
  display: flex;
  align-items: center;
  gap: 10px;
  flex-wrap: wrap;
  min-width: 0;
}

.resource-log-viewer__actions {
  margin-left: auto;
}

.resource-log-viewer__segment {
  display: inline-flex;
  align-items: center;
  padding: 2px;
  border: 1px solid var(--wt-color-border-control);
  border-radius: var(--wt-radius-sm);
  background: var(--wt-color-bg-subtle);
}

.resource-log-viewer__seg-btn {
  height: 24px;
  padding: 0 10px;
  border: 0;
  border-radius: 3px;
  background: transparent;
  color: var(--wt-text-tertiary);
  font-size: 12px;
  line-height: 24px;
  cursor: pointer;
  transition: background-color 0.15s ease, color 0.15s ease;
}

.resource-log-viewer__seg-btn.is-active {
  background: var(--wt-bg-card);
  color: var(--wt-text-primary);
  font-weight: 500;
  box-shadow: 0 1px 2px rgb(0 0 0 / 6%);
}

.resource-log-viewer__noise {
  font-size: 12px;
  color: var(--wt-text-tertiary);
}

.resource-log-viewer__follow {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-size: 12px;
  color: var(--wt-text-tertiary);
  user-select: none;
  cursor: pointer;
}

.resource-log-viewer__summary {
  flex: none;
  min-width: 0;
}

.resource-log-viewer__box {
  display: flex;
  flex-direction: column;
  flex: 1 1 auto;
  min-height: 0;
  border: 1px solid var(--wt-border);
  border-radius: var(--wt-radius-md);
  background: var(--wt-bg-card);
  overflow: hidden;
}

.resource-log-viewer__meta {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
  padding: 7px 14px;
  border-bottom: 1px solid var(--wt-color-border-subtle);
  background: var(--wt-color-bg-subtle);
  color: var(--wt-text-tertiary);
  font-size: 12px;
  line-height: 18px;
  font-variant-numeric: tabular-nums;
  flex: none;
}

.resource-log-viewer__hint {
  color: var(--wt-color-text-assist);
}

.resource-log-viewer__viewport {
  flex: 1 1 auto;
  min-height: 0;
  overflow: auto;
  overflow-anchor: none;
  font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
  font-size: 12px;
  line-height: 20px;
  font-variant-numeric: tabular-nums;
}

.resource-log-viewer__empty {
  padding: 36px 16px;
  text-align: center;
  font-family: var(--wt-font-family);
  font-size: 13px;
  color: var(--wt-text-tertiary);
}

.resource-log-viewer__row {
  display: flex;
  align-items: baseline;
  gap: 10px;
  padding: 6px 14px;
  border-bottom: 1px solid var(--wt-color-border-subtle);
  color: var(--wt-text-primary);
}

.resource-log-viewer__row:last-child {
  border-bottom: 0;
}

.resource-log-viewer__row.is-warn {
  background: var(--wt-color-alert-warning-bg);
}

.resource-log-viewer__row.is-error {
  background: var(--wt-color-alert-error-bg);
  color: var(--wt-color-danger-text);
}

.resource-log-viewer__ts {
  flex: none;
  color: var(--wt-text-tertiary);
  white-space: nowrap;
}

.resource-log-viewer__level {
  flex: none;
  min-width: 44px;
  padding: 0 5px;
  border: 1px solid var(--wt-border);
  border-radius: 3px;
  text-align: center;
  font-size: 11px;
  line-height: 17px;
  font-weight: 500;
  color: var(--wt-text-tertiary);
  background: var(--wt-color-bg-subtle);
}

.resource-log-viewer__level.is-warn {
  color: var(--wt-color-warning-text);
  border-color: var(--wt-color-warning-border);
  background: var(--wt-warning-bg);
}

.resource-log-viewer__level.is-error {
  color: var(--wt-color-danger-text);
  border-color: var(--wt-color-danger-border);
  background: var(--wt-danger-bg);
}

.resource-log-viewer__scope {
  flex: none;
  min-width: 36px;
  color: var(--wt-text-tertiary);
  white-space: nowrap;
}

.resource-log-viewer__message {
  min-width: 0;
  flex: 1 1 auto;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}
</style>
