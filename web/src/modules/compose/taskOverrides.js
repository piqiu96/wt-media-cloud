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
  return errors
}
