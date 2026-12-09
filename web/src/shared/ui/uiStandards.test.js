import { readFileSync, readdirSync } from 'node:fs'
import { join, relative, sep } from 'node:path'
import { fileURLToPath } from 'node:url'
import { NodeTypes } from '@vue/compiler-dom'
import { parse, walk } from 'vue/compiler-sfc'
import { expect, it } from 'vitest'

const SRC = fileURLToPath(new URL('../../', import.meta.url))
const COMMON = fileURLToPath(new URL('../../../example/common/', import.meta.url))
const PROTO = fileURLToPath(new URL('../../../example/proto/', import.meta.url))
const MANAGED_MODULE = /^modules\/(?:publication|interaction|work)\//
const EXCLUDED_DIRECTORIES = new Set(['example', 'generated'])
const NATIVE_CONTROLS = new Set(['input', 'select', 'textarea', 'details'])
const FIELD_CLASS = 'wt-filter-field'
const REQUIRED_COPY = /（(?:必填|选填|非必填)）/g
const TEXT_BUTTON_RULE = 'table-or-desc-raw-text-button'
const FEEDBACK_RULE = 'scattered-feedback-alert'
const SECTION_TITLE_RULE = 'resource-section-title-content'
const DATA_TABLES = new Set(['table', 'ttable', 'tprimarytable', 'tenhancedtable'])
const DESCRIPTIONS = new Set(['dl', 'dd', 'resourcedescriptions', 'tdescriptions', 'tdescriptionsitem', 'descriptions', 'descriptionsitem'])
const ALERT_SHELLS = new Set(['resourcepagelayout', 'resourcedetailpage', 'resourceeditorpage', 'resourceoverlay'])
const MODALS = new Set(['resourceoverlay', 'tdialog', 'tdrawer', 'dialog', 'drawer', 'feedbackdialog'])
const CARDS = new Set(['resourcecard', 'resourcerepeatercard', 'tcard', 'card'])
const NON_CELL_SLOTS = new Set(['empty', 'footer', 'header', 'topcontent', 'bottomcontent', 'pagination', 'loading', 'loadingprops'])
const ENTITY_HANDLER = /\b(?:(?:open|view|show|preview|goTo|navigateTo)(?:[A-Z]\w*)?(?:Account|Detail|Entity|Work|Source|Output|Video|Preview|Record|Task|Plan|Batch|Material|Profile|File)(?:Dialog)?|view|preview|navigate|navigateTo)\s*(?:\(|$)/
const ENTITY_PROPERTY = /^(?:(?:[\w$]+_)?(?:id|name|title)|[\w$]+(?:Id|Name|Title))$/
const COMMAND_LABEL = /^(?:新增|编辑|配置|保存|重试|执行|终止|去处理|复制|删除|启用|停用|取消|选择|下载|导出|发起复刻)$/
const HEADING_DATA = new Set(['businessstatus', 'resourcestatusbadge', 'resourcestatus', 'statusbadge', 'tag', 'ttag', 'badge', 'tbadge',
  'resourceid', 'resourcedescriptions', 'tdescriptions', 'tdescriptionsitem', 'resourcestatgrid', 'resourceprogress', 'metriclist'])
const HEADING_ACTIONS = new Set(['a', 'button', 'tbutton', 'routerlink', 'resourcenamelink', 'tdropdown', 'tpopconfirm', 'tlink'])
const SECTION_HEADING_CLASS = /(?:^|[-_])(?:section|block)(?:__|[-_])(?:heading|title)$/
const SECTION_HEADER_CLASS = /(?:^|[-_])(?:section|block)(?:__|[-_])(?:header|head)$/
const SECTION_CONTAINER_CLASS = /(?:^|[-_])(?:section|block)(?:--[\w-]+)?$/
const SECTION_NUMBER_CLASS = /(?:^|[-_])(?:section|block|batch)(?:__|[-_])(?:number|index|ordinal)$/
const HEADING_DATA_CLASS = /(?:^|[-_])(?:status|badge|count|meta|field-value)$/
const HEADING_FIELD = /(?:^|_)(?:id|uid|status|state|count|total|length|number|countdown|progress|rate|percent|bytes)$|(?:Id|ID|Uid|UID|Status|State|Count|Total|Number|Progress|Rate|Percent|Bytes)$/
const HEADING_DECORATION = /^(?:0\d\s+|\d{1,2}\s*[.、)）]\s*|第[一二三四五六七八九十\d]+(?:步|节|部分)\s*)\S|^\d{1,2}$/
const HEADING_SUMMARY = /(?:\b(?:ID|UID)\s*[:：#]?\s*\d|\d+(?:\.\d+)?\s*%|(?:共\s*)\d+\s*(?:条|项|个|条任务)\s*[）)]?$|[·｜|]\s*(?:已发布|发布中|处理中|已完成|待处理|已启用|已停用)\s*$)/i
const HEADING_VALUE_SEPARATOR = /[·｜|：:]\s*…|…\s*[·｜|]/

// 每条只豁免一个既有违规。修复后删除对应条目，避免为后续新增的违规预留豁免。
const LEGACY_ALLOWLIST = [
  ['apps/cloud/pages/users/CategoriesPage.vue', 'manual-required-copy', 't-textarea placeholder="填写备注（选填）" [（选填）]'],
  ['modules/auth/pages/LoginPage.vue', 'native-control', 'input id="login-username"'],
  ['modules/auth/pages/LoginPage.vue', 'native-control', `input id="login-password" :type="showPassword ? 'text' : 'password'"`],
  ['modules/compose/components/ComposeStrategySettings.vue', 'number-theme-normal', 't-input-number v-model="group.copies" theme="column"'],
  ['modules/compose/components/ComposeStrategySettings.vue', 'number-theme-normal', 't-input-number v-model="group.params[field.key]" theme="column"'],
  ['modules/compose/components/ComposeTaskDetailContent.vue', 'native-control', 'details class="compose-detail__hint"'],
  ['modules/compose/components/ComposeTaskDetailContent.vue', 'native-control', 'details class="compose-detail__attempt"'],
  ['modules/compose/components/ComposeTaskSettings.vue', 'number-theme-normal', 't-input-number v-model="draft[field.key]" theme="column"'],
  ['modules/compose/pages/ComposeStrategyPage.vue', 'number-theme-normal', 't-input-number v-model="form.single_limit" theme="column"'],
  ['modules/compose/pages/ComposeStrategyPage.vue', 'number-theme-normal', 't-input-number v-model="form.schedule.interval_minutes" theme="column"'],
  ['modules/compose/pages/ComposeStrategyPage.vue', 'number-theme-normal', 't-input-number v-model="form.daily_limit" theme="column"'],
  ['modules/compose/pages/ComposeStrategyPage.vue', 'number-theme-normal', 't-input-number v-model="condition.value" theme="column"'],
  ['modules/contentpool/pages/ContentDiscoveryPage.vue', 'manual-required-copy', 't-input placeholder="补充推荐方向（选填）" [（选填）]'],
  ['modules/contentpool/pages/CrawlTasksPage.vue', 'native-control', 'details class="task-process"'],
  ['modules/contentpool/pages/DiscoveryStrategiesPage.vue', 'native-control', 'textarea id="strategy-goal"'],
  ['modules/contentpool/pages/DiscoveryStrategiesPage.vue', 'number-theme-normal', 't-input-number v-model="condition.value" theme="column"'],
  ['modules/image/components/CoverTemplateEditor.vue', 'native-control', 'input aria-label="背景颜色" type="color"'],
  ['modules/image/components/CoverTemplateEditor.vue', 'native-control', 'details class="cover-canvas-settings"'],
  ['modules/image/components/CoverTemplateEditor.vue', 'number-theme-normal', 't-input-number :value="doc.safe"'],
  ['modules/materials/components/MaterialMetricFilters.vue', 'number-theme-normal', 't-input-number :model-value="modelValue[`${field.key}_min`]" theme="column"'],
  ['modules/materials/components/MaterialMetricFilters.vue', 'number-theme-normal', 't-input-number :model-value="modelValue[`${field.key}_max`]" theme="column"'],
  ['modules/proxy/pages/ProxyPage.vue', 'number-theme-normal', 't-input-number v-model="form.port"'],
  ['modules/proxy/pages/ProxyPage.vue', 'number-theme-normal', 't-input-number v-model="form.max_profiles"'],
  ['modules/proxy/pages/ProxyPage.vue', 'number-theme-normal', 't-input-number v-model="quotaValue"'],
  ['modules/proxy/pages/ProxyPage.vue', 'overlay-filter-field', 'label class="wt-filter-field" <span class="wt-filter-field__label">默认供应商</span>'],
  ['modules/proxy/pages/ProxyPage.vue', 'overlay-filter-field', 'label class="wt-filter-field" <span class="wt-filter-field__label">默认地区</span>'],
  ['modules/proxy/pages/ProxyPage.vue', 'overlay-filter-field', 'label class="wt-filter-field" <span class="wt-filter-field__label">默认窗口数</span>'],
  ['modules/proxy/pages/ProxyPage.vue', 'number-theme-normal', 't-input-number v-model="importDefaultQuota"'],
  ['modules/proxy/pages/ProxyPage.vue', 'number-theme-normal', 't-input-number v-model="editingImportQuota"'],
  ['apps/cloud/pages/users/CategoriesPage.vue', FEEDBACK_RULE, 'FeedbackAlert style="margin-bottom:16px" v-if="formError" theme="error" :message="formError"'],
  ['apps/cloud/pages/users/CategoriesPage.vue', FEEDBACK_RULE, 'FeedbackAlert theme="error" :message="referencesError"'],
  ['apps/cloud/pages/users/TeamsPage.vue', FEEDBACK_RULE, 'FeedbackAlert style="margin-bottom:16px" v-if="formError" :message="formError" theme="error"'],
  ['apps/cloud/pages/users/UsersPage.vue', FEEDBACK_RULE, 'FeedbackAlert style="margin-bottom:16px" v-if="formError" theme="error" :message="formError"'],
  ['apps/cloud/pages/users/UsersPage.vue', FEEDBACK_RULE, 'FeedbackAlert theme="warning" message="重置后，该用户将立即退出全部登录会话。" style="margin:16px 0"'],
  ['apps/cloud/pages/users/UsersPage.vue', FEEDBACK_RULE, 'FeedbackAlert v-if="passwordError" theme="error" :message="passwordError"'],
  ['apps/cloud/pages/users/UsersPage.vue', FEEDBACK_RULE, 'FeedbackAlert theme="warning" message="密码仅本次显示，请复制保存。" style="margin-bottom:16px"'],
  ['apps/desktop/features/local-logs/LocalLogsPage.vue', FEEDBACK_RULE, 'FeedbackAlert v-if="cleanupNote" :theme="cleanupNote.theme" :message="cleanupNote.text"'],
  ['apps/desktop/features/local-logs/LocalLogsPage.vue', FEEDBACK_RULE, 'FeedbackAlert v-if="diagnostic" :theme="diagnostic.theme" :message="diagnostic.text" closable @close="diagnostic = null"'],
  ['apps/desktop/features/local-logs/LocalLogsPage.vue', FEEDBACK_RULE, 'FeedbackAlert v-if="listError" theme="error" :message="listError"'],
  ['apps/desktop/features/local-logs/LocalLogsPage.vue', FEEDBACK_RULE, 'FeedbackAlert v-if="tailError" theme="error" :message="tailError"'],
  ['apps/desktop/features/local-settings/LocalSettingsPage.vue', FEEDBACK_RULE, 'FeedbackAlert v-if="settingsError" theme="error" :message="settingsError"'],
  ['apps/desktop/features/local-settings/LocalSettingsPage.vue', FEEDBACK_RULE, 'FeedbackAlert v-if="pushNote" :theme="pushNote.theme" :message="pushNote.text"'],
  ['apps/desktop/features/local-settings/LocalSettingsPage.vue', FEEDBACK_RULE, 'FeedbackAlert v-if="usageError" theme="error" :message="usageError"'],
  ['apps/desktop/features/local-settings/LocalSettingsPage.vue', FEEDBACK_RULE, 'FeedbackAlert v-if="cleanupResult" :theme="cleanupResult.theme" :message="cleanupResult.text"'],
  ['apps/desktop/features/local-settings/LocalSettingsPage.vue', FEEDBACK_RULE, 'FeedbackAlert v-if="migrationError" theme="error" :message="migrationError"'],
  ['apps/desktop/features/local-settings/LocalSettingsPage.vue', FEEDBACK_RULE, 'FeedbackAlert v-if="migrationResult" :theme="migrationResult.theme" :message="migrationResult.text"'],
  ['apps/desktop/features/local-settings/LocalSettingsPage.vue', FEEDBACK_RULE, 'FeedbackAlert v-if="migrationSummary?.theme === \'warning\'" theme="warning" :message="migrationSummary.text"'],
  ['modules/accounts/components/AccountSummaryDialog.vue', FEEDBACK_RULE, 'FeedbackAlert v-if="error" theme="error" :message="error"'],
  ['modules/accounts/pages/AccountImportDialog.vue', FEEDBACK_RULE, 'FeedbackAlert v-if="error" :message="error" theme="error"'],
  ['modules/accounts/pages/AccountsPage.vue', FEEDBACK_RULE, 'FeedbackAlert v-if="createError" :message="createError" theme="error" style="margin-bottom:12px"'],
  ['modules/accounts/pages/AccountsPage.vue', FEEDBACK_RULE, 'FeedbackAlert v-if="bindingError" :message="bindingError" theme="error"'],
  ['modules/accounts/pages/AccountsPage.vue', FEEDBACK_RULE, 'FeedbackAlert v-if="editError" :message="editError" theme="error" style="margin-bottom:12px"'],
  ['modules/accounts/pages/AccountsPage.vue', FEEDBACK_RULE, 'FeedbackAlert v-if="checkFailure || detailAccount?.last_check_status === \'failed\'" theme="error" style="margin-bottom:16px" :message="checkFailure || detailAccount.last_check_message || \'本次检查失败，保留上次登录结论\'"'],
  ['modules/accounts/pages/AccountsPage.vue', FEEDBACK_RULE, 'FeedbackAlert v-if="detailAccount?.platform_login_status === \'account_mismatch\'" theme="warning" style="margin-bottom:16px" message="当前窗口登录的 UID 与本条记录不一致，请核对下方两组身份。"'],
  ['modules/accounts/pages/AccountsPage.vue', FEEDBACK_RULE, 'FeedbackAlert v-else-if="detailAccount?.same_identity_account_id && detailAccount?.platform_login_status !== \'account_mismatch\'" theme="info" style="margin-bottom:16px" message="该账号也在其他窗口使用，不影响当前窗口继续使用。"'],
  ['modules/accounts/pages/AccountsPage.vue', FEEDBACK_RULE, 'FeedbackAlert v-if="cookieError || cookieUnresolved" :theme="cookieUnresolved?\'warning\':\'error\'" :message="cookieError || cookieOperation?.message || \'更新结果待确认，请核实当前登录状态\'"'],
  ['modules/auth/pages/PersonalInfoPage.vue', FEEDBACK_RULE, 'FeedbackAlert v-if="profileError" theme="error" :message="profileError"'],
  ['modules/auth/pages/PersonalInfoPage.vue', FEEDBACK_RULE, 'FeedbackAlert v-if="bindingError" theme="error" :message="bindingError"'],
  ['modules/auth/pages/PersonalInfoPage.vue', FEEDBACK_RULE, 'FeedbackAlert v-if="bitAccountDiffers" theme="warning" message="当前比特浏览器登录账号与绑定账号不一致，请核对后换绑或切回原账号。"'],
  ['modules/compose/components/ComposeOutputMaterialDetail.vue', FEEDBACK_RULE, 'FeedbackAlert v-if="error" theme="error" :message="error"'],
  ['modules/compose/components/ComposeOutputMaterialDetail.vue', FEEDBACK_RULE, 'FeedbackAlert v-if="result" theme="info" :message="result"'],
  ['modules/compose/components/ComposeRelatedDetail.vue', FEEDBACK_RULE, 'FeedbackAlert v-if="error" theme="error" :message="error"'],
  ['modules/compose/components/ComposeTaskBatchDetail.vue', FEEDBACK_RULE, 'FeedbackAlert v-if="error" theme="error" :message="error"'],
  ['modules/compose/components/ComposeTaskBatchDetail.vue', FEEDBACK_RULE, 'FeedbackAlert v-if="result" :theme="result.failed || result.skipped ? \'warning\' : \'success\'" :message="bulkResultMessage(result, result.action)"'],
  ['modules/compose/components/ComposeTaskCreateDialog.vue', FEEDBACK_RULE, 'FeedbackAlert v-if="error" theme="error" :message="error"'],
  ['modules/compose/components/ComposeTaskDetailContent.vue', FEEDBACK_RULE, 'FeedbackAlert v-if="attemptsError" theme="error" :message="attemptsError"'],
  ['modules/compose/components/ComposeTaskDetailDrawer.vue', FEEDBACK_RULE, 'FeedbackAlert v-if="error" theme="error" :message="error"'],
  ['modules/compose/components/ComposeTaskMaterialSelector.vue', FEEDBACK_RULE, 'FeedbackAlert v-if="error" theme="error" :message="error"'],
  ['modules/compose/components/ComposeTaskSelectionActions.vue', FEEDBACK_RULE, 'FeedbackAlert v-if="result" :theme="result.failed || result.skipped ? \'warning\':\'success\'" :message="bulkResultMessage(result,result.action)"'],
  ['modules/compose/pages/ComposeStrategyPage.vue', FEEDBACK_RULE, 'FeedbackAlert v-if="executionError" theme="error" :message="executionError"'],
  ['modules/compose/pages/MyOutputsPage.vue', FEEDBACK_RULE, 'FeedbackAlert v-if="batchResult" theme="info" :message="batchResult" closable @close="batchResult=\'\'"'],
  ['modules/contentpool/components/ContentPoolSourceDrawer.vue', FEEDBACK_RULE, 'FeedbackAlert v-if="error" theme="error" :message="error"'],
  ['modules/files/pages/FilesPage.vue', FEEDBACK_RULE, 'FeedbackAlert v-if="error" theme="error" :message="error"'],
  ['modules/files/pages/FilesPage.vue', FEEDBACK_RULE, 'FeedbackAlert v-if="formError" theme="error" :message="formError"'],
  ['modules/files/pages/FilesPage.vue', FEEDBACK_RULE, 'FeedbackAlert v-if="formError" theme="error" :message="formError"'],
  ['modules/files/pages/FilesPage.vue', FEEDBACK_RULE, 'FeedbackAlert v-if="formError" theme="error" :message="formError"'],
  ['modules/image/components/ImageAssetForm.vue', FEEDBACK_RULE, 'FeedbackAlert v-if="error || catalogError" theme="error" :message="error || catalogError"'],
  ['modules/image/pages/ImageLibraryPage.vue', FEEDBACK_RULE, 'FeedbackAlert v-if="error" theme="error" :message="error"'],
  ['modules/materials/MaterialDetailDrawer.vue', FEEDBACK_RULE, 'FeedbackAlert v-if="error" theme="error" :message="error"'],
  ['modules/materials/pages/MaterialLibraryPage.vue', FEEDBACK_RULE, 'FeedbackAlert :theme="joinResult.failed.length ? \'warning\' : \'success\'" :message="joinSummary" closable @close="joinResult = null"'],
  ['modules/profiles/pages/ProfilesPage.vue', FEEDBACK_RULE, 'FeedbackAlert v-if="bindingMissing" theme="warning" style="margin-bottom:16px" message="当前账号还没有绑定比特浏览器主账号，尚未建立窗口范围。请先在「我的账号」完成绑定，再同步窗口。"'],
  ['modules/profiles/pages/ProfilesPage.vue', FEEDBACK_RULE, 'FeedbackAlert v-if="proxyInfoError" :message="proxyInfoError" theme="error"'],
  ['modules/profiles/pages/ProfilesPage.vue', FEEDBACK_RULE, 'FeedbackAlert v-if="detailProfile.local_state === \'local_missing\'" theme="warning" style="margin-bottom:14px" message="该窗口在最近一次同步中未找到。系统记录、关联账号和历史都会保留；请在比特中确认窗口是否仍存在，恢复后重新同步。"'],
  ['modules/profiles/pages/ProfilesPage.vue', FEEDBACK_RULE, 'FeedbackAlert v-if="noteError" :message="noteError" theme="error" style="margin-bottom:12px"'],
  ['modules/profiles/pages/ProfilesPage.vue', FEEDBACK_RULE, 'FeedbackAlert v-if="createError" :message="createError" theme="error" style="margin-bottom:12px"'],
  ['modules/profiles/pages/ProfilesPage.vue', FEEDBACK_RULE, 'FeedbackAlert v-if="editError" :message="editError" theme="error" style="margin-bottom:12px"'],
  ['modules/profiles/pages/ProfilesPage.vue', FEEDBACK_RULE, 'FeedbackAlert :message="editResultMessage" :theme="editResultKind === \'resolved\' ? \'success\' : \'warning\'" style="margin-bottom:12px"'],
  ['modules/profiles/pages/ProfilesPage.vue', FEEDBACK_RULE, 'FeedbackAlert v-if="manageNote" :message="manageNote" theme="warning" style="margin-bottom:12px"'],
  ['modules/profiles/pages/ProfilesPage.vue', FEEDBACK_RULE, 'FeedbackAlert v-if="candidateError" :message="candidateError" theme="error" style="margin-bottom:12px"'],
  ['modules/profiles/pages/ProfilesPage.vue', FEEDBACK_RULE, 'FeedbackAlert v-if="syncError && (syncDone || syncReviewVisible)" :message="syncError" theme="error" style="margin-bottom:12px"'],
  ['modules/profiles/pages/ProfilesPage.vue', FEEDBACK_RULE, 'FeedbackAlert theme="warning" style="margin-top:12px" message="请切换回已绑定的比特主账号再重新检测；如需换绑，请到「我的账号」完成确认，本次不会自动改绑。"'],
  ['modules/proxy/pages/ProxyPage.vue', FEEDBACK_RULE, 'FeedbackAlert v-if="formError" :message="formError" theme="error" style="margin-bottom:12px"'],
  ['modules/proxy/pages/ProxyPage.vue', FEEDBACK_RULE, 'FeedbackAlert v-if="quotaError" :message="quotaError" theme="error" style="margin-bottom:12px"'],
  ['modules/proxy/pages/ProxyPage.vue', FEEDBACK_RULE, 'FeedbackAlert v-if="importError" :message="importError" theme="error" style="margin-bottom:12px"'],
]

function vueFiles(dir, excluded = EXCLUDED_DIRECTORIES) {
  return readdirSync(dir, { withFileTypes: true }).flatMap(entry => {
    const path = join(dir, entry.name)
    if (entry.isDirectory() && !excluded.has(entry.name)) return vueFiles(path, excluded)
    return entry.isFile() && entry.name.endsWith('.vue') ? [path] : []
  })
}

function boundProp(prop) {
  return prop.type === NodeTypes.DIRECTIVE && prop.name === 'bind'
}

function propName(prop) {
  if (prop.type === NodeTypes.ATTRIBUTE) return prop.name
  if (boundProp(prop) && prop.arg?.isStatic) return prop.arg.content
}

function explicitValue(prop) {
  if (prop.type === NodeTypes.ATTRIBUTE) return prop.value?.content
  return stringLiteral(prop.exp?.ast)
}

function stringLiteral(expression) {
  if (expression?.type === 'StringLiteral') return expression.value
  if (expression?.type === 'TemplateLiteral' && expression.expressions.length === 0) {
    return expression.quasis[0].value.cooked
  }
}

function hasExplicitValue(props, acceptsValue) {
  return props.length > 0 && props.every(prop => acceptsValue(explicitValue(prop)))
}

function hasFieldClass(value) {
  return typeof value === 'string' && value.split(/\s+/).includes(FIELD_CLASS)
}

function bindsFieldClass(expression) {
  switch (expression?.type) {
    case 'StringLiteral':
      return hasFieldClass(expression.value)
    case 'TemplateLiteral':
      return hasFieldClass(expression.quasis.map(({ value }) => value.cooked).join('${…}'))
    case 'ArrayExpression':
      return expression.elements.some(bindsFieldClass)
    case 'ObjectExpression':
      return expression.properties.some(prop => prop.type === 'ObjectProperty'
        && (prop.key.type === 'StringLiteral' || (prop.computed && prop.key.type === 'TemplateLiteral'))
        && bindsFieldClass(prop.key))
    case 'ConditionalExpression':
      return bindsFieldClass(expression.consequent) || bindsFieldClass(expression.alternate)
    case 'LogicalExpression':
      return bindsFieldClass(expression.right)
        || (expression.operator !== '&&' && bindsFieldClass(expression.left))
    default:
      return false
  }
}

function controlOffender(node, checkedProps) {
  const identity = ['id', 'ref', 'v-model', ':model-value', 'aria-label', ':value', 'class']
    .map(name => node.props.find(prop => (prop.rawName ?? prop.name) === name))
    .find(Boolean)
  return [node.tag, identity?.loc.source, ...checkedProps.map(prop => prop.loc.source)]
    .filter(Boolean).join(' ')
}

function tagName(node) {
  return node?.tag?.replaceAll('-', '').toLowerCase()
}

function directive(node, name) {
  return node?.props?.find(prop => prop.type === NodeTypes.DIRECTIVE && prop.name === name)
}

function slotName(node) {
  const arg = directive(node, 'slot')?.arg
  if (arg?.isStatic) return arg.content.toLowerCase()
}

function someExpressionResult(expression, matches) {
  if (expression?.type === 'ConditionalExpression') {
    return someExpressionResult(expression.consequent, matches) || someExpressionResult(expression.alternate, matches)
  }
  if (expression?.type === 'LogicalExpression') {
    return someExpressionResult(expression.right, matches)
      || (expression.operator !== '&&' && someExpressionResult(expression.left, matches))
  }
  return matches(expression)
}

function returnsIdentity(expression) {
  return someExpressionResult(expression, value => {
    if (value?.type === 'MemberExpression' || value?.type === 'OptionalMemberExpression') {
      return ENTITY_PROPERTY.test(value.computed ? value.property.value : value.property.name)
    }
    if (value?.type === 'TemplateLiteral') return value.expressions.some(returnsIdentity)
    if (value?.type === 'BinaryExpression' && value.operator === '+') {
      return returnsIdentity(value.left) || returnsIdentity(value.right)
    }
    return false
  })
}

function linksToEntity(node) {
  if (node.children.every(child => child.type === NodeTypes.TEXT)
    && COMMAND_LABEL.test(node.children.map(child => child.content).join('').trim())) return false

  if (node.props.some(prop => ['href', 'to'].includes(propName(prop)))) return true
  const click = node.props.find(prop => prop.type === NodeTypes.DIRECTIVE
    && prop.name === 'on' && prop.arg?.isStatic && prop.arg.content === 'click')?.exp?.content
  if (!click) return false
  if (/\b(?:\$?router)\s*\.\s*(?:push|replace)\b/.test(click)) return true
  if (ENTITY_HANDLER.test(click)) return true

  function showsIdentity(child) {
    return child.type === NodeTypes.INTERPOLATION && returnsIdentity(child.content.ast)
      || child.children?.some(showsIdentity)
  }
  return node.children.some(showsIdentity)
}

function isDataContent(ancestors) {
  if (ancestors.some(node => tagName(node) === 'resourcerowactions')) return false
  if (ancestors.some(node => DESCRIPTIONS.has(tagName(node)))) return true
  const tableIndex = ancestors.findLastIndex(node => DATA_TABLES.has(tagName(node)))
  if (tableIndex < 0) return false
  const table = ancestors[tableIndex]
  const child = ancestors[tableIndex + 1]
  return tagName(table) === 'table'
    ? ancestors.slice(tableIndex + 1).some(node => ['td', 'th'].includes(tagName(node)))
    : !NON_CELL_SLOTS.has(slotName(child))
}

function visitBranches(children, branches, visitChild) {
  let chain
  for (const child of children ?? []) {
    if (child.type === NodeTypes.COMMENT
      || child.type === NodeTypes.TEXT && !child.content.trim()) continue
    if (directive(child, 'if')) chain = child
    else if (!directive(child, 'else-if') && !directive(child, 'else')) chain = undefined
    // 同一条 v-if 链的各个分支不会同时渲染，条件表达式无需执行。
    visitChild(child, chain ? new Map([...branches, [chain, child]]) : branches)
    if (directive(child, 'else')) chain = undefined
  }
}

function canCoexist(left, right) {
  return [...left].every(([chain, branch]) => !right.has(chain) || right.get(chain) === branch)
}

function openingTag(node) {
  return [node.tag, ...node.props.map(prop => prop.loc.source)].join(' ')
}

function hasClassMatching(node, pattern) {
  return node?.props?.some(prop => propName(prop) === 'class'
    && (explicitValue(prop) ?? '').split(/\s+/).some(name => pattern.test(name)))
}

function impureHeadingText(text) {
  const title = text.trim()
  return HEADING_DECORATION.test(title) || HEADING_SUMMARY.test(title)
}

function concatenatedHeading(expression) {
  if (expression.type === 'BinaryExpression' && expression.operator === '+') {
    return concatenatedHeading(expression.left) + concatenatedHeading(expression.right)
  }
  return stringLiteral(expression) ?? '…'
}

function includesHeadingData(expression) {
  return someExpressionResult(expression, value => {
    switch (value?.type) {
      case 'StringLiteral':
        return impureHeadingText(value.value)
      case 'NumericLiteral':
        return true
      case 'Identifier':
        return HEADING_FIELD.test(value.name)
      case 'MemberExpression':
      case 'OptionalMemberExpression': {
        const name = value.computed ? value.property.value : value.property.name
        return HEADING_FIELD.test(name) || ['platform', 'category'].includes(name)
      }
      case 'TemplateLiteral': {
        const text = value.quasis.map(part => part.value.cooked).join('…')
        return value.expressions.some(includesHeadingData) || impureHeadingText(text) || HEADING_VALUE_SEPARATOR.test(text)
      }
      case 'BinaryExpression': {
        if (value.operator !== '+') return false
        const text = concatenatedHeading(value)
        return includesHeadingData(value.left) || includesHeadingData(value.right)
          || impureHeadingText(text) || HEADING_VALUE_SEPARATOR.test(text)
      }
      case 'CallExpression':
      case 'OptionalCallExpression':
        return value.arguments.some(includesHeadingData)
      default:
        return false
    }
  })
}

function compactSource(node) {
  return node.loc.source.replace(/\s+/g, ' ').trim()
}

function isHeadingNode(node) {
  return /^h[2-6]$/.test(tagName(node)) || hasClassMatching(node, SECTION_HEADING_CLASS)
}

function isSectionContainer(node) {
  const tag = tagName(node)
  return tag === 'section' || tag === 'resourcesection' || CARDS.has(tag) || hasClassMatching(node, SECTION_CONTAINER_CLASS)
}

function checkSectionHeading(node, ancestors, report, includeLegacyHeadings) {
  const tag = tagName(node)
  const parent = ancestors.at(-1)
  const slot = directive(node, 'slot')?.arg
  const name = slotName(node) ?? stringLiteral(slot?.ast)
  const sectionSlot = tagName(parent) === 'resourcesection' ? name : undefined
  const flag = (part, offender = compactSource(part)) => report(SECTION_TITLE_RULE, offender, part)

  function checkContent(part, inActions) {
    const partTag = tagName(part)
    if (partTag === 'resourcefieldhelp') return
    if (HEADING_DATA.has(partTag) || hasClassMatching(part, SECTION_NUMBER_CLASS) || hasClassMatching(part, HEADING_DATA_CLASS)) {
      flag(part, openingTag(part))
      return
    }
    if (inActions && (HEADING_ACTIONS.has(partTag) || part.props?.some(prop => ['to', 'href'].includes(propName(prop))
      || (prop.type === NodeTypes.DIRECTIVE && prop.name === 'on' && prop.arg?.content === 'click')))) return

    if (inActions && part.type === NodeTypes.ELEMENT && part.children.length
      && part.children.every(child => [NodeTypes.TEXT, NodeTypes.INTERPOLATION].includes(child.type))) {
      flag(part)
      return
    }
    const text = part.type === NodeTypes.TEXT && part.content.trim()
    if ((text && (inActions || impureHeadingText(text)))
      || (part.type === NodeTypes.INTERPOLATION && (inActions || includesHeadingData(part.content.ast)))) {
      flag(part)
      return
    }
    for (const child of part.children ?? []) checkContent(child, inActions)
  }

  if (sectionSlot === 'title-extra' || (tag === 'resourcesection' && name === 'title-extra')) {
    flag(node)
  }
  if (tag === 'resourcesection') {
    for (const prop of node.props.filter(prop => propName(prop) === 'title')) {
      const title = explicitValue(prop)
      if ((title && impureHeadingText(title)) || includesHeadingData(prop.exp?.ast)) {
        flag(prop)
      }
    }
  }
  if (sectionSlot === 'title' || sectionSlot === 'actions') {
    for (const child of node.children) checkContent(child, sectionSlot === 'actions')
  }
  if (!includeLegacyHeadings) return

  if (isHeadingNode(node) && (hasClassMatching(node, SECTION_HEADING_CLASS) || hasClassMatching(node, SECTION_CONTAINER_CLASS)
    || ancestors.some(isSectionContainer))) {
    for (const child of node.children) checkContent(child, false)
  } else if ((hasClassMatching(node, SECTION_NUMBER_CLASS) || HEADING_DATA.has(tag) || hasClassMatching(node, HEADING_DATA_CLASS))
    && ancestors.some((parent, index) => hasClassMatching(parent, SECTION_HEADER_CLASS)
      || (tagName(parent) === 'header' && isSectionContainer(ancestors[index - 1])))
    && !ancestors.some(isHeadingNode)) {
    // 旧分块的序号与徽标也可能和 h3 并排放在头部容器内。
    flag(node, openingTag(node))
  }
}

function inspectTemplate(source, file, { includeLegacyHeadings = true } = {}) {
  const { descriptor, errors } = parse(source, { filename: file })
  const violations = errors.map(error => ({
    file,
    rule: 'template-parse',
    offender: error.message ?? error,
    line: error.loc?.start.line ?? 1,
  }))
  const { template } = descriptor
  if (!template) return violations
  if (!template.ast || template.src) {
    violations.push({ file, rule: 'template-parse', offender: 'Expected an inline Vue template', line: template.loc.start.line })
    return violations
  }

  function report(rule, offender, node) {
    violations.push({ file, rule, offender, line: node.loc.start.line })
  }

  const alertsByView = new Map()

  function checkAlert(node, ancestors, branches, view) {
    const withinView = view === template.ast ? ancestors : ancestors.slice(ancestors.indexOf(view))
    const shellIndex = withinView.findLastIndex(parent => ALERT_SHELLS.has(tagName(parent)))
    const inAlertSlot = shellIndex >= 0 && slotName(withinView[shellIndex + 1]) === 'alert'
    const inContent = withinView.some(parent => DATA_TABLES.has(tagName(parent)) || CARDS.has(tagName(parent)))
    const repeated = [...withinView.slice(1), node].some(parent => directive(parent, 'for'))
    const earlierAlerts = alertsByView.get(view) ?? []
    if (inContent || shellIndex >= 0 && !inAlertSlot || repeated
      || earlierAlerts.some(earlier => canCoexist(earlier, branches))) {
      report(FEEDBACK_RULE, openingTag(node), node)
    }
    earlierAlerts.push(branches)
    alertsByView.set(view, earlierAlerts)
  }

  function checkCopy(value, offender, node) {
    if (typeof value !== 'string') return
    for (const [marker] of value.matchAll(REQUIRED_COPY)) {
      report('manual-required-copy', `${offender} [${marker}]`, node)
    }
  }

  function checkExpressionCopy(expression, offender, node) {
    if (!expression) return
    walk(expression, {
      enter(part) {
        if (part.type === 'StringLiteral') checkCopy(part.value, offender, node)
        if (part.type === 'TemplateElement') checkCopy(part.value.cooked, offender, node)
      },
    })
  }

  function visit(node, ancestors = [], branches = new Map(), view = template.ast, inOverlay = false) {
    if (node.type === NodeTypes.TEXT) {
      checkCopy(node.content, `text ${JSON.stringify(node.content.trim())}`, node)
    }
    if (node.type === NodeTypes.INTERPOLATION) {
      checkExpressionCopy(node.content.ast, node.loc.source, node)
    }
    if (node.type === NodeTypes.ELEMENT) {
      const tag = tagName(node)
      if (MODALS.has(tag)) view = node
      // 筛选栏可以出现在抽屉里。内嵌弹层重新建立自己的表单作用域。
      if (tag === 'resourceoverlay') inOverlay = true
      if (tag === 'resourcefilterbar') inOverlay = false

      const withinView = view === template.ast ? ancestors : ancestors.slice(ancestors.indexOf(view))
      if ((tag === 'tbutton' || node.tag === 'Button') && isDataContent(withinView)
        && node.props.some(prop => propName(prop) === 'variant'
          && (explicitValue(prop) === 'text' || someExpressionResult(prop.exp?.ast, value => stringLiteral(value) === 'text')))
        && linksToEntity(node)) {
        report(TEXT_BUTTON_RULE, openingTag(node), node)
      }
      if (tag === 'feedbackalert') checkAlert(node, ancestors, branches, view)
      checkSectionHeading(node, ancestors, report, includeLegacyHeadings)

      if (NATIVE_CONTROLS.has(node.tag)) {
        const types = node.props.filter(prop => propName(prop)?.toLowerCase() === 'type')
        if (tag !== 'input' || !hasExplicitValue(types, value => value?.toLowerCase() === 'file')) {
          report('native-control', controlOffender(node, types), node)
        }
      }
      if (tag === 'tinputnumber') {
        const themes = node.props.filter(prop => propName(prop) === 'theme')
        if (!hasExplicitValue(themes, value => value === 'normal')) {
          report('number-theme-normal', controlOffender(node, themes), node)
        }
      }

      for (const prop of node.props) {
        const offender = `${node.tag} ${prop.loc.source}`
        if (inOverlay && propName(prop) === 'class'
          && (hasFieldClass(explicitValue(prop)) || bindsFieldClass(prop.exp?.ast))) {
          const label = node.children.find(child => child.type === NodeTypes.ELEMENT)
          report('overlay-filter-field', label ? `${offender} ${label.loc.source}` : offender, prop)
        }
        if (prop.type === NodeTypes.ATTRIBUTE) checkCopy(prop.value?.content, offender, prop)
        if (boundProp(prop)) checkExpressionCopy(prop.exp?.ast, offender, prop)
      }
    }
    visitBranches(node.children, branches, (child, childBranches) =>
      visit(child, [...ancestors, node], childBranches, view, inOverlay))
  }

  visit(template.ast)
  return violations
}

function offenders(template, rule, options) {
  return inspectTemplate(`<template>\n${template}\n</template>`, 'fixture.vue', options)
    .filter(violation => violation.rule === rule)
    .map(violation => violation.line)
}

it('rejects raw text buttons used as entity links in table cells and descriptions', () => {
  expect(offenders(`
    <t-table>
      <template #account="{ row }">
        <t-button variant="text" @click.stop="viewAccount(row.id)">{{ row.name }}</t-button>
      </template>
    </t-table>
    <ResourceDescriptions>
      <t-descriptions-item label="关联作品">
        <Button :variant="'text'" @click="router.push(workPath(detail))">作品 {{ detail.work_id }}</Button>
      </t-descriptions-item>
    </ResourceDescriptions>
    <table><tbody><tr><td>
      <t-button :variant="compact ? 'text' : 'outline'" @click="openDetail(record)">关联记录</t-button>
    </td></tr></tbody></table>`, TEXT_BUTTON_RULE)).toEqual([5, 10, 14])
})

it('allows shared entity links, row actions and business commands in table content', () => {
  expect(offenders(`
    <t-table>
      <template #name="{ row }"><ResourceNameLink @click="viewAccount(row.id)">{{ row.name }}</ResourceNameLink></template>
      <template #operation="{ row }">
        <ResourceRowActions><t-button variant="text" @click="openDetail(row)">详情</t-button></ResourceRowActions>
      </template>
      <template #status="{ row }">
        <t-button variant="text" @click="configure(row)">配置</t-button>
        <t-button variant="text" @click="retry(row, action.key)">{{ action.label }}</t-button>
        <t-button variant="text" @click="importRows([row])">{{ failed.has(row.id) ? '重试入池' : '加入内容池' }}</t-button>
        <t-button variant="text" @click="showResources(row)">{{ inventory[row.id]?.as_of ? inventory[row.id].count : '—' }}</t-button>
        <t-button variant="text" @click="router.push(editPath(row))">编辑</t-button>
      </template>
      <template #empty><t-button variant="text" @click="reset">重置筛选</t-button></template>
    </t-table>
    <t-button variant="text" @click="openDetail(record)">详情</t-button>`, TEXT_BUTTON_RULE)).toEqual([])
})

it('reports alerts scattered inside a card and table even across wrappers', () => {
  expect(offenders(`
    <ResourcePageLayout>
      <ResourceCard><div><FeedbackAlert v-if="catalogError" :message="catalogError" /></div></ResourceCard>
      <t-table><template #empty><feedback-alert v-if="loadError" :message="loadError" /></template></t-table>
    </ResourcePageLayout>`, FEEDBACK_RULE)).toEqual([4, 5])
})

it('enforces one alert per shell and requires the shell-owned alert slot', () => {
  expect(offenders(`
    <ResourceDetailPage>
      <template #alert><FeedbackAlert v-if="firstError" :message="firstError" /></template>
      <FeedbackAlert v-if="otherError" :message="otherError" />
    </ResourceDetailPage>
    <ResourceOverlay>
      <template v-slot:alert>
        <FeedbackAlert v-if="saveError" :message="saveError" />
        <FeedbackAlert v-if="loadError" :message="loadError" />
      </template>
    </ResourceOverlay>`, FEEDBACK_RULE)).toEqual([5, 10])
})

it('allows mutually exclusive alerts and gives independent overlays their own scope', () => {
  expect(offenders(`
    <ResourcePageLayout v-if="list">
      <template #alert>
        <FeedbackAlert v-if="loadingError" :message="loadingError" />
        <!-- Vue ignores comments and whitespace between branches. -->
        <div v-else><FeedbackAlert v-if="accessError" :message="accessError" /></div>
      </template>
      <ResourceOverlay>
        <template #alert><FeedbackAlert :message="dialogError" /></template>
        <t-drawer><FeedbackAlert :message="drawerError" /></t-drawer>
      </ResourceOverlay>
    </ResourcePageLayout>
    <resource-detail-page v-else>
      <template #alert><feedback-alert :message="detailError" /></template>
    </resource-detail-page>`, FEEDBACK_RULE)).toEqual([])
})

it('checks simultaneous alerts in an unwrapped view and rejects a card slot masquerading as the page alert slot', () => {
  expect(offenders(`
    <section>
      <FeedbackAlert v-if="readError" :message="readError" />
      <div v-if="!saving"><FeedbackAlert v-if="writeError" :message="writeError" /></div>
    </section>
    <ResourceOverlay>
      <ResourceCard><template #alert><FeedbackAlert :message="dialogError" /></template></ResourceCard>
    </ResourceOverlay>`, FEEDBACK_RULE)).toEqual([5, 8])
})

it('rejects alerts duplicated by a loop even when the component has one alert node', () => {
  expect(offenders(`
    <ResourceEditorPage>
      <template #alert>
        <div v-for="error in errors" :key="error"><FeedbackAlert :message="error" /></div>
      </template>
    </ResourceEditorPage>`, FEEDBACK_RULE)).toEqual([5])
})

it('rejects the retired ResourceSection title-extra slot regardless of content', () => {
  expect(offenders(`
    <ResourceSection title="发布进度">
      <template #title-extra><ResourceStatusBadge label="发布中" /></template>
    </ResourceSection>
    <resource-section title="发布进度">
      <template v-slot:title-extra><t-button @click="refresh">刷新</t-button></template>
    </resource-section>
    <ResourceSection title="发布进度"><template #title-extra /></ResourceSection>`, SECTION_TITLE_RULE)).toEqual([4, 7, 9])
})

it('rejects status, field values and decorative numbers in ResourceSection heading content', () => {
  expect(offenders(`
    <ResourceSection :title="\`关联窗口 · \${windows.length} 个\`" />
    <ResourceSection :title="'发布进度 ' + batch.status" />
    <ResourceSection title="01 发布进度" />
    <ResourceSection title="批次信息 · ID 42" />
    <ResourceSection title="发布进度">
      <template #actions>
        <ResourceStatusBadge label="发布中" />
        <span>批次 {{ batch.id }}</span>
        <t-button @click="refresh">刷新</t-button>
      </template>
    </ResourceSection>`, SECTION_TITLE_RULE)).toEqual([3, 4, 5, 6, 9, 10])
})

it('recognizes a dynamic field appended with an explicit title separator', () => {
  expect(offenders(`
    <ResourceSection :title="'资源清单 · ' + selectedName" />
    <ResourceSection :title="\`发布进度：\${currentLabel}\`" />`, SECTION_TITLE_RULE)).toEqual([3, 4])
})

it('recognizes decorations beside and inside legacy section headings', () => {
  expect(offenders(`
    <section class="quick-block"><h3><span>01</span>选择资源</h3></section>
    <section class="batch-section">
      <header class="batch-section-head">
        <div><span class="batch-number">{{ number }}</span><h3>{{ title }}</h3></div>
        <ResourceStatusBadge label="处理中" />
      </header>
    </section>
    <div class="inventory-section-title">资源清单 <t-tag>处理中</t-tag></div>
    <ResourceCard><h3>最近发布 <span>共 {{ records.length }} 条</span></h3></ResourceCard>`, SECTION_TITLE_RULE)).toEqual([3, 6, 7, 10, 11])
})

it('allows plain dynamic titles, help, business actions and fields in the section body', () => {
  expect(offenders(`
    <ResourceSection :title="wizardSteps[step].title" description="本步只设置发布时间">
      <template #actions>
        <div><t-button @click="refresh">重试 {{ failedCount }} 项</t-button></div>
        <PublicationContentGenerator @adopt="adopt" />
        <ReplicationPublicationLink :to="links.batch">发布批次 {{ batch.id }}</ReplicationPublicationLink>
      </template>
      <ResourceDescriptions>
        <t-descriptions-item label="状态"><ResourceStatusBadge label="发布中" /></t-descriptions-item>
      </ResourceDescriptions>
      <p>批次 ID {{ batch.id }}</p>
    </ResourceSection>
    <ResourceSection :title="locked ? '历史异常结果' : '待处理任务'" />
    <ResourceSection :title="\`\${platform}统一配置\`" />
    <section><h3>24 小时播放趋势 <ResourceFieldHelp label="播放趋势" content="统计公开作品" /></h3></section>
    <div class="sync-result-heading"><h3>同步完成，{{ profiles.length }} 个窗口待处理</h3></div>
    <ResourceWizardSteps :steps="wizardSteps" :current="step" />
    <div class="section-body"><span>{{ number }}</span></div>
    <OtherComponent><template #title-extra>该组件自己的槽位</template></OtherComponent>`, SECTION_TITLE_RULE)).toEqual([])
})

it('audits real ResourceSection slots in prototypes without treating mock headings as sections', () => {
  expect(offenders(`
    <div class="ops-section-heading"><ResourceStatusBadge label="发布中" /></div>
    <ResourceSection title="发布任务"><template #title-extra>未提交</template></ResourceSection>`,
  SECTION_TITLE_RULE, { includeLegacyHeadings: false })).toEqual([4])
})

it('enforces UI standards and checks ResourceSection headings in prototypes', () => {
  const roots = ['modules', 'apps'].map(dir => vueFiles(join(SRC, dir)).sort())
  expect(roots.every(files => files.length > 0), 'Expected Vue files in both src/modules and src/apps').toBe(true)
  const common = vueFiles(COMMON, new Set()).sort()
  expect(common.length, 'Expected Vue files in example/common').toBeGreaterThan(0)
  const templates = roots.flat().map(path => [path, relative(SRC, path).split(sep).join('/')])
  for (const path of common) {
    templates.push([path, `example/common/${relative(COMMON, path).split(sep).join('/')}`])
  }
  for (const path of vueFiles(PROTO, new Set()).sort()) {
    templates.push([path, `example/proto/${relative(PROTO, path).split(sep).join('/')}`, SECTION_TITLE_RULE])
  }

  const exceptions = new Map()
  for (const entry of LEGACY_ALLOWLIST) {
    const [file, rule] = entry
    expect(file, 'Only legacy app and module templates may have exceptions').toMatch(/^(apps|modules)\//)
    expect(file, 'Managed modules must pass without legacy exceptions').not.toMatch(MANAGED_MODULE)
    expect(rule, 'Uninspected templates cannot be exempted').not.toBe('template-parse')
    const key = JSON.stringify(entry)
    exceptions.set(key, (exceptions.get(key) ?? 0) + 1)
  }

  const failures = []
  for (const [path, file, onlyRule] of templates) {
    const violations = inspectTemplate(readFileSync(path, 'utf8'), file, { includeLegacyHeadings: !onlyRule })
    for (const { rule, offender, line } of violations) {
      if (onlyRule && rule !== onlyRule) continue
      const key = JSON.stringify([file, rule, offender])
      const remaining = exceptions.get(key) ?? 0
      if (remaining === 0) failures.push(`${file}:${line} [${rule}] ${offender}`)
      else exceptions.set(key, remaining - 1)
    }
  }
  for (const [entry, remaining] of exceptions) {
    if (remaining > 0) failures.push(`Remove ${remaining} stale legacy exception(s) for ${entry}`)
  }

  expect(failures.join('\n'), 'Cloud UI standards violations').toBe('')
})
