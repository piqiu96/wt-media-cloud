import { mkdir } from 'node:fs/promises'
import { join } from 'node:path'

const defaultScreenshotDir = '/tmp/wt-walkthrough'
const alertSelector = '.feedback-alert'

/** Audit the current viewport and save a full-page PNG even when the audit fails. */
export async function auditPageUI(page, { name, screenshotDir = defaultScreenshotDir, allow = {} }) {
  const { maxRowHeight = 120 } = allow
  if (Object.keys(allow).some(key => key !== 'maxRowHeight') || !Number.isFinite(maxRowHeight) || maxRowHeight <= 0) {
    throw new TypeError('UI audit allow accepts only a positive maxRowHeight in CSS pixels')
  }
  const screenshotPath = await captureUI(page, { name, screenshotDir })
  const findings = await page.evaluate(inspectPage, maxRowHeight)
  if (findings.length) throw new Error(`[${name}] UI audit failed (${screenshotPath})\n${findings.join('\n')}`)
  return screenshotPath
}

export async function captureUI(page, { name, screenshotDir = defaultScreenshotDir }) {
  if (typeof name !== 'string' || !name.trim() || /[/\\]/.test(name)) {
    throw new TypeError('UI audit name must be a non-empty filename without path separators')
  }
  await mkdir(screenshotDir, { recursive: true })
  const screenshotPath = join(screenshotDir, `${name}.png`)
  await page.screenshot({ path: screenshotPath, fullPage: true, animations: 'disabled' })
  return screenshotPath
}

/** Run close after validation is shown and ensure its FeedbackAlert text stays inside the overlay. */
export async function assertOverlayClosed(page, { name, overlay, close }) {
  const element = await overlay.elementHandle()
  try {
    const readAlerts = () => page.evaluate(({ element, alertSelector }) => {
      const inside = [], outside = []
      for (const alert of document.querySelectorAll(`${alertSelector}, .form-error`)) {
        const inOverlay = element.contains(alert)
        if (!inOverlay && !alert.matches(alertSelector)) continue
        if (!alert.checkVisibility({ opacityProperty: true, visibilityProperty: true })) continue
        const message = alert.querySelector('.t-alert__message') ?? alert
        const text = message.innerText.replace(/\s+/g, ' ').trim()
        if (text) (inOverlay ? inside : outside).push(text)
      }
      return { inside, outside }
    }, { element, alertSelector })
    const before = await readAlerts()
    await close()
    await overlay.waitFor({ state: 'hidden' })
    const after = await readAlerts()
    const leaked = after.outside.filter(text => before.inside.includes(text))
    if (leaked.length) throw new Error(`[${name}] ${alertSelector}: leaked validation after closing overlay (${leaked.length}): ${leaked.join(', ')}`)
  } finally {
    await element.dispose()
  }
}

function inspectPage(maxRowHeight) {
  const findings = []
  const px = value => `${Number(value.toFixed(1))}px`
  const tolerance = 1
  const find = (root, selector) => Array.from(root.querySelectorAll(selector))
  const describe = node => {
    const selector = `${node.localName}${node.id ? `#${node.id}` : ''}${Array.from(node.classList).slice(0, 3).map(name => `.${name}`).join('')}`
    const text = (node.getAttribute('aria-label') || node.innerText || '').replace(/\s+/g, ' ').trim().slice(0, 55)
    return `${selector}${text ? ` (${text})` : ''}`
  }
  const styles = new WeakMap()
  function style(node) {
    if (!styles.has(node)) styles.set(node, getComputedStyle(node))
    return styles.get(node)
  }
  const viewport = { left: 0, top: 0, right: innerWidth, bottom: innerHeight }
  const clip = (a, b) => ({ left: Math.max(a.left, b.left), top: Math.max(a.top, b.top), right: Math.min(a.right, b.right), bottom: Math.min(a.bottom, b.bottom) })
  const hasArea = rect => rect.right > rect.left && rect.bottom > rect.top

  function visibleRect(node) {
    if (!node.checkVisibility({ opacityProperty: true, visibilityProperty: true }) || node.closest('[inert]')) return null
    let rect = clip(node.getBoundingClientRect(), viewport)
    for (let parent = node.parentElement; parent && hasArea(rect); parent = parent.parentElement) {
      const { overflowX, overflowY } = style(parent)
      if (overflowX === 'visible' && overflowY === 'visible') continue
      const bounds = parent.getBoundingClientRect()
      const left = bounds.left + parent.clientLeft, top = bounds.top + parent.clientTop
      rect = clip(rect, {
        left: overflowX === 'visible' ? -Infinity : left,
        right: overflowX === 'visible' ? Infinity : left + parent.clientWidth,
        top: overflowY === 'visible' ? -Infinity : top,
        bottom: overflowY === 'visible' ? Infinity : top + parent.clientHeight,
      })
    }
    return hasArea(rect) ? rect : null
  }

  const overlaySelector = '.t-dialog, .t-drawer--open > .t-drawer__content-wrapper, [role="dialog"], [role="alertdialog"], dialog[open]'
  const overlays = find(document, overlaySelector).filter(node => visibleRect(node))
  const modalLayers = overlays.filter(node => {
    const layer = node.closest('.t-dialog__ctx, .t-drawer') ?? node
    const mask = layer.querySelector(':scope > .t-dialog__mask, :scope > .t-drawer__mask')
    return node.getAttribute('aria-modal') === 'true' || node.matches(':modal') || (mask && visibleRect(mask))
  })
  const zIndex = node => Number(style(node.closest('.t-dialog__ctx, .t-drawer') ?? node).zIndex) || 0
  const activeModal = modalLayers.sort((a, b) => zIndex(a) - zIndex(b)).at(-1)
  const visibleRects = new WeakMap()
  function visible(node) {
    if (!visibleRects.has(node)) {
      visibleRects.set(node, (!activeModal || activeModal.contains(node)) ? visibleRect(node) : null)
    }
    return visibleRects.get(node)
  }

  const rows = find(document, 'tbody > tr').filter(row =>
    row.cells.length && !row.closest('.t-descriptions, .t-table__fixed-right') &&
    !row.matches('.t-table__empty-row, .t-table__expanded-row, .t-table__expandable-row') &&
    !(row.cells.length === 1 && row.cells[0].colSpan > 1) && visible(row),
  )
  const tableSelector = '.t-table, .resource-data-table, table'
  const fixedSelector = '.t-table__fixed-right, .t-table__cell--fixed-right'
  const coreSelector = '.t-tag, .resource-status-badge, a[href], .resource-name-link, .entity-link, .t-button--theme-primary.t-button--variant-text'
  const fixedByTable = new Map()
  for (const row of rows) {
    const height = row.getBoundingClientRect().height
    if (height > maxRowHeight) findings.push(`${describe(row)}: row height ${px(height)} > ${px(maxRowHeight)}`)
    for (const cell of row.cells) {
      const cellVisible = visible(cell)
      if (!cell.matches('td') || !cellVisible) continue
      const bounds = cell.getBoundingClientRect()
      const scroller = cell.closest('.t-table__content')
      const table = cell.closest('.t-table') ?? cell.closest(tableSelector)
      if (!fixedByTable.has(table)) {
        fixedByTable.set(table, find(table, fixedSelector).filter(node =>
          node.matches('.t-table__fixed-right') || ['sticky', 'fixed'].includes(style(node).position),
        ))
      }
      for (const node of find(cell, coreSelector)) {
        const rendered = visible(node)
        if (!rendered || node.closest('td') !== cell || node.parentElement.closest(coreSelector)?.closest('td') === cell) continue
        const range = document.createRange()
        range.selectNodeContents(node)
        const rect = node.getBoundingClientRect()
        const textRects = node.textContent.trim() ? Array.from(range.getClientRects()).filter(hasArea) : []
        const overflow = Math.max(0, ...[rect, ...textRects].flatMap(part => [bounds.left - part.left, part.right - bounds.right, bounds.top - part.top, part.bottom - bounds.bottom]))
        if (overflow > tolerance) findings.push(`${describe(node)} in ${describe(cell)}: cell clipping by ${px(overflow)} (element ${px(rect.width)}, cell ${px(bounds.width)})`)
        for (const fixed of fixedByTable.get(table)) {
          if (fixed.contains(node) || cell.matches(fixedSelector)) continue
          const fixedRect = visible(fixed)
          if (!fixedRect) continue
          // A whole cell beyond the scrollable viewport is unreachable until scrolling.
          // Keep auditing partially covered cells and cells that cannot scroll clear.
          const scrollRemaining = scroller ? scroller.scrollWidth - scroller.clientWidth - scroller.scrollLeft : 0
          if (cellVisible.left >= fixedRect.left - tolerance && cellVisible.right <= fixedRect.right + tolerance &&
            scrollRemaining > tolerance && scrollRemaining >= bounds.right - fixedRect.left - tolerance) continue
          const overlap = clip(rendered, fixedRect)
          if (overlap.right - overlap.left <= tolerance || overlap.bottom - overlap.top <= tolerance) continue
          const x = (overlap.left + overlap.right) / 2, y = (overlap.top + overlap.bottom) / 2
          const stack = document.elementsFromPoint(x, y)
          const fixedIndex = stack.findIndex(item => fixed.contains(item))
          const nodeIndex = stack.findIndex(item => node.contains(item) || item === cell)
          if (fixedIndex >= 0 && (nodeIndex < 0 || fixedIndex < nodeIndex)) {
            findings.push(`${describe(node)}: fixed-right covered by ${describe(fixed)} over ${px(overlap.right - overlap.left)} × ${px(overlap.bottom - overlap.top)}`)
            break
          }
        }
      }
    }
  }

  const formSelector = 'form, .t-form, .resource-form, [role="form"]'
  const controlSelector = '.t-input, .t-select, .t-input-number, .t-date-picker'
  const forms = new Map()
  const grids = new Map()
  const nativeLabels = new Map()
  const controls = find(document, controlSelector).filter(node => !node.parentElement.closest(controlSelector) && visible(node))
  for (const control of controls) {
    const formRoot = control.closest(formSelector)
    let item = control
    while (item !== formRoot && item.parentElement && !['grid', 'inline-grid'].includes(style(item.parentElement).display)) item = item.parentElement
    const grid = item === formRoot ? null : item.parentElement
    const label = control.closest('label')
    const field = control.closest('.t-form__item, label')
    const form = formRoot ?? (field && grid)
    if (grid && (form || grid.matches('.resource-form-grid, .batch-settings-grid')) && !item.matches(formSelector)) {
      if (!grids.has(grid)) grids.set(grid, new Map())
      const items = grids.get(grid)
      if (!items.has(item)) items.set(item, [])
      items.get(item).push(control)
    }
    const labelGroup = form ?? label?.closest('.resource-filter-bar')
    if (label && labelGroup) nativeLabels.set(label, { control, form: labelGroup })
  }

  function recordOrientation(form, label, control) {
    if (!visible(label) || !visible(control)) return
    const range = document.createRange()
    if (label.contains(control)) {
      let child = control
      while (child.parentElement !== label) child = child.parentElement
      range.setStart(label, 0)
      range.setEndBefore(child)
    } else {
      range.selectNodeContents(label)
    }
    const labelRect = range.getBoundingClientRect(), inputRect = control.getBoundingClientRect()
    if (!hasArea(labelRect)) return
    const orientation = labelRect.bottom <= inputRect.top + tolerance ? 'vertical' : 'horizontal'
    if (!forms.has(form)) forms.set(form, new Map())
    forms.get(form).set(orientation, describe(label))
  }
  for (const label of find(document, '.t-form__item .t-form__label')) {
    const form = label.closest(formSelector)
    const field = label.closest('.t-form__item')
    const control = field.querySelector(`.t-form__controls, ${controlSelector}`)
    if (form && control) recordOrientation(form, label, control)
  }
  for (const [label, { form, control }] of nativeLabels) recordOrientation(form, label, control)
  for (const [grid, items] of grids) {
    const siblings = Array.from(items).filter(([, inputs]) => inputs.length === 1).map(([item, [input]]) => ({ item: item.getBoundingClientRect(), input, bounds: input.getBoundingClientRect() }))
    for (const [index, a] of siblings.entries()) {
      for (const b of siblings.slice(index + 1)) {
        if (a.item.bottom <= b.item.top + tolerance || b.item.bottom <= a.item.top + tolerance) continue
        const difference = Math.abs(a.bounds.width - b.bounds.width)
        if (difference > 40) findings.push(`${describe(grid)}: control widths ${describe(a.input)} ${px(a.bounds.width)} and ${describe(b.input)} ${px(b.bounds.width)} differ by ${px(difference)} (> 40px)`)
      }
    }
  }
  for (const [form, orientations] of forms) {
    if (orientations.size > 1) findings.push(`${describe(form)}: mixed label orientations (${orientations.size}): ${Array.from(orientations, ([direction, label]) => `${direction} ${label}`).join(', ')}`)
  }

  const footerSelector = '.resource-detail-page__footer, .t-dialog__footer, .t-drawer__footer, .resource-overlay__footer'
  const headerSelector = '.resource-section__header, .resource-page-header__actions'
  const actionSelector = `${footerSelector}, ${headerSelector}`
  for (const area of find(document, actionSelector).filter(visible)) {
    const buttons = find(area, 'button, [role="button"], a.t-button').filter(node =>
      node.closest(actionSelector) === area && !node.matches('.resource-field-help') && visible(node),
    )
    const limit = area.matches(headerSelector) ? 3 : 4
    const actionCount = buttons.filter(node => !node.closest('.resource-detail-page__back')).length
    if (actionCount > limit) findings.push(`${describe(area)}: ${actionCount} buttons (> ${limit})`)
    const primary = buttons.filter(node => node.matches('.t-button--theme-primary.t-button--variant-base'))
    if (primary.length > 1) findings.push(`${describe(area)}: ${primary.length} solid Primary buttons (${primary.map(describe).join(', ')})`)
  }
  for (const overlay of overlays) {
    const groups = new Map()
    const checkboxes = find(overlay, '.t-checkbox, input[type="checkbox"], [role="checkbox"]').filter(node =>
      node.closest(overlaySelector) === overlay && !node.closest('table') &&
      !node.parentElement.closest('.t-checkbox, [role="checkbox"]') && visible(node),
    )
    for (const checkbox of checkboxes) {
      const form = checkbox.closest(formSelector) ?? overlay
      groups.set(form, (groups.get(form) ?? 0) + 1)
    }
    for (const [form, count] of groups) {
      if (count >= 3) findings.push(`${describe(form)}: ${count} checkboxes (>= 3)`)
    }
  }
  return findings
}
