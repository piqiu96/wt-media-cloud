function isFilled(value) {
  return value !== undefined && value !== null && String(value).trim() !== ''
}

// 无字段类型信息时的原样返回：策略里存的是数字，就填回数字。
function coerce(field, raw) {
  if (field.type === 'integer' || field.type === 'number') {
    const value = Number(raw)
    return Number.isFinite(value) ? value : raw
  }
  return raw
}

// 生效值 = 策略值被填了的覆盖值顶掉。这是提交前校验与确认区共同依据的配置。
export function effectiveConfig(fields, strategyConfig, overrides) {
  const effective = {}
  const config = strategyConfig && typeof strategyConfig === 'object' ? strategyConfig : {}
  const filled = overrides && typeof overrides === 'object' ? overrides : {}
  for (const field of fields || []) {
    if (isFilled(filled[field.key])) {
      effective[field.key] = coerce(field, filled[field.key])
    } else if (config[field.key] !== undefined && config[field.key] !== null) {
      effective[field.key] = config[field.key]
    }
  }
  return effective
}

// 跨字段规则：名字成对出现时才有意义，所以按字段名判断，而不是按模板编码。
// 错误挂到后一个字段上 —— 运营改的通常也是它。
const CROSS_FIELD_RULES = [{
  smaller: 'start_seconds',
  larger: 'end_seconds',
  message: '「结束秒数」必须大于「开始秒数」',
}]

// 返回 { 字段: 中文说明 }；空对象表示可以提交。校验的是**生效值**：策略里存着
// start 0 / end 30，运营只把 end 改成 0 同样要被拦住（这正是线上那次报错的形状）。
export function validateOverrides(fields, strategyConfig, overrides) {
  const errors = {}
  const effective = effectiveConfig(fields, strategyConfig, overrides)
  for (const field of fields || []) {
    const value = effective[field.key]
    if (value === undefined || value === null || String(value).trim() === '') {
      if (field.required) errors[field.key] = `请填写「${field.label}」`
      continue
    }
    if (field.type === 'integer' || field.type === 'number') {
      const number = Number(value)
      if (!Number.isFinite(number)) {
        errors[field.key] = `「${field.label}」必须是数字`
        continue
      }
      if (field.type === 'integer' && !Number.isInteger(number)) {
        errors[field.key] = `「${field.label}」必须是整数`
        continue
      }
      if (typeof field.minimum === 'number' && number < field.minimum) {
        errors[field.key] = `「${field.label}」不能小于 ${field.minimum}`
        continue
      }
    }
  }
  for (const rule of CROSS_FIELD_RULES) {
    const smaller = Number(effective[rule.smaller])
    const larger = Number(effective[rule.larger])
    if (!Number.isFinite(smaller) || !Number.isFinite(larger)) continue
    // 已经有一条更具体的说明（超下限、不是数字）时不再改写：那一条才是要动手改的。
    if (larger === 0 && fields.some((field) => field.key === rule.larger && field.auto_zero)) continue
    if (smaller >= larger && !errors[rule.larger]) errors[rule.larger] = rule.message
  }
  return errors
}
