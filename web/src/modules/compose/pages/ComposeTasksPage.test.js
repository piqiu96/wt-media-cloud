import { readFileSync } from 'node:fs'
import { describe, expect, it } from 'vitest'

const page = readFileSync(new URL('./ComposeTasksPage.vue', import.meta.url), 'utf8')
const detailContent = readFileSync(new URL('../components/ComposeTaskDetailContent.vue', import.meta.url), 'utf8')
const taskLogPage = readFileSync(new URL('../../tasklogs/TaskLogPage.vue', import.meta.url), 'utf8')
const composeLogAdapter = readFileSync(new URL('../../tasklogs/composeLogAdapter.js', import.meta.url), 'utf8')
const source = page + '\n' + detailContent
const createDialog = readFileSync(new URL('../components/ComposeTaskCreateDialog.vue', import.meta.url), 'utf8')
describe('compose tasks page', () => {
  it('opens the existing task detail for a run-history task link', () => {
    expect(source).toContain("const taskID = String(route.query.task_id || '')")
    expect(source).toContain('openDetail({ id: Number(taskID) })')
  })
  // 三个下拉/输入里最容易腐烂的是「筛了但参数没上车」：load 必须把两个筛选项
  // 都拼进服务端参数，缺一个那条筛选就是摆设（MyMaterialsPage 有过这个 bug）。
  it('loads the list through the server-side filters it renders', () => {
    expect(source).toContain('client.listComposeTasks(params)')
    expect(source).toContain('if (criteria.status) params.status = criteria.status')
    expect(source).toContain('if (criteria.trigger_type) params.trigger_type = criteria.trigger_type')
    expect(source).toContain('if (criteria.compose_strategy_id) params.compose_strategy_id = criteria.compose_strategy_id')
    expect(source).toContain('v-model="filters.status"')
    expect(source).toContain('v-model="filters.trigger_type"')
    expect(source).toContain('v-model="filters.compose_strategy_id"')
    expect(source).toContain('createdRangeParams(criteria.created_range)')
    expect(source).toContain('v-model="filters.created_range"')
  })

  it('uses the shared trigger labels for the filter, list and detail', () => {
    expect(source).toContain("import { TRIGGER_TYPE_OPTIONS, triggerLabel } from '../labels.js'")
    expect(source).toContain(':options="TRIGGER_TYPE_OPTIONS"')
    expect(source).toContain('triggerLabel(row.trigger_type)')
    expect(source).toContain('triggerLabel(detail.trigger_type)')
    expect(source).not.toContain('triggerText')
  })

  // 负责人筛选（CHG-104 T-08）：团队成员本身就是候选项，未选择即本团队全部；
  // 不再有「我的／团队全部」伪选项，页面也不再发送 operator_scope。
  it('lists team members as the only operator options and narrows by operator_id', () => {
    expect(source).toContain('v-model="filters.operator"')
    expect(source).toContain('v-if="canFilterOperators"')
    expect(source).toContain('operatorOptions.value.map((option) => ({ value: `op:${option.id}`, label: option.display_name }))')
    expect(source).not.toContain("value: 'mine'")
    expect(source).not.toContain("value: 'team'")
    expect(source).not.toContain("filters.value.operator = 'mine'")
    expect(source).not.toContain('params.operator_scope')
    expect(source).toContain('if ((isAdmin.value || isSenior.value) && namedOperator) params.operator_id = namedOperator')
    expect(source).toContain('const namedOperator = operatorIdFromOption(criteria.operator)')
    // 清空下拉给的是 undefined，不是空串：解析和“选项是否还在”都必须走守卫。
    expect(source).toContain('missingOperatorOption(filters.value.operator, operatorFilterOptions.value)')
    expect(source).not.toContain('filters.value.operator.startsWith')
    expect(source).toContain('params.team_id = Number(criteria.team_id)')
    expect(source).not.toContain(':clearable="!isSenior"')
    expect(source).toContain('client.listComposeOperators({ team_id: isAdmin.value ? Number(filters.value.team_id) : undefined })')
    expect(source).toContain("row.operator_name || '未记录'")
    expect(source).toContain('<t-descriptions-item label="负责人">')
  })

  it('keeps completion time in task details', () => {
    expect(source).not.toContain("{ colKey: 'finished_at'")
    expect(source).toContain('<template #finished_at="{ row }">{{ formatDateTime(row.finished_at) }}</template>')
    expect(source).toContain('<t-descriptions-item label="完成时间"><span>{{ formatDateTime(detail.finished_at) }}</span>')
    expect(source).not.toContain('结束时间')
  })

  // 任务 ID 一律裸数字：`#252` 这类内码前缀在本页与创建抽屉里都不出现。
  it('never prefixes an id with a hash', () => {
    for (const [file, text] of [['ComposeTasksPage.vue', source], ['ComposeTaskCreateDialog.vue', createDialog]]) {
      expect(text, file).not.toMatch(/#(?:\{|\$|\d)/)
    }
  })

  // 任务名称是创建时形成的事实，只在历史行为空时才退回「合成任务 252」。
  it('keeps the stored task name and falls back to a stable one', () => {
    expect(source).toContain('display_name?.trim()')
    expect(source).toContain('`合成任务 ${row.id}`')
  })

  /**
   * CHG-20261015-098（用户裁定）：创建合成任务的入口**只**在这里 —— 我的素材里的工具条
   * 批量与行内「加入合成」整条撤掉，素材改由创建抽屉自己去「我的素材」取。
   *
   * 三处接线都会静默失效：页头那颗按钮没挂 `createVisible`、页面尾部没挂抽屉实例、
   * `@created` 没接上 `load()` —— 任何一处断掉，用户看到的都是「点了没反应」或者
   * 「创建成功但列表里没有」。
   */
  it('carries the only create entry: a header button opening the shared dialog', () => {
    expect(source).toContain('新增合成任务')
    expect(source).toContain('@click="createVisible = true"')
    expect(source).toContain('const createVisible = ref(false)')
    expect(source).toContain('<ComposeTaskCreateDialog v-model:visible="createVisible" @created="onCreated" />')
    expect(source).toContain("import ComposeTaskCreateDialog from '../components/ComposeTaskCreateDialog.vue'")
    // 素材范围不再由宿主注入：入口只有一个，抽屉自己取候选。
    expect(source).not.toContain(':materials="')
  })

  // 创建之后必须重读列表：新任务是 pending，列表的轮询正是靠这一行读到的数据挂上去的。
  // 成功与部分失败分开说，失败的原因逐条带上 —— 只说「创建失败」等于让运营再试一次同样的错。
  it('re-reads the list after creating and splits the created from the failed', () => {
    const handler = source.slice(source.indexOf('async function onCreated'), source.indexOf('\n}', source.indexOf('async function onCreated')))
    expect(handler).toContain('await query()')
    expect(handler).toContain('result.created')
    expect(handler).toContain('result.failed')
    expect(handler).toContain('feedback.toast.success(`已创建 ${created.length} 个合成任务`)')
    expect(handler).toMatch(/feedback\.toast\.info\(/)
    // 成片是异步作业：这里说不出「合成成功」。
    expect(source).not.toContain('合成成功')
  })

  // 取消只对排队中的行出现——非 pending 的行连按钮都没有，而不是点了再被拒。
  it('offers cancel only to pending tasks and asks before sending it', () => {
    expect(source).toContain("row.status === 'pending'")
    expect(source).toContain('client.cancelComposeTask(row.id)')
    expect(source).toContain('DialogPlugin.confirm')
  })

  it('opens detail from the server so the snapshot is the stored one', () => {
    expect(source).toContain('client.getComposeTask(row.id)')
    expect(source).toContain('config_snapshot')
  })

  // 操作列宽按行里最多会出现的按钮清单推导（排队中的行才有 取消），不再写死 130。
  it('keeps all seven task filters in the shared basic bar', () => {
    const bar = page.slice(page.indexOf('<ResourceFilterBar>'), page.indexOf('</ResourceFilterBar>'))
    const labels = [...bar.matchAll(/wt-filter-field__label">([^<]+)</g)].map(match => match[1])
    expect(labels).toEqual(['综合搜索','运营团队','负责人','状态','创建时间','合成策略','触发方式'])
    expect(bar).not.toContain('wt-advanced-filters')
    expect(bar).toContain('<ResourceDateRange')
  })

  // CHG-20261013-089 T-03：详情按「任务状态 → 快照 → 执行记录 → 成片」组织，逐次
  it('asks before retrying and says the retry budget is recalculated, not zeroed', () => {
    const dialog = source.slice(source.indexOf('function retry('), source.indexOf('function cancel('))
    expect(dialog).toContain("header: '重试任务'")
    expect(dialog).toContain('自动容错重试机会重新计算')
    expect(dialog).toContain('DialogPlugin.confirm')
    expect(dialog).not.toContain('清零')
  })
  it('only uses CSS variables the loaded stylesheets define', () => {
    const entries = ['../../../apps/cloud/main.ts', '../../../apps/desktop/main.ts']
      .map((path) => new URL(path, import.meta.url))
    const sheets = entries.flatMap((entry) => {
      const code = readFileSync(entry, 'utf8')
      return [...code.matchAll(/import\s+"(\.[^"]+\.css)"/g)].map((m) => new URL(m[1], entry))
    })
    // 反向对照：解析不到样式表就说明这条测试在空转，不是「没问题」。
    expect(sheets.length).toBeGreaterThan(0)
    const defined = new Set()
    for (const sheet of sheets) {
      const css = readFileSync(sheet, 'utf8')
      for (const m of css.matchAll(/(--[a-z0-9-]+)\s*:/g)) defined.add(m[1])
    }
    const used = [...new Set([...source.matchAll(/var\((--[a-z0-9-]+)/g)].map((m) => m[1]))]
    expect(used.length).toBeGreaterThan(0)
    const unresolved = used.filter((name) => !name.startsWith('--td-') && !defined.has(name))
    expect(unresolved).toEqual([])
  })

  it('shows a single total count', () => {
    expect(source).not.toContain('共 {{ rows.length }} 条')
    expect(source).toContain(':total="total"')
  })

  it('keeps list polling independent from detail and selection',()=>{
    expect(page).toContain("activeView = ref('tasks')")
    expect(page).toContain('intervalMs:3000')
    expect(page).toContain('selectedTaskKeys.value.length > 0')
    expect(page).toContain('detailPolling.stop()')
    expect(page).toContain('checkProps:taskCheckProps')
    expect(page).toContain('appliedFilters.value.status=')
  })
  it('returns to the same batch and projects all sanitized attempts',()=>{
    expect(page).toContain(':paused="detailVisible"')
    expect(page).toContain('@task="openDetail"')
    expect(page).toContain('client.listComposeTaskAttempts(row.id)')
    expect(page).toContain('canRetryTask(detail)')
    expect(page).toContain('canCancelTask(detail)')
    expect(detailContent).toContain('openTaskLog')
    expect(detailContent).toContain("kind: 'compose'")
    expect(detailContent).toContain('attemptSteps(latestAttempt.value)')
    expect(detailContent).toContain('detail.error_message')
    expect(detailContent).toContain('behavior="preview"')
    expect(taskLogPage).toContain('ResourceLogViewer')
    expect(taskLogPage).toContain('currentAttempt.value?.logs_json')
    expect(composeLogAdapter).toContain('attemptSteps(attempt)')
    expect(composeLogAdapter).toContain('formatComposeDiagnosticJson')
  })
})
