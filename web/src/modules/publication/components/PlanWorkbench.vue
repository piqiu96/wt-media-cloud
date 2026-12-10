<script setup>
// Structure adapted from PlanBasicForm, PlanGoalScope and plan/app.js; all data use the formal clients.
import { computed, nextTick, ref, watch } from "vue";
import { platformLabel } from '../../../shared/utils/platforms.js';
import { usePublicationPlatforms } from '../usePublicationPlatforms.js';
import ResourceCard from "../../../shared/ui/resource/ResourceCard.vue";
import ResourceSection from "../../../shared/ui/resource/ResourceSection.vue";
import ResourceDateRange from "../../../shared/ui/resource/ResourceDateRange.vue";
import ResourceDateTime from "../../../shared/ui/resource/ResourceDateTime.vue";
import ResourceNotice from "../../../shared/ui/resource/ResourceNotice.vue";
import ResourceRowActions from "../../../shared/ui/resource/ResourceRowActions.vue";
import PlanResourceInventory from "./PlanResourceInventory.vue";
import { feedback } from "../../../shared/ui/feedback/index.js";
import { splitBatch, mergeBatch, reorder, clone } from "../planPreparation.js";
const props = defineProps({
  form: Object,
  categories: Array,
  disabled: Boolean,
  progressive: Boolean,
  members: { type: Array, default: () => [] },
  canAssign: Boolean,
  ownerId: [String, Number],
  batchFacts: { type: Object, default: () => ({}) },
  suggestion: { type: Array, default: null },
  recommending: Boolean,
  recommendationError: String,
});
const emit = defineEmits(["recommend", "discard", "adopt"]);
const platforms = usePublicationPlatforms();
const publicationPlatformName = code => platformLabel(code, platforms.ruleFor(code)?.name || '未知平台');
const selectedPlatforms = ref([...new Set(props.form.goals.map(g => g.platform))]);
if (!selectedPlatforms.value.length) selectedPlatforms.value = ['baidu'];
const platformOptions = computed(() => {
  const enabled = platforms.options.value.map(option => ({ ...option, label: publicationPlatformName(option.value) }));
  const selectedUnavailable = selectedPlatforms.value.filter(code => !enabled.some(option => option.value === code));
  return [...enabled, ...selectedUnavailable.map(value => ({ value, label: publicationPlatformName(value), disabled: true }))];
});
watch(() => props.form, value => {
  const names = [...new Set(value.goals.map(g => g.platform))];
  selectedPlatforms.value = names.length ? names : ['baidu'];
});
const error = ref(""),
  confirming = ref(false);
const fixed = computed(() => props.disabled || confirming.value);
const categoryName = (id) =>
  props.categories.find((c) => String(c.id) === id)?.name || "类目 ID：" + id;
const selected = computed(() => [...new Set(props.form.goals.map((g) => g.category_id))]);
const goalColumns = computed(() => selected.value.map(category_id => ({ category_id })));
const platformGoals = platform => props.form.goals.filter(g => g.platform === platform);
const goal = (platform, category) => props.form.goals.find(g => g.platform === platform && g.category_id === category);
const platformTotal = platform => platformGoals(platform).reduce((n,g) => n + g.target_count,0);
const categoryTotal = category => props.form.goals.filter(g => g.category_id === category).reduce((n,g) => n + g.target_count,0);
async function platformScope(values) {
  if (props.progressive) return;
  if (!values.length) { error.value = '请至少保留一个发布平台'; return; }
  const removed = props.form.batches.filter(b => !values.includes(b.platform));
  if (removed.some(immutable)) { error.value = '已固定批次的平台范围不可移除'; return; }
  await mutate(() => {
    const categories = [...selected.value];
    props.form.goals = props.form.goals.filter(g => values.includes(g.platform));
    for (const platform of values) for (const category_id of categories)
      if (!goal(platform,category_id)) props.form.goals.push({ platform, category_id, target_count:1 });
    props.form.batches = props.form.batches.filter(b => values.includes(b.platform));
    reorder(props.form);
    selectedPlatforms.value = values;
  }, removed, removed.length ? { title:'调整发布平台？', message:'移除平台会清除对应的目标和批次。', confirmText:'确认调整' } : null);
}
const total = computed(() =>
  props.form.goals.reduce((n, g) => n + g.target_count, 0),
);
const inventoryGoals = computed(() => {
  if (props.form.goals.length) return props.form.goals;
  const platforms = selectedPlatforms.value.length
    ? selectedPlatforms.value
    : publicationPlatforms.options.value.map((opt) => opt.value);
  const cats = (props.categories || []).map((c) => String(c.value ?? c.id)).filter(Boolean);
  const auto = [];
  for (const platform of platforms) {
    for (const category_id of cats) auto.push({ platform, category_id, target_count: 0 });
  }
  return auto;
});
const allocated = (g) =>
  props.form.batches
    .filter((b) => b.platform === g.platform)
    .reduce(
      (n, b) =>
        n +
        (b.targets.find((t) => t.category_id === g.category_id)?.target_count ||
          0),
      0,
    );
const balanced = computed(
  () =>
    props.form.goals.length &&
    (props.progressive || props.form.goals.every((g) => allocated(g) === g.target_count)) &&
    props.form.batches.every((b) => b.targets.length),
);
const sum = (b) => b.targets.reduce((n, t) => n + t.target_count, 0);
const fact = (b) => props.batchFacts[b.batch_id] || {};
const immutable = (b) => !!fact(b).fixed;
const hasFixedFrom = (i) => props.form.batches.slice(i).some(immutable);
async function mutate(fn, rows = [], confirmation = null) {
  if (fixed.value) return;
  const original = JSON.stringify(props.form);
  confirming.value = true;
  error.value = "";
  try {
    if (confirmation || rows.some((b) => fact(b).configured)) {
      const accepted = await feedback.confirmWarning(
        confirmation || {
          title: "调整已配置批次？",
          message:
            "保存后请重新核对受影响的批次。",
          confirmText: "确认调整",
        },
      );
      if (!accepted) return;
    }
    if (original !== JSON.stringify(props.form))
      throw Error("配置已变化，请检查后重新操作");
    fn();
  } catch (e) {
    error.value = e.message;
  } finally {
    confirming.value = false;
  }
}
async function scope(values) {
  if (props.progressive) return;
  const removed = props.form.goals.filter(
    (g) => !values.includes(g.category_id),
  );
  const impacted = props.form.batches.filter((b) =>
    b.targets.some((t) => removed.some((g) => g.category_id === t.category_id)),
  );
  if (impacted.some(immutable)) {
    error.value = "已终止批次的目标范围不可移除";
    return;
  }
  mutate(
    () => {
      props.form.goals = props.form.goals.filter((g) =>
        values.includes(g.category_id),
      );
      for (const platform of selectedPlatforms.value) for (const id of values)
        if (!props.form.goals.some((g) => g.category_id === id && g.platform === platform))
          props.form.goals.push({
            platform,
            category_id: id,
            target_count: 1,
          });
      for (const b of props.form.batches)
        b.targets = b.targets.filter((t) => values.includes(t.category_id));
    },
    impacted,
    impacted.length
      ? {
          title: "移除目标范围？",
          message:
            "移除类目会清除对应的目标和批次分配。",
          confirmText: "确认移除",
        }
      : null,
  );
}
function distribute() {
  if (hasFixedFrom(0)) {
    error.value = "存在已终止固定批次，不能整体重新生成";
    return;
  }
  mutate(() => {
    props.form.batches = selectedPlatforms.value.map((platform,index) => ({
        row_key: crypto.randomUUID(),
        name: "批次 " + String(index+1).padStart(2,'0'),
        platform,
        group_order: 1,
        batch_order: 1,
        targets: clone(
          platformGoals(platform).map(({ category_id, target_count }) => ({
            category_id,
            target_count,
          })),
        ),
      }));
    reorder(props.form);
  }, props.form.batches);
}
function add() {
  if (fixed.value) return;
  props.form.batches.push({
    row_key: crypto.randomUUID(),
    name: "批次 " + String(props.form.batches.length + 1).padStart(2, "0"),
    platform: selectedPlatforms.value[0],
    targets: [],
  });
  reorder(props.form);
}
function cell(b, id) {
  return b.targets.find((t) => t.category_id === id)?.target_count || 0;
}
function setCell(b, id, value) {
  if (immutable(b)) return;
  mutate(() => {
    b.targets = b.targets.filter((t) => t.category_id !== id);
    if (value > 0) b.targets.push({ category_id: id, target_count: value });
  }, [b]);
}
async function batchPlatform(b, value) {
  if (fixed.value || immutable(b) || b.platform === value || !selectedPlatforms.value.includes(value)) return;
  await mutate(() => {
    b.platform = value;
    b.targets = [];
    reorder(props.form);
  }, [b], fact(b).configured ? {
    title: '切换已配置批次的平台？',
    message: '切换平台后，本批次的资源和内容需重新配置。',
    confirmText: '确认切换',
  } : null);
}
function memberOptions(batch) {
  const targetIds = batch.targets.map(target => String(target.category_id));
  return props.members.filter(member => targetIds.every(id => (member.category_ids || []).map(String).includes(id)))
    .map(member => ({ value: String(member.id), label: member.nickname || member.username }));
}
function assigneeName(batch) {
  const id = String(batch.operator_id || props.ownerId);
  const member = props.members.find(item => String(item.id) === id);
  return member?.nickname || member?.username || id;
}
function assign(batch, operator) {
  if (operator === String(batch.operator_id || props.ownerId)) return;
  return mutate(() => { batch.operator_id = operator; }, [batch], fact(batch).configured ? {
    title: "更换批次负责人？",
    message: "更换负责人后，本批次的资源和内容需重新配置。",
    confirmText: "更换负责人",
  } : null);
}
const batchDragType = "application/x-wt-plan-batch";
function moveBatch(from, to) {
  const rows = props.form.batches;
  if (fixed.value || from === to || from < 0 || to < 0 || to >= rows.length) return;
  if (immutable(rows[from])) return;
  return mutate(() => {
    const [batch] = rows.splice(from, 1);
    rows.splice(to, 0, batch);
    reorder(props.form);
  });
}
async function moveWithKeyboard(event, from, direction) {
  const handle = event.currentTarget;
  await moveBatch(from, from + direction);
  await nextTick();
  handle.focus();
}
function startDrag(event, rowKey) {
  event.dataTransfer.effectAllowed = "move";
  event.dataTransfer.setData(batchDragType, rowKey);
}
function drop(event, index) {
  const rowKey = event.dataTransfer.getData(batchDragType);
  if (rowKey) moveBatch(props.form.batches.findIndex(batch => batch.row_key === rowKey), index);
}
function split(i) {
  if (immutable(props.form.batches[i])) return;
  mutate(() => splitBatch(props.form, i), [props.form.batches[i]]);
}
function merge(i) {
  if (props.form.batches.slice(i, i + 2).some(immutable)) return;
  mutate(() => mergeBatch(props.form, i), props.form.batches.slice(i, i + 2));
}
function remove(i) {
  if (immutable(props.form.batches[i]) || fixed.value) return;
  return mutate(
    () => {
      props.form.batches.splice(i, 1);
      reorder(props.form);
    },
    [props.form.batches[i]],
    {
      title: "删除批次规划",
      message:
        props.progressive ? "保存后将删除该批次。" :
          "删除后请重新分配该批次的目标。",
      confirmText: "确认删除",
    },
  );
}
</script>
<template>
  <div class="plan-stack plan-workbench-stack">
  <ResourceCard class="plan-editor-section"
    ><ResourceSection title="基础信息" variant="form"
      ><div class="plan-basic-grid">
        <label
          ><span><i>*</i>计划名称</span
          ><t-input
            v-model="form.name"
            :disabled="fixed"
            :maxlength="100"
            placeholder="例如：新赛季内容矩阵 · 周度发布"
            aria-label="计划名称"
        /></label>
        <label
          ><span><i>*</i>执行周期</span
          ><ResourceDateRange
            allow-input
            :value="[form.date_start, form.date_end]"
            :disabled="fixed"
            @change="
              (v) => {
                form.date_start = v?.[0] || '';
                form.date_end = v?.[1] || '';
              }
            "
        /></label>
        <label class="plan-basic-note"
          ><span>计划备注</span
          ><t-textarea
            v-model="form.note"
            :disabled="fixed"
            :maxlength="2000"
            :rows="3"
            placeholder="记录发布目标、活动背景、投放重点等"
            aria-label="计划备注"
        /></label></div></ResourceSection
  ></ResourceCard>
  <PlanResourceInventory
    :goals="inventoryGoals"
    :category-name="categoryName"
    :disabled="fixed"
  />
  <ResourceCard class="plan-editor-section"
    ><ResourceSection
      title="目标设定"
      variant="form"
    >
      <div class="plan-goal-scope">
        <label
          ><span><i>*</i>发布平台</span
          ><t-select
            :value="selectedPlatforms"
            multiple
            :disabled="fixed || progressive || platforms.loading.value"
            :options="platformOptions" @change="platformScope"
            aria-label="发布平台" /></label
        ><label
          ><span><i>*</i>发布类目</span
          ><t-select
            :value="selected"
            multiple
            filterable
            :min-collapsed-num="2"
            :options="
              categories.map((c) => ({ value: String(c.id), label: c.name }))
            "
            :disabled="fixed || progressive"
            aria-label="发布类目"
            @change="scope"
        /></label>
      </div>
      <div class="plan-section-split">
        <strong>平台 × 类目目标分配矩阵</strong>
      </div>
      <div
        v-if="form.goals.length"
        class="plan-detail-table resource-data-table resource-embedded-table is-editable"
        tabindex="0"
        role="region"
        aria-label="目标分配矩阵，可横向滚动"
      >
        <table>
          <thead>
            <tr>
              <th>平台 / 类目</th>
              <th
                v-for="g in goalColumns"
                :key="g.category_id"
                class="resource-table-number"
              >
                {{ categoryName(g.category_id) }}
              </th>
              <th class="resource-table-number">平台合计</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="platform in selectedPlatforms" :key="platform">
              <td>{{ publicationPlatformName(platform) }}</td>
              <td
                v-for="g in goalColumns"
                :key="g.category_id"
                class="resource-table-number"
              >
                <t-input-number theme="normal"
                  :value="goal(platform,g.category_id)?.target_count || 0" @change="value => { const target=goal(platform,g.category_id); if(target) target.target_count=value; }"
                  :disabled="fixed || progressive"
                  :min="1"
                  :decimal-places="0"
                  :aria-label="categoryName(g.category_id) + '目标数'"
                />
              </td>
              <td class="resource-table-number">{{ platformTotal(platform) }}</td>
            </tr>
            <tr class="plan-detail-total">
              <td>类目合计</td>
              <td
                v-for="g in goalColumns"
                :key="g.category_id"
                class="resource-table-number"
              >
                {{ categoryTotal(g.category_id) }}
              </td>
              <td class="resource-table-number">{{ total }}</td>
            </tr>
          </tbody>
        </table>
      </div>
      <ResourceNotice v-else>请先选择至少一个发布类目</ResourceNotice>
    </ResourceSection></ResourceCard
  >
  <ResourceCard class="plan-editor-section"
    ><ResourceSection
      title="批次拆解"
      variant="form"
    >
      <template #actions>
        <div class="plan-split-actions">
          <t-button variant="outline" :disabled="fixed || progressive || !form.goals.length || hasFixedFrom(0)" @click="distribute">按目标生成一批</t-button>
          <t-button variant="outline" :disabled="fixed || !form.goals.length" @click="add">新增批次</t-button>
          <t-button theme="primary" variant="outline" :loading="recommending" :disabled="fixed || progressive || !form.goals.length || hasFixedFrom(0)" @click="emit('recommend')">AI 推荐拆批</t-button>
        </div>
      </template>
      <ResourceNotice v-if="hasFixedFrom(0)">已有固定批次，无法整体替换安排。仍可调整未固定的批次。</ResourceNotice>
      <ResourceNotice v-if="recommendationError" tone="warning" role="alert">{{ recommendationError }}</ResourceNotice>
      <section v-if="suggestion" class="plan-split-suggestion" aria-label="AI 拆批建议">
        <div class="plan-split-suggestion-header">
          <div><strong>AI 拆批建议</strong><span class="plan-muted">{{ suggestion.length }} 批 · 共 {{ suggestion.reduce((n,b)=>n+sum(b),0) }} 条</span></div>
          <div class="plan-split-actions">
            <t-button variant="text" theme="primary" :disabled="fixed" @click="emit('discard')">放弃建议</t-button>
            <t-button theme="primary" :disabled="fixed || hasFixedFrom(0)" @click="emit('adopt')">采用建议</t-button>
          </div>
        </div>
        <div class="plan-detail-table resource-data-table resource-embedded-table is-summary" tabindex="0" role="region" aria-label="拆批建议表，可横向滚动">
          <table>
            <thead><tr><th>顺序</th><th>批次名称</th><th>平台</th><th v-for="g in goalColumns" :key="g.category_id" class="resource-table-number">{{ categoryName(g.category_id) }}</th><th class="resource-table-number">批次合计</th></tr></thead>
            <tbody><tr v-for="(batch,index) in suggestion" :key="batch.row_key">
              <td>{{ String(index+1).padStart(2,'0') }}</td><td>{{ batch.name }}</td><td>{{ publicationPlatformName(batch.platform) }}</td>
              <td v-for="g in goalColumns" :key="g.category_id" class="resource-table-number">{{ cell(batch,g.category_id) }}</td><td class="resource-table-number">{{ sum(batch) }}</td>
            </tr></tbody>
          </table>
        </div>
      </section>
      <div class="plan-section-split">
        <strong>当前批次安排</strong><span class="plan-muted">{{ form.batches.length }} 批 · 共 {{ form.batches.reduce((n,b)=>n+sum(b),0) }} 条</span>
      </div>
      <p v-if="error" role="alert">{{ error }}</p>
      <div
        class="plan-detail-table resource-data-table resource-embedded-table is-editable"
        tabindex="0"
        role="region"
        aria-label="批次规划表，可横向滚动"
      >
        <table>
          <thead>
            <tr>
              <th>顺序</th>
              <th class="plan-batch-name">批次名称</th>
              <th>平台</th>
              <th>计划日期</th>
              <th>负责人</th>
              <th>备注</th>
              <th
                v-for="g in goalColumns"
                :key="g.category_id"
                class="resource-table-number"
              >
                {{ categoryName(g.category_id) }}
              </th>
              <th class="resource-table-number">批次合计</th>
              <th>资源状态</th>
              <th>操作</th>
            </tr>
          </thead>
          <tbody>
            <tr
              v-for="(b, i) in form.batches"
              :key="b.row_key"
              @dragover.prevent
              @drop.prevent="drop($event, i)"
            >
              <td>
                <div class="plan-order-cell">
                  <button type="button" class="plan-order-handle"
                    :disabled="fixed || immutable(b)" :draggable="!fixed && !immutable(b)"
                    :aria-label="'调整' + b.name + '顺序'" aria-keyshortcuts="ArrowUp ArrowDown"
                    title="拖拽排序，或使用上下方向键"
                    @dragstart="startDrag($event, b.row_key)"
                    @keydown.up.prevent="moveWithKeyboard($event, i, -1)"
                    @keydown.down.prevent="moveWithKeyboard($event, i, 1)"
                  ><span aria-hidden="true">⠿</span></button>
                  <span>{{ String(i + 1).padStart(2, "0") }}</span>
                </div>
              </td>
              <td>
                <t-input
                  v-model="b.name"
                  :disabled="fixed || immutable(b)"
                  :maxlength="100"
                  :aria-label="'批次' + (i + 1) + '名称'"
                />
              </td>
              <td><t-select :value="b.platform" :options="platformOptions.filter(item=>selectedPlatforms.includes(item.value))" :disabled="fixed || immutable(b)" :aria-label="b.name+'平台'" @change="value=>batchPlatform(b,value)" /></td>
              <td><ResourceDateTime v-model:value="b.planned_date" date-only
                :disable-date="{ before: form.date_start || undefined, after: form.date_end || undefined }"
                :aria-label="b.name + '计划日期'" :disabled="fixed || immutable(b)" /></td>
              <td><t-select v-if="canAssign && !immutable(b)" filterable :value="String(b.operator_id || ownerId)"
                :options="memberOptions(b)" :disabled="fixed" :aria-label="b.name + '负责人'" @change="value => assign(b, value)" />
                <span v-else>{{ assigneeName(b) }}</span></td>
              <td><t-input v-model="b.note" :maxlength="2000" :aria-label="b.name + '备注'" :disabled="fixed || immutable(b)" /></td>
              <td
                v-for="g in goalColumns"
                :key="g.category_id"
                class="resource-table-number"
              >
                <t-input-number theme="normal"
                  :value="cell(b, g.category_id)"
                  :disabled="fixed || immutable(b) || !goal(b.platform, g.category_id)"
                  :min="0"
                  :decimal-places="0"
                  :aria-label="b.name + categoryName(g.category_id) + '数量'"
                  @change="(v) => setCell(b, g.category_id, v)"
                />
              </td>
              <td class="resource-table-number">{{ sum(b) }} 条</td>
              <td>
                {{
                  immutable(b)
                    ? "已固定"
                    : fact(b).configured
                      ? "已配置 · 调整后需复核"
                      : "待配置"
                }}
              </td>
              <td>
                <ResourceRowActions
                  ><t-button
                    variant="text"
                    :disabled="fixed || immutable(b)"
                    @click="split(i)"
                    >拆分</t-button
                  ><t-button
                    variant="text"
                    :disabled="
                      fixed || immutable(b) || i === form.batches.length - 1 || immutable(form.batches[i + 1]) || b.platform !== form.batches[i + 1]?.platform || b.operator_id !== form.batches[i + 1]?.operator_id
                    "
                    @click="merge(i)"
                    >合并下一批</t-button
                  ><t-button
                    theme="danger"
                    variant="text"
                    :disabled="fixed || immutable(b)"
                    @click="remove(i)"
                    >删除</t-button
                  ></ResourceRowActions
                >
              </td>
            </tr>
          </tbody>
        </table>
        <div class="plan-batch-summary">
          <span :class="balanced ? 'plan-valid' : 'plan-invalid'">{{
            progressive
              ? "计划目标按原定数量核算"
              : balanced ? "目标与批次分配已匹配"
              : "请调整批次分目标，与每个目标单元格一致"
          }}</span><span class="plan-muted"
            >原始批次合计 {{ form.batches.reduce((n, b) => n + sum(b), 0) }} /
            目标 {{ total }} 条</span
          >
        </div>
      </div>
      <ResourceNotice
        v-if="!progressive && form.goals.some((g) => allocated(g) !== g.target_count)"
        tone="warning"
        >{{
          form.goals
            .filter((g) => allocated(g) !== g.target_count)
            .map(
              (g) =>
                categoryName(g.category_id) +
                "：已分配 " +
                allocated(g) +
                " / 目标 " +
                g.target_count,
            )
            .join("；")
        }}。</ResourceNotice
      >
    </ResourceSection></ResourceCard
  >
  </div>
</template>
<style scoped>
/* plan/style.css section spacing; avoid inherited card margins adding a second gap. */
.plan-workbench-stack { gap:18px; padding:0; min-width:0; }
.plan-workbench-stack > :deep(.resource-card) { margin:0; }

.plan-order-cell { display: inline-flex; align-items: center; gap: 6px; }
.plan-order-handle {
  display: inline-grid;
  place-items: center;
  width: 28px;
  height: 32px;
  padding: 0;
  border: 0;
  border-radius: 4px;
  background: transparent;
  color: var(--wt-text-secondary);
  font-size: 20px;
  cursor: grab;
}
.plan-order-handle:hover:not(:disabled), .plan-order-handle:focus-visible {
  color: var(--wt-primary);
  background: var(--wt-color-primary-light);
}
.plan-order-handle:active:not(:disabled) { cursor: grabbing; }
.plan-order-handle:disabled { opacity: .35; cursor: default; }

.plan-basic-grid,
.plan-goal-scope {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 24px;
}
.plan-basic-grid label,
.plan-goal-scope label {
  display: flex;
  flex-direction: column;
  gap: 8px;
  min-width: 0;
}
.plan-basic-grid label > span,
.plan-goal-scope label > span {
  display: flex;
  gap: 4px;
  font-size: var(--wt-font-size-body);
  font-weight: 400;
}
.plan-basic-grid i,
.plan-goal-scope i {
  font-style: normal;
  color: var(--td-error-color);
}
.plan-basic-note {
  grid-column: 1/-1;
}
.plan-goal-scope {
  margin-bottom: 18px;
}
.plan-batch-name {
  min-width: 210px;
}
.plan-section-split {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 16px;
  margin: 20px 0 12px;
  flex-wrap: wrap;
}
.plan-section-split strong {
  font-size: 14px;
  font-weight: 500;
}
.plan-split-actions,.plan-split-suggestion-header{display:flex;align-items:center;gap:8px;flex-wrap:wrap}
.plan-split-suggestion{overflow:hidden;border:1px solid var(--td-brand-color-light);border-radius:6px}
.plan-split-suggestion-header{justify-content:space-between;padding:8px 14px;background:var(--td-brand-color-light)}
.plan-split-suggestion-header strong{font-size:var(--wt-font-size-body);line-height:var(--wt-line-height-table);font-weight:500;margin-right:10px}
.plan-split-suggestion .plan-detail-table{margin:0;border:0;border-radius:0}
.plan-split-suggestion .plan-detail-table :is(th,td){height:36px;padding:6px 12px}
.plan-split-suggestion p{margin:0;padding:10px 14px;font-size:12px}
.plan-batch-summary {
  display: flex;
  justify-content: space-between;
  gap: 16px;
  padding: 14px 16px;
  background: var(--wt-color-bg-subtle);
  font-size: 13px;
}
.plan-valid {
  color: var(--wt-color-success-text);
}
.plan-invalid {
  color: var(--wt-color-warning-text);
}
@media (max-width: 800px) {
  .plan-basic-grid,
  .plan-goal-scope {
    grid-template-columns: 1fr;
  }
}
</style>
