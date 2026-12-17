import { schemaFields } from './schemaFields.js'

export const OUTPUT_PLATFORMS = [
  { value: 'bilibili', label: 'B站' }, { value: 'baidu', label: '百度' }, { value: 'xiaohongshu', label: '小红书' },
]
const HIDDEN_TRIM_FIELDS = new Set(['start_seconds', 'end_seconds'])
const clone = (value) => JSON.parse(JSON.stringify(value))
export function visibleFormFields(fields) {
  return (fields || []).filter((field) => !HIDDEN_TRIM_FIELDS.has(field.key))
}
export function isHiddenDefaultParam(key, value) {
  return HIDDEN_TRIM_FIELDS.has(key) && (value === 0 || value === '0' || value === null || value === undefined)
}
export function settingFields(schema, defaults = {}) {
  return schemaFields(schema).map((field) => ({ ...schema.properties[field.key], ...field, default: defaults[field.key] ?? schema.properties[field.key].default, label: schema.properties[field.key].title || field.label }))
}
export function initialParams(fields) {
  return Object.fromEntries(fields.map((field) => [field.key, field.resource_type ? null : field.default ?? (['integer', 'number'].includes(field.type) ? field.minimum ?? 0 : field.type === 'boolean' ? false : '')]))
}
export function newSetting(fields, ordinal = 1) {
  return { key: crypto.randomUUID(), name: `成片设置 ${ordinal}`, platforms: [], copies: 1, params: initialParams(fields) }
}
export function copySetting(setting) {
  return { ...clone(setting), key: crypto.randomUUID(), name: `${setting.name} 副本` }
}
export function strategySettings(strategy) {
  return clone(strategy.output_settings || [])
}
export function validURL(value) {
  try {
    const url = new URL(value)
    return url.protocol === 'https:' && !!url.hostname && !url.username && !url.password && !url.hash && (!url.port || url.port === '443')
  } catch { return false }
}
export function validateSettings(settings, fields) {
  const errors = {}
  if (!settings.length) return { settings: '至少保留一组成片设置' }
  for (const group of settings) {
    const issue = {}
    if (!String(group.name || '').trim()) issue.name = '请输入成片设置名称'
    if (!group.platforms?.length || group.platforms.some((value) => !OUTPUT_PLATFORMS.some((option) => option.value === value))) issue.platforms = '请选择适用平台'
    if (!Number.isInteger(group.copies) || group.copies < 1 || group.copies > 20) issue.copies = '每条素材生成 1～20 份'
    for (const field of fields) {
      const value = group.params[field.key]
      if (value === null || value === undefined || value === '') {
        if (field.required) issue[field.key] = `请填写${field.label}`
        continue
      }
      if (['integer', 'number'].includes(field.type)) {
        if (typeof value !== 'number' || !Number.isFinite(value) || (field.type === 'integer' && !Number.isInteger(value)) || (field.minimum !== undefined && value < field.minimum) || (field.maximum !== undefined && value > field.maximum)) issue[field.key] = `请填写有效的${field.label}`
      } else if (field.type === 'boolean' && typeof value !== 'boolean') issue[field.key] = '请选择有效值'
      else if (field.format === 'uri' && !validURL(value)) issue[field.key] = '请填写有效的 HTTPS 地址'
    }
    if (Object.keys(issue).length) errors[group.key] = issue
  }
  return errors
}
export function platformText(values) {
  return (values || []).map((value) => OUTPUT_PLATFORMS.find((option) => option.value === value)?.label || value).join('、') || '未设置'
}

export function assetText(field, id, source) {
  if (!id) return '未选择'
  if (field.resource_type === 'image') return '已选择图片'
  const asset = source?.video_assets?.[id]
  if (!asset) return '视频不可用'
  return [asset.filename || asset.name, asset.duration && `${Number(asset.duration.toFixed(2))} 秒`, asset.width && asset.height && `${asset.width} × ${asset.height}`].filter(Boolean).join(' · ')
}
