import { readFileSync, readdirSync } from 'node:fs'
import { join, relative, sep } from 'node:path'
import { fileURLToPath } from 'node:url'
import { NodeTypes } from '@vue/compiler-dom'
import { parse, walk } from 'vue/compiler-sfc'
import { expect, it } from 'vitest'

const SRC = fileURLToPath(new URL('../../', import.meta.url))
const MANAGED_MODULE = /^modules\/(?:publication|interaction|work)\//
const EXCLUDED_DIRECTORIES = new Set(['example', 'generated'])
const NATIVE_CONTROLS = new Set(['input', 'select', 'textarea', 'details'])
const FIELD_CLASS = 'wt-filter-field'
const REQUIRED_COPY = /（(?:必填|选填|非必填)）/g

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
]

function vueFiles(dir) {
  return readdirSync(dir, { withFileTypes: true }).flatMap(entry => {
    const path = join(dir, entry.name)
    if (entry.isDirectory() && !EXCLUDED_DIRECTORIES.has(entry.name)) return vueFiles(path)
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
  const expression = prop.exp?.ast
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

function inspectTemplate(source, file) {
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

  function visit(node, inOverlay = false) {
    if (node.type === NodeTypes.TEXT) {
      checkCopy(node.content, `text ${JSON.stringify(node.content.trim())}`, node)
    }
    if (node.type === NodeTypes.INTERPOLATION) {
      checkExpressionCopy(node.content.ast, node.loc.source, node)
    }
    if (node.type === NodeTypes.ELEMENT) {
      const tag = node.tag.toLowerCase()
      // 筛选栏可以出现在抽屉里。内嵌弹层重新建立自己的表单作用域。
      if (tag === 'resourceoverlay' || tag === 'resource-overlay') inOverlay = true
      if (tag === 'resourcefilterbar' || tag === 'resource-filter-bar') inOverlay = false

      if (NATIVE_CONTROLS.has(node.tag)) {
        const types = node.props.filter(prop => propName(prop)?.toLowerCase() === 'type')
        if (tag !== 'input' || !hasExplicitValue(types, value => value?.toLowerCase() === 'file')) {
          report('native-control', controlOffender(node, types), node)
        }
      }
      if (tag === 't-input-number' || tag === 'tinputnumber') {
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
    for (const child of node.children ?? []) visit(child, inOverlay)
  }

  visit(template.ast)
  return violations
}

it('enforces the UI standards in all module and app templates', () => {
  const roots = ['modules', 'apps'].map(dir => vueFiles(join(SRC, dir)).sort())
  expect(roots.every(files => files.length > 0), 'Expected Vue files in both src/modules and src/apps').toBe(true)

  const exceptions = new Map()
  for (const entry of LEGACY_ALLOWLIST) {
    const [file, rule] = entry
    expect(file, 'Managed modules must pass without legacy exceptions').not.toMatch(MANAGED_MODULE)
    expect(rule, 'Uninspected templates cannot be exempted').not.toBe('template-parse')
    const key = JSON.stringify(entry)
    exceptions.set(key, (exceptions.get(key) ?? 0) + 1)
  }

  const failures = []
  for (const path of roots.flat()) {
    const file = relative(SRC, path).split(sep).join('/')
    for (const { rule, offender, line } of inspectTemplate(readFileSync(path, 'utf8'), file)) {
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
