<script setup>
import { computed, onMounted, onBeforeUnmount, ref, watch } from 'vue'
import { ArrowRightUpIcon, DeleteIcon, EditIcon } from 'tdesign-icons-vue-next'
import { onBeforeRouteLeave, onBeforeRouteUpdate } from 'vue-router'
import { createDiscoveryClient } from '../../../shared/api/discovery.js'
import { feedback } from '../../../shared/ui/feedback/index.js'
import BusinessSelect from '../../../shared/ui/fields/BusinessSelect.vue'
import ResourceEditorPage from '../../../shared/ui/resource/ResourceEditorPage.vue'
import ResourceCard from '../../../shared/ui/resource/ResourceCard.vue'
import ResourceFieldHelp from '../../../shared/ui/resource/ResourceFieldHelp.vue'
import ResourceSelectionToolbar from '../../../shared/ui/resource/ResourceSelectionToolbar.vue'
import ContentCoverPlaceholder from '../components/ContentCoverPlaceholder.vue'
import { formatDateTime } from '../../../shared/utils/datetime.js'

const props = defineProps({ user: Object, teams: Array, categories: Array })
const emit = defineEmits(['back'])
const discovery = createDiscoveryClient()
const mode = ref('keyword'),
  team = ref(),
  category = ref()
const goal = ref(''),
  editingGoal = ref(false),
  direction = ref('')
const words = ref([]),
  suggested = ref([]),
  checked = ref([]),
  input = ref('')
const editingWord = ref(''),
  renamed = ref(''),
  query = ref(''),
  keyword = ref('')
const days = ref(0),
  duration = ref(''),
  results = ref([]),
  more = ref(false),
  cursor = ref(0)
const selected = ref(new Map()),
  processed = new Map(),
  failed = ref(new Map())
const searching = ref(false),
  importing = ref(false),
  generating = ref(false),
  searched = ref(false)
const unavailableCovers = ref(new Set()),
  preview = ref(''),
  previewVisible = ref(false)
const busy = computed(() => searching.value || importing.value)
let searchVersion = 0,
  recommendationVersion = 0,
  mounted = true
const dateOptions = [
  { label: '不限', value: 0 },
  { label: '近 1 天', value: 1 },
  { label: '近 7 天', value: 7 },
  { label: '近半年', value: 182 },
]
const durationOptions = [
  { label: '不限', value: '' },
  { label: '少于 1 分钟', value: '0-1' },
  { label: '1–5 分钟', value: '1-5' },
  { label: '超过 5 分钟', value: '5-10000' },
]
const visibleSelections = computed({
  get: () =>
    results.value.filter((row) => selected.value.has(row.platform_content_id)).map((row) => row.platform_content_id),
  set: (ids) => {
    const keys = new Set(ids)
    for (const row of results.value) {
      if (keys.has(row.platform_content_id)) selected.value.set(row.platform_content_id, row)
      else selected.value.delete(row.platform_content_id)
    }
  },
})
const resultColumns = [
  { colKey: 'row-select', type: 'multiple', width: 48 },
  { colKey: 'title', title: '内容', width: 260 },
  { colKey: 'author_name', title: '作者', width: 118 },
  { colKey: 'keyword', title: '搜索词', width: 130 },
  { colKey: 'like_count', title: '点赞', width: 80 },
  { colKey: 'favorite_count', title: '收藏', width: 80 },
  { colKey: 'view_count', title: '浏览', width: 80 },
  { colKey: 'comment_count', title: '评论', width: 80 },
  { colKey: 'share_count', title: '分享', width: 80 },
  { colKey: 'published_at', title: '发布时间', width: 146 },
  { colKey: 'op', title: '操作', width: 110, fixed: 'right' },
]
const tableScroll = { x: resultColumns.reduce((sum, col) => sum + col.width, 0) }
watch(
  () => props.user,
  (user) => {
    if (user?.role !== 'admin') team.value = user?.team_id
  },
  { immediate: true },
)
watch(
  () => props.categories,
  (items) => {
    if (!category.value && items?.length)
      category.value = (items.find((item) => props.user?.category_ids?.includes(item.id)) || items[0]).id
  },
  { immediate: true },
)
function clearResults() {
  searchVersion++
  searching.value = false
  results.value = []
  more.value = false
  cursor.value = 0
  searched.value = false
}
watch(
  [team, category],
  () => {
    clearResults()
    selected.value.clear()
    failed.value.clear()
    keyword.value = ''
    suggested.value = []
    checked.value = []
  },
  { flush: 'sync' },
)
watch(mode, () => {
  clearResults()
  keyword.value = ''
  selected.value.clear()
  failed.value.clear()
})
watch(
  [mode, category, team, goal, direction, keyword, words],
  () => {
    recommendationVersion++
    generating.value = false
  },
  { deep: true, flush: 'sync' },
)
onMounted(async () => {
  try {
    const guides = await discovery.guides()
    if (mounted && !goal.value) goal.value = guides.keywords || ''
  } catch (error) {
    if (mounted) feedback.toast.error(error.message || '发现目标模板加载失败')
  }
})
onBeforeUnmount(() => {
  mounted = false
  recommendationVersion++
  searchVersion++
})
async function canLeave() {
  if (importing.value) return false
  return (
    !selected.value.size ||
    feedback.confirmWarning({
      title: '离开内容发现？',
      message: `还有 ${selected.value.size} 条已选内容尚未加入内容池。`,
      confirmText: '离开',
    })
  )
}
onBeforeRouteLeave(canLeave)
onBeforeRouteUpdate((to) => to.query.view === 'discover' || canLeave())
function hasScope() {
  if (team.value && category.value) return true
  feedback.toast.info('请先选择运营团队和类目')
  return false
}
async function recommend() {
  if (!hasScope() || generating.value) return
  const version = ++recommendationVersion
  generating.value = true
  try {
    const existing = [...new Set([...words.value, ...suggested.value])].slice(-100)
    const data = await discovery.recommendKeywords({
      platform: 'douyin',
      category_id: String(category.value),
      goal: goal.value,
      active_keyword: keyword.value,
      keywords: existing,
      refinement: direction.value,
    })
    if (version !== recommendationVersion) return
    const additions = (data?.keywords || []).filter(
      (word) => word && !words.value.includes(word) && !suggested.value.includes(word),
    )
    suggested.value = [...new Set([...suggested.value, ...additions])]
    if (!additions.length) feedback.toast.info('没有新的推荐词，可补充方向后再生成')
  } catch (error) {
    if (version === recommendationVersion) feedback.toast.error(error.message || '推荐关键词失败')
  } finally {
    if (version === recommendationVersion) generating.value = false
  }
}
function addWords(items) {
  const next = [...new Set([...words.value, ...items])]
  if (items.some((word) => Array.from(word).length > 100) || next.length > 100) {
    feedback.toast.info('最多添加 100 个搜索词，每个词最多 100 字')
    return false
  }
  words.value = next
  return true
}
function addInput(text = input.value) {
  const items = text
    .split(/[\n,，、;；]+/)
    .map((word) => word.trim())
    .filter(Boolean)
  if (!items.length) {
    feedback.toast.info('请输入搜索词')
    return
  }
  if (addWords(items)) input.value = ''
}
function pasteWords(event) {
  const text = event.clipboardData?.getData('text') || ''
  if (/[\n,，、;；]/.test(text)) {
    event.preventDefault()
    addInput(text)
  }
}
function adoptWords() {
  if (addWords(checked.value)) checked.value = []
}
function removeWord(word) {
  words.value = words.value.filter((item) => item !== word)
  if (editingWord.value === word) editingWord.value = ''
  if (keyword.value === word) {
    keyword.value = ''
    clearResults()
  }
}
function startRename(word) {
  editingWord.value = word
  renamed.value = word
}
function openCover(url) {
  preview.value = url
  previewVisible.value = true
}
function renameWord(word) {
  const next = renamed.value.trim()
  if (!next || (next !== word && words.value.includes(next))) {
    feedback.toast.info('请输入一个非空且未添加的搜索词')
    return
  }
  words.value = words.value.map((item) => (item === word ? next : item))
  editingWord.value = ''
  if (keyword.value === word && word !== next) search(true, next)
}
function directTargets() {
  const targets = [...new Set(query.value.split(/[\s,，、;；]+/).filter(Boolean))]
  if (
    !targets.length ||
    targets.length > 100 ||
    targets.some(
      (value) =>
        !/^\d+$/.test(value) &&
        !/^https?:\/\/(?:(?:www\.)?douyin\.com\/video\/\d+(?:[/?#].*)?|v\.douyin\.com\/[^\s]+)$/i.test(value),
    )
  ) {
    feedback.toast.info('请输入 1 至 100 个抖音作品 ID、作品链接或分享短链接')
    return []
  }
  return targets
}
async function search(reset, word = keyword.value) {
  if (importing.value || !hasScope() || (!reset && (searching.value || !more.value))) return
  const direct = mode.value === 'id',
    targets = direct ? directTargets() : []
  if (direct ? !targets.length : !word) return
  if (reset) {
    clearResults()
    keyword.value = direct ? '' : word
  }
  const version = ++searchVersion,
    offset = reset ? 0 : cursor.value
  searching.value = true
  try {
    const data = await discovery.search(
      direct
        ? { platform: 'douyin', query: targets.join('\n') }
        : {
            platform: 'douyin',
            keyword: word,
            limit: 30,
            offset,
            publish_days: days.value,
            duration_band: duration.value,
          },
    )
    if (version !== searchVersion) return
    const combined = new Map(results.value.map((row) => [row.platform_content_id, row]))
    for (const item of data?.items || []) {
      const id = item.platform_content_id
      if (id && !processed.get(team.value)?.has(id)) combined.set(id, item)
    }
    results.value = [...combined.values()]
    cursor.value = Number(data?.next_offset || 0)
    more.value = !direct && Boolean(data?.has_more) && cursor.value > offset
    searched.value = true
  } catch (error) {
    if (version === searchVersion) feedback.toast.error(error.message || '搜索失败，请重试')
  } finally {
    if (version === searchVersion) searching.value = false
  }
}
async function importRows(items) {
  if (busy.value || !items.length || !hasScope()) return
  importing.value = true
  const done = processed.get(team.value) || new Set()
  processed.set(team.value, done)
  let added = 0,
    duplicates = 0,
    failures = 0
  try {
    for (let start = 0; start < items.length; start += 100) {
      const batch = items.slice(start, start + 100)
      const data = await discovery.importResults({
        platform: 'douyin',
        team_id: Number(team.value),
        category_id: category.value,
        source_type: 'search',
        items: batch,
      })
      const receipts = new Map((data?.items || []).map((receipt) => [receipt.platform_content_id, receipt]))
      for (const item of batch) {
        const id = item.platform_content_id,
          receipt = receipts.get(id)
        if (receipt?.status === 'imported' || receipt?.status === 'duplicate') {
          if (receipt.status === 'imported') added++
          else duplicates++
          done.add(id)
          selected.value.delete(id)
          failed.value.delete(id)
        } else {
          failures++
          selected.value.set(id, item)
          failed.value.set(id, receipt?.message || '未收到成功回执')
        }
      }
      results.value = results.value.filter((row) => !done.has(row.platform_content_id))
    }
    const summary = `已加入 ${added} 条，已存在 ${duplicates} 条`
    if (failures) feedback.toast.info(`${summary}，${failures} 条失败，可重试`)
    else feedback.toast.success(summary)
  } catch (error) {
    const reason = error.message || '入池失败，请重试'
    for (const item of items) {
      if (!done.has(item.platform_content_id)) {
        selected.value.set(item.platform_content_id, item)
        failed.value.set(item.platform_content_id, reason)
      }
    }
    feedback.toast.error(reason)
  } finally {
    importing.value = false
  }
}
</script>
<template>
  <ResourceEditorPage
    title="发现内容"
    back-label="返回内容池"
    :busy="importing"
    class="wt-resource-page discover-page"
    @back="emit('back')"
  >
    <ResourceCard
      ><h3><span>01</span>发现范围</h3>
      <div class="scope-grid">
        <div class="field">
          <strong>发现方式</strong
          ><t-radio-group v-model="mode" :disabled="busy"
            ><t-radio value="keyword">关键词发现</t-radio><t-radio value="id">ID / 链接发现</t-radio></t-radio-group
          >
        </div>
        <div class="field">
          <strong><em>*</em> 运营团队</strong
          ><BusinessSelect
            v-model="team"
            aria-label="运营团队"
            kind="team"
            :disabled="user?.role !== 'admin' || busy"
            :options="teams.map((item) => ({ label: item.name, value: item.id }))"
          />
        </div>
        <div class="field">
          <strong><em>*</em> 类目</strong
          ><BusinessSelect
            v-model="category"
            aria-label="类目"
            :disabled="busy"
            :options="categories.map((item) => ({ label: item.name, value: item.id }))"
          />
        </div>
        <div class="field">
          <strong><em>*</em> 平台</strong><t-input value="抖音" aria-label="平台" disabled />
        </div>
      </div>
    </ResourceCard>
    <ResourceCard v-if="mode === 'keyword'"
      ><h3><span>02</span>发现目标与关键词</h3>
      <div class="goal">
        <div class="actions">
          <strong>发现目标</strong
          ><ResourceFieldHelp label="发现目标" content="写明主题、风格和排除项。推荐会带入当前类目和搜索词。" /><t-button
            variant="text"
            theme="primary"
            size="small"
            :aria-expanded="editingGoal"
            @click="editingGoal = !editingGoal"
            >{{ editingGoal ? '完成' : '编辑' }}</t-button
          >
        </div>
        <label v-if="editingGoal"
          ><span class="sr-only">发现目标</span
          ><t-textarea v-model="goal" :maxlength="2000" :autosize="{ minRows: 3, maxRows: 8 }"
        /></label>
        <p v-else>{{ goal }}</p>
      </div>
      <div class="terms-grid">
        <section>
          <h4>AI 推荐词</h4>
          <div class="input-line">
            <label class="input-label"
              ><span class="sr-only">补充推荐方向</span
              ><t-input v-model="direction" placeholder="补充推荐方向（选填）" :maxlength="500" @enter="recommend" /></label
            ><t-button :loading="generating" @click="recommend">生成</t-button>
          </div>
          <t-checkbox-group v-model="checked" class="chips"
            ><t-checkbox v-for="word in suggested" :key="word" :value="word" :disabled="words.includes(word)">{{
              word
            }}</t-checkbox></t-checkbox-group
          >
          <t-button variant="outline" :disabled="!checked.length || importing" @click="adoptWords">加入搜索词</t-button>
        </section>
        <section>
          <h4><em>*</em> 搜索词</h4>
          <div class="input-line" @paste="pasteWords">
            <label class="input-label"
              ><span class="sr-only">手动添加搜索词</span
              ><t-input v-model="input" placeholder="输入或粘贴搜索词，按回车添加" @enter="addInput()" /></label
            ><t-button variant="outline" @click="addInput()">添加</t-button>
          </div>
          <div class="chips">
            <div v-for="word in words" :key="word" class="chip" :class="{ active: keyword === word }">
              <template v-if="editingWord === word"
                ><label class="input-label"
                  ><span class="sr-only">修改搜索词</span
                  ><t-input
                    v-model="renamed"
                    size="small"
                    :maxlength="100"
                    @enter="renameWord(word)"
                    @keydown.esc="editingWord = ''" /></label
                ><button @click="renameWord(word)">保存</button><button @click="editingWord = ''">取消</button></template
              >
              <template v-else>
                <button class="word" :aria-pressed="keyword === word" :disabled="importing" @click="search(true, word)">{{ word }}</button>
                <button class="chip-action" :aria-label="`编辑 ${word}`" title="编辑搜索词" :disabled="importing" @click="startRename(word)">
                  <EditIcon aria-hidden="true" />
                </button>
                <button class="chip-action" :aria-label="`删除 ${word}`" title="删除搜索词" :disabled="importing" @click="removeWord(word)">
                  <DeleteIcon aria-hidden="true" />
                </button>
              </template>
            </div>
          </div>
        </section>
      </div>
    </ResourceCard>
    <ResourceCard v-else
      ><h3><span>02</span>按作品查找</h3>
      <div class="field">
        <strong><em>*</em> 作品 ID 或链接</strong
        ><t-textarea
          v-model="query"
          aria-label="作品 ID 或链接"
          :rows="3"
          placeholder="每行一个作品 ID 或链接，支持批量粘贴"
        />
        <div><t-button :loading="searching" :disabled="importing" @click="search(true)">搜索</t-button></div>
      </div></ResourceCard
    >
    <ResourceCard
      ><div class="results-head">
        <h3><span>03</span>搜索结果</h3>
        <div v-if="mode === 'keyword'" class="filters">
          <label
            >发布时间<t-select
              v-model="days"
              aria-label="发布时间"
              :options="dateOptions"
              :disabled="importing"
              @change="keyword && search(true)" /></label
          ><label
            >视频时长<t-select
              v-model="duration"
              aria-label="视频时长"
              :options="durationOptions"
              :disabled="importing"
              @change="keyword && search(true)"
          /></label>
        </div>
      </div>
      <p v-if="searched" class="result-count">{{ keyword || 'ID / 链接' }} · 当前 {{ results.length }} 条</p>
      <ResourceSelectionToolbar :count="selected.size" unit="条" @clear="!importing && selected.clear()"
        ><t-button size="small" :disabled="busy" @click="importRows([...selected.values()])"
          >加入内容池</t-button
        ></ResourceSelectionToolbar
      >
      <div class="table-wrap">
        <t-table
          v-model:selected-row-keys="visibleSelections"
          row-key="platform_content_id"
          class="resource-data-table"
          :loading="searching"
          :scroll="tableScroll"
          :columns="resultColumns"
          :data="results"
          :empty="searched ? '暂无可加入的结果' : '请先搜索内容'"
          size="small"
          hover
        >
          <template #title="{ row }"
            ><div class="video">
              <button
                v-if="row.cover_url && !unavailableCovers.has(row.cover_url)"
                class="cover"
                aria-label="查看封面"
                @click="openCover(row.cover_url)"
              >
                <img
                  :src="row.cover_url"
                  alt=""
                  loading="lazy"
                  referrerpolicy="no-referrer"
                  @error="unavailableCovers.add(row.cover_url)"
                /></button
              ><ContentCoverPlaceholder v-else />
              <div>
                <a v-if="row.source_url" class="result-link" :href="row.source_url" target="_blank" rel="noopener noreferrer" :title="row.title || row.platform_content_id">
                  <span>{{ row.title || row.platform_content_id }}</span><ArrowRightUpIcon aria-hidden="true" />
                </a>
                <span v-else>{{ row.title || row.platform_content_id }}</span>
                <small>{{ row.platform_content_id }}</small>
              </div>
            </div></template
          >
          <template #author_name="{ row }">
            <a v-if="row.author_home_url" class="result-link" :href="row.author_home_url" target="_blank" rel="noopener noreferrer" :title="row.author_name || '作者主页'">
              <span>{{ row.author_name || '作者主页' }}</span><ArrowRightUpIcon aria-hidden="true" />
            </a>
            <span v-else>{{ row.author_name || '—' }}</span>
          </template>
          <template #keyword>{{ keyword || '—' }}</template><template #published_at="{ row }">{{
            formatDateTime(row.published_at)
          }}</template>
          <template #op="{ row }"
            ><t-button
              variant="text"
              size="small"
              theme="primary"
              :disabled="busy"
              :title="failed.get(row.platform_content_id)"
              @click="importRows([row])"
              >{{ failed.has(row.platform_content_id) ? '重试入池' : '加入内容池' }}</t-button
            ></template
          >
        </t-table>
      </div>
      <div v-if="more" class="load-more">
        <t-button variant="outline" :loading="searching" :disabled="importing" @click="search(false)">加载更多</t-button>
      </div>
    </ResourceCard>
    <t-image-viewer v-if="preview" v-model:visible="previewVisible" :images="[preview]" image-referrerpolicy="no-referrer" />
  </ResourceEditorPage>
</template>
<style scoped>
.discover-page :deep(.resource-editor-page__body) {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--wt-space-block, 16px);
}

.sr-only {
  position: absolute;
  width: 1px;
  height: 1px;
  padding: 0;
  margin: -1px;
  overflow: hidden;
  clip-path: inset(50%);
  white-space: nowrap;
  border: 0;
}
.input-label {
  min-width: 0;
  flex: 1;
}
.discover-page h3,
.discover-page h4,
.discover-page p {
  margin: 0;
}
.discover-page h3 {
  display: flex;
  align-items: center;
  gap: 10px;
  font-size: 16px;
  font-weight: 500;
  margin-bottom: 20px;
}
.discover-page h3 span {
  padding: 2px 5px;
  border-radius: 4px;
  background: var(--wt-info-bg);
  color: var(--wt-primary);
  font-size: 12px;
}
.discover-page h4,
.field strong,
.actions strong {
  font-size: 14px;
  font-weight: 500;
}
.discover-page em {
  font-style: normal;
  color: var(--wt-danger);
}
.scope-grid {
  display: grid;
  grid-template-columns: 1.4fr repeat(3, minmax(0, 1fr));
  gap: 16px;
}
.field {
  display: grid;
  align-content: start;
  gap: 8px;
}
.actions,
.input-line,
.filters,
.results-head,
.filters label,
.video,
.chip {
  display: flex;
  align-items: center;
  gap: 8px;
}
.goal p {
  white-space: pre-line;
  overflow-wrap: anywhere;
  color: var(--wt-text-secondary);
  margin-top: 6px;
}
.goal {
  margin-bottom: 20px;
}
.terms-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 20px;
}
.terms-grid section {
  padding: 16px;
  border: 1px solid var(--wt-border);
  border-radius: 6px;
  min-width: 0;
}
.input-line {
  margin-top: 12px;
}
.input-line :deep(.t-input__wrap) {
  min-width: 0;
}
.chips {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
  margin: 12px 0;
}
.chips :deep(.t-checkbox) {
  max-width: 100%;
  overflow-wrap: anywhere;
}
.chip {
  border: 1px solid var(--wt-border);
  border-radius: 4px;
  gap: 4px;
  padding: 2px 5px;
  max-width: 100%;
}
.chip.active {
  border-color: var(--wt-primary);
  background: var(--wt-info-bg);
}
.chip button {
  background: transparent;
  border: 0;
  cursor: pointer;
  color: var(--wt-text-secondary);
  font-size: 12px;
  padding: 3px;
}
.chip .word {
  font-size: 14px;
  color: var(--wt-text-primary);
  overflow-wrap: anywhere;
}
.chip .chip-action {
  display: inline-grid;
  flex: none;
  place-items: center;
  width: 24px;
  height: 24px;
  border-radius: 3px;
  font-size: 14px;
}
.chip-action:hover:enabled,
.chip-action:focus-visible {
  color: var(--wt-primary);
  background: var(--wt-info-bg);
}
.chip.active .word {
  color: var(--wt-primary);
}
.results-head {
  justify-content: space-between;
  flex-wrap: wrap;
  margin-bottom: 12px;
}
.results-head h3 {
  margin: 0;
}
.filters {
  flex-wrap: wrap;
}
.filters :deep(.t-select__wrap) {
  width: 112px;
}
.result-count,
.video small {
  color: var(--wt-text-tertiary);
  font-size: 12px;
}
.discover-page .result-count {
  overflow-wrap: anywhere;
  margin-bottom: 12px;
}
.table-wrap {
  isolation: isolate;
  min-width: 0;
  max-width: 100%;
  overflow: auto;
}
.video {
  min-width: 0;
}
.video > div {
  min-width: 0;
}
.result-link > span,
.video span,
.video small {
  display: block;
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
}
.result-link {
  display: inline-flex;
  align-items: center;
  gap: 3px;
  max-width: 100%;
  vertical-align: middle;
  color: var(--wt-primary);
  text-decoration: none;
}
.result-link :deep(svg) {
  flex: none;
  font-size: 13px;
}
.cover {
  width: 40px;
  height: 48px;
  flex: none;
  padding: 0;
  border: 0;
  background: transparent;
  cursor: zoom-in;
}
.cover img {
  width: 100%;
  height: 100%;
  object-fit: cover;
  border-radius: 4px;
}
.load-more {
  text-align: center;
  margin-top: 12px;
}
@media (max-width: 1000px) {
  .scope-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}
@media (max-width: 700px) {
  .terms-grid,
  .scope-grid {
    grid-template-columns: minmax(0, 1fr);
  }
  .filters label {
    flex-wrap: wrap;
  }
}
</style>
