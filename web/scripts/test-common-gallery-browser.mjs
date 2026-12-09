import assert from 'node:assert/strict'
import { mkdtemp, readFile, rm, writeFile } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'
import { chromium } from 'playwright'
import { createServer } from 'vite'
import { commonGalleryPath } from '../example/common/routes.js'
import { assertOverlayClosed, auditPageUI } from './lib/uiAudit.mjs'

const screenshots = '/tmp/wt-walkthrough'
const screenshotsTaken = []
const cacheDir = await mkdtemp(join(tmpdir(), 'wt-common-gallery-'))
let server
let browser

async function audit(page, name) {
  const path = await auditPageUI(page, { name: `common-${name}`, screenshotDir: screenshots })
  screenshotsTaken.push([name, path])
  console.log(`PASS ${path}`)
}

async function style(locator, property, expected) {
  assert.equal(await locator.evaluate((element, name) => getComputedStyle(element)[name], property), expected,
    `${locator} ${property}`)
}

async function hoverBackground(locator, expected) {
  await locator.hover()
  const element = await locator.elementHandle()
  try {
    await locator.page().waitForFunction(
      ({ element, expected }) => getComputedStyle(element).backgroundColor === expected,
      { element, expected },
      { timeout: 3000 },
    )
  } finally {
    await element.dispose()
  }
}

async function typography(locator, { size, weight, lineHeight, color }) {
  await style(locator, 'fontSize', `${size}px`)
  await style(locator, 'fontWeight', String(weight))
  if (lineHeight) await style(locator, 'lineHeight', `${lineHeight}px`)
  if (color) await style(locator, 'color', color)
}

async function sectionHeading(section, title) {
  const heading = section.getByRole('heading', { level: 3, name: title, exact: true })
  assert.equal(await heading.innerText(), title)
  await typography(heading, { size: 16, weight: 500, lineHeight: 24 })
  const mark = await heading.evaluate(element => {
    const { width, height, backgroundColor } = getComputedStyle(element, '::before')
    return { width, height, backgroundColor }
  })
  assert.deepEqual(mark, { width: '3px', height: '14px', backgroundColor: 'rgb(0, 82, 217)' })
}

async function expectWidth(locator, width) {
  const element = await locator.elementHandle()
  try {
    await locator.page().waitForFunction(
      ({ element, width }) => Math.round(element.getBoundingClientRect().width) === width,
      { element, width },
      { timeout: 3000 },
    )
  } finally {
    await element.dispose()
  }
}

async function writeIndex() {
  const indexPath = join(screenshots, 'index.md')
  let previous
  try {
    previous = await readFile(indexPath, 'utf-8')
  } catch (error) {
    if (error.code !== 'ENOENT') throw error
    previous = '# 受控走查截图\n'
  }
  const heading = /^## 公共组件画廊$/m
  const start = previous.search(heading)
  const lines = [
    '## 公共组件画廊',
    '',
    `本轮共 ${screenshotsTaken.length} 张，使用本地演示数据。`,
    '',
    ...screenshotsTaken.map(([name, path]) => `- [common-${name}](${path})`),
    '',
  ].join('\n')
  if (start === -1) {
    await writeFile(indexPath, `${previous.trimEnd()}\n\n${lines}`)
    return
  }
  const nextSection = previous.slice(start + 1).search(/^## /m)
  const remainder = nextSection === -1 ? '' : `\n${previous.slice(start + 1 + nextSection)}`
  await writeFile(indexPath, `${previous.slice(0, start)}${lines}${remainder}`)
}

async function walkthrough(page, base) {
  const scene = name => page.getByRole('navigation', { name: '画廊场景' }).getByRole('link', { name, exact: true })
  const button = (name, root = page) => root.getByRole('button', { name, exact: true })
  const overlay = name => page.getByRole('dialog', { name, exact: true })

  await page.goto(`${base}/example/`)
  await page.getByRole('link', { name: '公共组件画廊', exact: true }).click()
  await page.waitForURL(`${base}${commonGalleryPath}/`)
  await page.getByTestId('foundations-scene').waitFor()
  const entity = page.getByTestId('foundations-detail')
  await style(entity, 'fontWeight', '400')
  await style(entity, 'paddingLeft', '0px')
  await style(entity, 'paddingRight', '0px')
  await style(entity, 'color', 'rgb(0, 82, 217)')
  await style(button('管理列表'), 'backgroundColor', 'rgb(242, 244, 247)')
  for (const [name, border] of [['表单示例', 'solid'], ['添加分类', 'dashed']]) {
    const action = button(name)
    await style(action, 'color', 'rgb(0, 82, 217)')
    await style(action, 'borderTopColor', 'rgb(0, 82, 217)')
    await style(action, 'borderTopStyle', border)
    assert.notEqual(await action.evaluate(element => getComputedStyle(element).backgroundColor), 'rgb(0, 82, 217)')
  }
  const standaloneDelete = page.getByTestId('foundations-delete')
  await style(standaloneDelete, 'color', 'rgb(213, 73, 65)')
  await style(standaloneDelete, 'backgroundColor', 'rgb(255, 240, 237)')
  await hoverBackground(standaloneDelete, 'rgb(255, 226, 220)')
  await audit(page, 'foundations')

  await page.getByTestId('foundations-dialog').click()
  const titleDialog = overlay('弹窗标题')
  await titleDialog.waitFor()
  await typography(titleDialog.locator('.t-dialog__header-content'), { size: 16, weight: 500, lineHeight: 24 })
  await expectWidth(titleDialog, 560)
  const dialogHeader = titleDialog.locator('.t-dialog__header')
  const dialogBody = titleDialog.locator('.t-dialog__body')
  const dialogFooter = titleDialog.locator('.t-dialog__footer')
  await style(titleDialog, 'borderRadius', '10px')
  await style(dialogHeader, 'height', '52px')
  await style(dialogHeader, 'padding', '0px 20px')
  await style(dialogHeader, 'borderBottomColor', 'rgb(240, 242, 245)')
  await style(dialogBody, 'padding', '20px')
  await style(dialogBody, 'backgroundColor', 'rgb(255, 255, 255)')
  await style(dialogFooter, 'padding', '12px 20px')
  await style(dialogFooter, 'backgroundColor', 'rgb(250, 251, 252)')
  await style(dialogFooter, 'borderTopColor', 'rgb(240, 242, 245)')
  const [titleBox, closeBox] = await Promise.all([
    dialogHeader.locator('.t-dialog__header-content').boundingBox(),
    button('关闭弹窗标题', titleDialog).boundingBox(),
  ])
  assert.ok(Math.abs(titleBox.y + titleBox.height / 2 - closeBox.y - closeBox.height / 2) <= 1)
  await audit(page, 'foundations-dialog')
  await page.keyboard.press('Escape')
  await titleDialog.waitFor({ state: 'hidden' })

  await page.getByTestId('foundations-delete').click()
  const confirm = page.locator('.resource-feedback-dialog').filter({ hasText: '删除分类' })
  await typography(confirm.locator('.t-dialog__header-content'), { size: 16, weight: 500, lineHeight: 24 })
  await button('取消', confirm).click()
  await confirm.waitFor({ state: 'hidden' })

  await scene('管理列表').click()
  await page.getByTestId('management-scene').waitFor()
  const keyword = page.getByTestId('management-keyword').locator('input')
  const table = page.getByTestId('management-table')
  const selection = page.getByTestId('management-selection')
  const pagination = page.getByTestId('management-pagination')
  const dataState = page.getByTestId('management-data-state')
  const tableViewport = table.locator('.t-table__content')
  const row = id => page.getByTestId(`management-row-${id}`)
  const detailLink = id => page.getByTestId(`management-detail-${id}`)
  const previewLink = page.getByTestId('management-preview-101')
  const preview = overlay('账号速览')
  await detailLink(101).waitFor()
  const tableTypography = { size: 13, weight: 400, lineHeight: 22, color: 'rgb(101, 113, 132)' }
  const column = table.getByRole('columnheader', { name: '批次名称', exact: true })
  await typography(column, tableTypography)
  await typography(column.getByText('批次名称', { exact: true }), tableTypography)
  await typography(page.locator('.wt-filter-field__label').getByText('关键词', { exact: true }), tableTypography)
  await style(previewLink, 'backgroundColor', 'rgb(242, 244, 247)')
  const panel = page.locator('.resource-list-panel')
  const [panelBox, tableBox, paginationBox] = await Promise.all([
    panel.boundingBox(), table.boundingBox(), pagination.boundingBox(),
  ])
  assert.equal(tableBox.x, panelBox.x + 1)
  assert.equal(tableBox.width, panelBox.width - 2)
  assert.equal(paginationBox.y + paginationBox.height, panelBox.y + panelBox.height - 1)
  await style(table, 'borderWidth', '0px')
  await style(table, 'borderRadius', '0px')
  await style(column, 'borderTopWidth', '0px')
  await style(panel.locator('.resource-filter-bar'), 'borderBottomWidth', '0px')
  await style(pagination, 'borderTopWidth', '1px')
  await audit(page, 'management')
  const rowDelete = button('删除', row(102))
  await style(rowDelete, 'color', 'rgb(213, 73, 65)')
  await style(rowDelete, 'backgroundColor', 'rgba(0, 0, 0, 0)')
  await hoverBackground(rowDelete, 'rgb(255, 240, 237)')
  await previewLink.hover()
  await page.waitForFunction(() => getComputedStyle(document.querySelector('[data-testid="management-preview-101"]')).backgroundColor === 'rgb(238, 244, 255)')
  await previewLink.click()
  await preview.waitFor()
  assert.equal(new URL(page.url()).searchParams.get('scene'), 'management')
  await preview.getByText('星河游戏社', { exact: true }).waitFor()
  await audit(page, 'entity-preview')
  await button('关闭', preview).click()
  await preview.waitFor({ state: 'hidden' })

  await page.getByTestId('management-more-101').click()
  await page.getByText('发布记录', { exact: true }).click()
  const records = overlay('发布记录')
  await button('关闭', records).click()
  await records.waitFor({ state: 'hidden' })

  const advanced = page.getByTestId('management-advanced-toggle').getByRole('button')
  await advanced.click()
  assert.equal(await advanced.getAttribute('aria-expanded'), 'true')
  await page.getByTestId('management-category').waitFor()
  await pagination.locator('.t-pagination__select').click()
  for (const size of [10, 20, 50]) await page.getByText(`${size} 条/页`, { exact: true }).last().waitFor()
  await page.keyboard.press('Escape')
  assert.equal(await pagination.locator('.t-pagination__jump').count(), 0)
  await pagination.getByText('2', { exact: true }).click()
  await detailLink(111).waitFor()
  await row(111).locator('.t-checkbox').click()
  await selection.waitFor()
  const batchDelete = button('批量删除', selection)
  await style(batchDelete, 'color', 'rgb(213, 73, 65)')
  await style(batchDelete, 'backgroundColor', 'rgb(255, 240, 237)')
  await hoverBackground(batchDelete, 'rgb(255, 226, 220)')
  await audit(page, 'management-selection')

  await detailLink(111).click()
  await page.waitForURL(url => url.searchParams.get('scene') === 'detail' && url.searchParams.get('id') === '111')
  const detail = page.locator('.resource-detail-page')
  await detail.waitFor()
  const heading = detail.locator('.resource-detail-page__heading')
  assert.equal(await heading.innerText(), '发布批次详情')
  assert.equal(await heading.getByRole('heading', { level: 1 }).count(), 1)
  const content = detail.locator('.resource-detail-page__content')
  assert.equal(await content.locator(':scope > :not(.resource-card)').count(), 0)
  const cards = content.locator(':scope > .resource-card')
  assert.equal(await cards.count(), 2)
  const progress = cards.last().getByRole('region', { name: '发布进度', exact: true })
  await sectionHeading(progress, '发布进度')
  const metrics = await progress.locator('.resource-stat-card').all()
  assert.equal(metrics.length, 3)
  for (const metric of metrics) {
    await style(metric, 'backgroundColor', 'rgb(246, 248, 251)')
  }
  const tasks = cards.last().getByRole('region', { name: '发布任务', exact: true })
  await sectionHeading(tasks, '发布任务')
  const [progressBox, tasksBox] = await Promise.all([progress.boundingBox(), tasks.boundingBox()])
  assert.equal(tasksBox.y - progressBox.y - progressBox.height, 24)
  const basicsCard = cards.first()
  const basics = basicsCard.getByRole('region', { name: '基础与发布配置', exact: true })
  await sectionHeading(basics, '基础与发布配置')
  assert.equal(await basics.locator('.resource-section__body .resource-status-badge').innerText(), '已完成')
  assert.equal(await progress.getByText('已完成', { exact: true }).count(), 0)
  await basics.getByText('赛季玩法解读', { exact: true }).waitFor()
  await typography(basics.locator('.t-descriptions__label').first(), {
    size: 14, weight: 400, color: 'rgb(101, 113, 132)',
  })
  await typography(basics.locator('.t-descriptions__content').first(), {
    size: 14, weight: 400, color: 'rgb(38, 52, 73)',
  })
  const footer = detail.locator('footer[aria-label="页面操作"]')
  await button('返回', footer).waitFor()
  assert.equal((await footer.innerText()).replace(/\s+/g, ' ').trim(), '返回 编辑')
  const footerBox = await footer.boundingBox()
  assert.ok(footerBox.y > 500 && footerBox.y + footerBox.height <= 1001)
  await style(button('返回', footer), 'backgroundColor', 'rgb(242, 244, 247)')
  await style(detail.locator('.t-descriptions__label').first(), 'whiteSpace', 'nowrap')
  await audit(page, 'detail')
  const descriptions = basics.locator('.resource-descriptions[data-columns="2"]')
  await descriptions.locator('td[colspan="3"]').getByText('赛季玩法解读', { exact: true }).waitFor()
  assert.ok(await descriptions.locator('tr > td:nth-child(4)').count())
  const recordInfo = basicsCard.locator('.resource-audit-strip[aria-label="记录信息"]')
  await recordInfo.scrollIntoViewIfNeeded()
  await style(recordInfo, 'backgroundColor', 'rgb(246, 248, 251)')
  await style(recordInfo, 'padding', '10px 16px')
  await typography(recordInfo, { size: 12, weight: 400, color: 'rgb(101, 113, 132)' })
  assert.equal(await basicsCard.getByRole('heading', { name: '记录信息' }).count(), 0)
  const auditLabels = await recordInfo.locator('dt').evaluateAll(labels => labels.map(label => ({
    text: label.textContent, top: label.getBoundingClientRect().top, valueTop: label.nextElementSibling.getBoundingClientRect().top,
  })))
  assert.deepEqual(auditLabels.map(label => label.text), ['创建人', '创建时间', '最近更新'])
  assert.ok(auditLabels.every(label => label.top === auditLabels[0].top && label.top === label.valueTop))
  await audit(page, 'detail-record-info')
  await page.setViewportSize({ width: 390, height: 844 })
  await descriptions.waitFor()
  assert.equal(await page.evaluate(() => document.documentElement.scrollWidth), 390)
  assert.ok(await descriptions.locator('.t-descriptions__label').evaluateAll(labels => labels.every(
    label => label.scrollWidth <= label.clientWidth + 1,
  )))
  await audit(page, 'detail-390')
  await recordInfo.press('ArrowRight')
  await page.waitForFunction(() => document.querySelector('.resource-audit-strip').scrollLeft > 0)
  await page.setViewportSize({ width: 1440, height: 1000 })
  const copyId = button('复制批次 ID 111', basics)
  await copyId.click()
  assert.equal(await page.evaluate(() => navigator.clipboard.readText()), '111')
  const accountLink = button('北岸攻略站', basics)
  const detailURL = page.url()
  await accountLink.click()
  const detailPreview = overlay('账号速览')
  await detailPreview.getByText('北岸攻略站', { exact: true }).waitFor()
  assert.equal(page.url(), detailURL)
  await audit(page, 'detail-account-preview')
  await button('关闭', detailPreview).click()
  await detailPreview.waitFor({ state: 'hidden' })
  await button('返回', footer).click()
  await row(111).waitFor()
  await selection.waitFor()
  assert.equal(await row(111).getByRole('checkbox').isChecked(), true)
  assert.equal(await advanced.getAttribute('aria-expanded'), 'true')
  await detailLink(119).scrollIntoViewIfNeeded()
  const scrollBefore = await tableViewport.evaluate(element => element.scrollTop)
  assert.ok(scrollBefore > 0)
  await detailLink(119).click()
  await detail.waitFor()
  await page.goBack()
  await row(111).waitFor()
  assert.equal(await tableViewport.evaluate(element => element.scrollTop), scrollBefore)
  assert.equal(await row(111).getByRole('checkbox').isChecked(), true)

  await keyword.fill('没有匹配的批次')
  await page.getByTestId('management-search').click()
  const filteredEmpty = page.getByTestId('management-empty-filtered-empty')
  await filteredEmpty.waitFor()
  await audit(page, 'management-filtered-empty')
  await button('重置筛选', filteredEmpty).click()
  await table.waitFor()
  assert.equal(await keyword.inputValue(), '')
  for (const [state, label, actions] of [
    ['empty', '无数据', 0],
    ['error', '加载失败', 1],
    ['forbidden', '无权限', 0],
  ]) {
    await dataState.click()
    await page.locator('.t-select-option').getByText(label, { exact: true }).click()
    const empty = page.getByTestId(`management-empty-${state}`)
    await empty.waitFor()
    assert.equal(await empty.getByRole('button').count(), actions)
    assert.equal(await page.getByTestId('management-create').count(), state === 'forbidden' ? 0 : 1)
    await audit(page, `management-${state}`)
    if (state === 'error') {
      await button('重试', empty).click()
      await table.waitFor()
    }
  }
  await dataState.click()
  await page.locator('.t-select-option').getByText('有数据', { exact: true }).click()
  await table.waitFor()
  await page.setViewportSize({ width: 1024, height: 900 })
  await table.getByRole('columnheader', { name: '最近更新', exact: true }).waitFor({ state: 'hidden' })
  assert.equal(await tableViewport.evaluate(element => element.scrollWidth <= element.clientWidth + 1), true)
  await audit(page, 'management-1024')
  await page.setViewportSize({ width: 1440, height: 1000 })
  await detailLink(104).click()
  await page.getByTestId('detail-task-failure').getByText('发布账号授权已过期').waitFor()
  await audit(page, 'detail-failed')

  await scene('表单与选择器').click()
  await button('新增发布计划').waitFor()
  await audit(page, 'forms')
  await button('新增发布计划').click()
  const plan = overlay('新增发布计划')
  await plan.waitFor()
  await typography(plan.locator('.t-form__label').first(), {
    size: 14, weight: 400, lineHeight: 22, color: 'rgb(38, 52, 73)',
  })
  await expectWidth(plan, 560)
  await button('保存', plan).click()
  const planName = plan.getByRole('textbox', { name: '计划名称', exact: true })
  const fieldError = plan.getByText('请输入计划名称', { exact: true })
  await fieldError.waitFor()
  assert.equal(await planName.getAttribute('aria-describedby'), await fieldError.getAttribute('id'))
  await audit(page, 'forms-short-validation')
  await assertOverlayClosed(page, { name: 'common-forms-short', overlay: plan, close: () => button('取消', plan).click() })
  await button('新增发布计划').click()
  await planName.fill('走查发布计划')
  await button('保存', plan).click()
  await page.getByText('最近保存的计划：走查发布计划').waitFor()
  const planSaved = page.getByText('发布计划已保存', { exact: true })
  await planSaved.waitFor()
  await planSaved.waitFor({ state: 'hidden' })

  await button('配置发布规则').click()
  const rules = overlay('配置发布规则')
  await rules.waitFor()
  await typography(rules.locator('.t-drawer__header'), { size: 16, weight: 500, lineHeight: 24 })
  await expectWidth(rules, 800)
  await style(rules.locator('.t-drawer__header'), 'borderBottomColor', 'rgb(240, 242, 245)')
  await style(rules.locator('.t-drawer__footer'), 'borderTopColor', 'rgb(240, 242, 245)')
  await audit(page, 'forms-nested-drawer')
  await rules.getByRole('button', { name: /收起/ }).first().click()
  await rules.getByText('1 个时段 · 间隔 30 秒', { exact: true }).waitFor()
  await audit(page, 'forms-nested-collapsed')
  await button('取消', rules).click()
  await rules.waitFor({ state: 'hidden' })

  await button('选择素材').click()
  const picker = overlay('选择素材')
  await picker.waitFor()
  await expectWidth(picker, 960)
  await picker.getByRole('row').filter({ hasText: '活动封面' }).locator('.t-checkbox').click()
  await picker.getByText('已选 1 项').waitFor()
  await audit(page, 'forms-picker')
  await picker.getByRole('textbox', { name: '素材名称', exact: true }).fill('没有这个素材')
  await button('查询', picker).click()
  await button('重置筛选', picker).waitFor()
  await expectWidth(picker, 560)
  assert.equal(await picker.getByTestId('forms-picker-hidden-selection').innerText(), '活动封面')
  await audit(page, 'forms-picker-empty')
  await button('重置筛选', picker).click()
  await picker.getByRole('row').filter({ hasText: '活动封面' }).waitFor()
  await button('清空', picker).click()
  await picker.getByText('已选 0 项').waitFor()
  await picker.getByRole('row').filter({ hasText: '活动预告' }).locator('.t-checkbox').click()
  await button('确定', picker).click()
  await page.getByText('已选素材：活动预告').waitFor()

  const steps = detail.getByRole('region', { name: '配置步骤', exact: true })
  const wizardFooter = footer
  const wizardName = detail.getByRole('textbox', { name: '配置名称', exact: true })
  const wizardSavedState = page.getByTestId('forms-saved-wizard')
  async function wizardActions(...labels) {
    assert.deepEqual(await wizardFooter.getByRole('button').allTextContents(), labels)
    const [back, primary] = await Promise.all([
      button('返回', wizardFooter).boundingBox(),
      button(labels.at(-1), wizardFooter).boundingBox(),
    ])
    assert.ok(back.x + back.width < primary.x)
    assert.equal(await wizardFooter.locator('.t-button--theme-primary').count(), 1)
  }

  await button('配置发布向导').click()
  await wizardName.waitFor()
  await wizardActions('返回', '下一步')
  assert.equal(await steps.getByRole('button').count(), 0)
  assert.equal(await steps.getByText('确认配置', { exact: true }).getAttribute('aria-disabled'), 'true')
  const stepCard = await steps.boundingBox()
  const bodyCard = await detail.locator('.resource-detail-page__content > .resource-card').last().boundingBox()
  assert.equal(stepCard.x, bodyCard.x)
  assert.equal(stepCard.width, bodyCard.width)
  assert.ok(stepCard.height < 80 && stepCard.y + stepCard.height < bodyCard.y)
  await style(steps, 'backgroundColor', 'rgb(255, 255, 255)')
  await audit(page, 'forms-wizard-start')
  await button('下一步').click()
  await detail.getByText('请输入配置名称', { exact: true }).waitFor()
  assert.equal(await wizardName.getAttribute('aria-invalid'), 'true')
  await wizardName.fill('走查向导')
  await button('下一步').click()
  await sectionHeading(detail.getByRole('region', { name: '发布时间', exact: true }), '发布时间')
  await wizardActions('返回', '上一步', '下一步')
  const previous = button('基础信息', steps)
  await style(previous, 'cursor', 'pointer')
  await previous.press('Enter')
  await wizardName.waitFor()
  assert.equal(await wizardName.inputValue(), '走查向导')
  await button('下一步').click()
  await audit(page, 'forms-wizard')
  await page.setViewportSize({ width: 390, height: 844 })
  const compactProgress = steps.getByRole('progressbar', { name: '向导进度' })
  await compactProgress.waitFor()
  assert.equal(await compactProgress.getAttribute('aria-valuenow'), '2')
  assert.equal(await steps.locator('.t-steps-item__title').first().evaluate(
    element => getComputedStyle(element, '::after').display,
  ), 'none')
  assert.equal(await page.evaluate(() => document.documentElement.scrollWidth), 390)
  await audit(page, 'forms-wizard-390')
  await previous.click()
  await wizardName.waitFor()
  await page.setViewportSize({ width: 1440, height: 1000 })
  await button('下一步').click()
  await button('下一步').click()
  await detail.getByText('走查向导', { exact: true }).waitFor()
  await wizardActions('返回', '上一步', '保存草稿', '保存')
  await audit(page, 'forms-wizard-review')
  await button('保存草稿', wizardFooter).click()
  await page.getByText('草稿已保存', { exact: true }).waitFor()
  assert.equal(await overlay('保存成功').count(), 0)
  await button('返回', wizardFooter).click()
  await button('配置发布向导').waitFor()
  assert.equal(await wizardSavedState.count(), 0)
  await page.reload()
  await button('配置发布向导').click()
  assert.equal(await wizardName.inputValue(), '走查向导')
  await button('下一步').click()
  await button('下一步').click()
  await button('保存', detail).click()
  const publishPrompt = overlay('保存成功')
  await publishPrompt.waitFor()
  await expectWidth(publishPrompt, 560)
  assert.match(await wizardSavedState.innerText(), /走查向导 · 待发布/)
  assert.deepEqual(await publishPrompt.locator('.resource-overlay__footer button').allTextContents(), ['暂不', '立即发布'])
  await audit(page, 'forms-wizard-publish')
  await button('暂不', publishPrompt).click()
  await publishPrompt.waitFor({ state: 'hidden' })
  await page.reload()
  assert.match(await wizardSavedState.innerText(), /走查向导 · 待发布/)
  await button('配置发布向导').click()
  assert.equal(await wizardName.inputValue(), '')
  await wizardName.fill('立即发布示例')
  await button('下一步').click()
  await button('下一步').click()
  await button('保存', detail).click()
  await button('立即发布', publishPrompt).click()
  await publishPrompt.waitFor({ state: 'hidden' })
  assert.match(await wizardSavedState.innerText(), /立即发布示例 · 已提交发布/)
  await page.reload()
  assert.match(await wizardSavedState.innerText(), /立即发布示例 · 已提交发布/)

  await scene('反馈与进度').click()
  const alert = page.locator('.feedback-alert')
  await alert.getByText('操作反馈页面加载失败').waitFor()
  assert.equal(await alert.count(), 1)
  assert.equal(await page.locator('.resource-page-layout__content > .feedback-alert:first-child').count(), 1)
  assert.equal(await button('批量检测').count(), 0)
  await typography(alert.locator('.t-alert__description'), { size: 14, weight: 400, lineHeight: 22, color: 'rgb(38, 52, 73)' })
  await style(alert, 'borderRadius', '8px')
  await style(alert, 'backgroundColor', 'rgb(255, 242, 240)')
  await style(alert, 'borderTopColor', 'rgb(255, 204, 199)')
  await style(alert.locator('.t-alert__icon'), 'fontSize', '16px')
  const retry = button('重试', alert)
  const [alertBox, operationBox] = await Promise.all([alert.boundingBox(), alert.locator('.t-alert__operation').boundingBox()])
  assert.equal(alertBox.x + alertBox.width - operationBox.x - operationBox.width, 17)
  const [iconBox, messageBox] = await Promise.all([
    alert.locator('.t-alert__icon').boundingBox(), alert.locator('.t-alert__description').boundingBox(),
  ])
  assert.ok(Math.abs(iconBox.y + iconBox.height / 2 - messageBox.y - messageBox.height / 2) <= 1)
  await style(retry, 'color', 'rgb(0, 82, 217)')
  await retry.hover()
  await style(retry, 'textDecorationLine', 'none')
  await audit(page, 'feedback')
  await retry.click()
  await alert.waitFor({ state: 'hidden' })
  await button('保存配置').click()
  const preferencesSaved = page.getByText('配置已保存', { exact: true })
  await preferencesSaved.waitFor()
  await audit(page, 'feedback-toast')
  const toastBox = await page.locator('.t-message').filter({ hasText: '配置已保存' }).boundingBox()
  const backLinkBox = await page.getByRole('link', { name: '返回原型工作台' }).boundingBox()
  assert.ok(backLinkBox.x + backLinkBox.width < toastBox.x)
  await preferencesSaved.waitFor({ state: 'hidden' })
  await button('预览活动封面').click()
  await page.getByRole('img', { name: '活动封面', exact: true }).waitFor()
  await audit(page, 'feedback-media')
  await page.getByRole('heading', { name: '操作反馈', exact: true }).click()
  await page.getByRole('img', { name: '活动封面', exact: true }).waitFor({ state: 'hidden' })
  await page.getByTestId('feedback-disabled-download').hover()
  await page.getByText('素材正在归档，归档完成后可下载', { exact: true }).waitFor()
  assert.ok(await button('下载原图').isDisabled())
  await audit(page, 'feedback-disabled')

  await button('批量检测').click()
  const batch = overlay('批量检测进度')
  await batch.waitFor()
  const statusByRow = () => batch.locator('tbody .resource-status-badge').allTextContents()
  const coverRow = batch.getByRole('row').filter({ hasText: '片尾画面' })
  await coverRow.getByText('处理中', { exact: true }).waitFor()
  assert.deepEqual(await statusByRow(), ['成功', '失败', '跳过', '待确认', '处理中', '未处理'])
  await page.keyboard.press('Escape')
  assert.equal(await batch.isVisible(), true)
  assert.equal(await button('关闭', batch).count(), 0)
  await audit(page, 'feedback-batch-running')
  await batch.getByText('处理已中断', { exact: true }).waitFor()
  assert.deepEqual(await statusByRow(), ['成功', '失败', '跳过', '待确认', '成功', '未处理'])
  await audit(page, 'feedback-batch-result')
  await button('重试失败项（1）', batch).click()
  await batch.getByRole('row').filter({ hasText: '活动预告' }).getByText('成功', { exact: true }).waitFor()
  await button('核实待确认项（1）', batch).click()
  assert.deepEqual(await statusByRow(), ['成功', '成功', '跳过', '成功', '成功', '未处理'])
  await button('关闭', batch).click()
  await batch.waitFor({ state: 'hidden' })

  await button('删除素材').click()
  const danger = overlay('删除素材')
  await danger.waitFor()
  await typography(danger.locator('.t-dialog__header-content'), { size: 16, weight: 500, lineHeight: 24 })
  await expectWidth(danger, 440)
  const finalDelete = button('删除', danger)
  assert.match(await finalDelete.getAttribute('class'), /t-button--theme-danger/)
  assert.match(await finalDelete.getAttribute('class'), /t-button--variant-base/)
  await style(finalDelete, 'backgroundColor', 'rgb(213, 73, 65)')
  await style(finalDelete, 'color', 'rgb(255, 255, 255)')
  await audit(page, 'feedback-danger')
  await button('取消', danger).click()
  await button('预览活动封面').waitFor()
  await button('删除素材').click()
  await finalDelete.click()
  await page.getByText('暂无封面素材', { exact: true }).waitFor()
  await page.getByText('素材已删除', { exact: true }).waitFor({ state: 'hidden' })

  await page.setViewportSize({ width: 390, height: 844 })
  await scene('表单与选择器').click()
  await button('新增发布计划').click()
  await plan.waitFor()
  await expectWidth(plan, 358)
  await audit(page, 'forms-short-390')
  await page.keyboard.press('Escape')
  await plan.waitFor({ state: 'hidden' })
  assert.equal(await page.evaluate(() => document.documentElement.scrollWidth), 390)
}

try {
  const configFile = fileURLToPath(new URL('../vite.config.example.js', import.meta.url))
  server = await createServer({ configFile, cacheDir, server: { port: 0, strictPort: false, open: false } })
  await server.listen()
  const base = new URL(server.resolvedUrls.local[0]).origin
  browser = await chromium.launch({ channel: 'chrome', headless: true })
  const context = await browser.newContext({
    viewport: { width: 1440, height: 1000 },
    permissions: ['clipboard-read', 'clipboard-write'],
  })
  const page = await context.newPage()
  page.setDefaultTimeout(8000)
  const unexpected = []
  page.on('pageerror', error => unexpected.push(error.message))
  page.on('console', message => {
    if (message.type() === 'error' || message.type() === 'warning') unexpected.push(message.text())
  })
  page.on('request', request => {
    if (/^\/api(?:\/|$)/.test(new URL(request.url()).pathname)) unexpected.push(request.url())
  })
  await walkthrough(page, base)
  assert.deepEqual(unexpected, [])
  await writeIndex()
  console.log(`${screenshotsTaken.length} UI audit states passed`)
} finally {
  await browser?.close()
  await server?.close()
  await rm(cacheDir, { recursive: true, force: true })
}
