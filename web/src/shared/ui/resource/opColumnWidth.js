// 操作列宽度按这一页（或这一角色）实际会出现的按钮清单推导，不再逐页写死。
// 默认outline沿用tdesign size=s：字号14px、左右padding各7px、边框2px；显式text模式见下方规范尺寸。
// t-space gap 8px；size=s 表格单元格左右 padding 各 16px。中文一个字 ≈ 一个字号宽。
const BUTTON_TEXT_PX = 14
const BUTTON_CHROME_PX = 16
const BUTTON_GAP_PX = 8
const CELL_CHROME_PX = 32
const TEXT_BUFFER_PX = 8
// loading 态按钮前面多一个 spinner。
const LOADING_CHROME_PX = 18
const MIN_WIDTH = 80

export function opColumnWidth(labels, { loading = false, variant = 'outline', primary = false } = {}) {
  // 显式文字模式：13px文字、左右各4px热区、8px间隔；主要轻按钮左右各10px。
  const text = variant === 'text'
  const buttons = [...labels].map((label) => [...String(label)].length * BUTTON_TEXT_PX + (text ? 8 : BUTTON_CHROME_PX))
  const content = buttons.reduce((sum, width) => sum + width, 0) + Math.max(labels.length - 1, 0) * BUTTON_GAP_PX
  return Math.max(content + (text && primary ? 12 : 0) + CELL_CHROME_PX + TEXT_BUFFER_PX + (loading ? LOADING_CHROME_PX : 0), MIN_WIDTH)
}
