const PARAM_ORDER = ['ad_video_file_id', 'max_duration_seconds', 'ad_start_min_seconds', 'ad_start_max_seconds', 'ad_pip_width', 'transition_seconds']

function paramRank(key) {
  const index = PARAM_ORDER.indexOf(key)
  return index === -1 ? PARAM_ORDER.length : index
}

export function schemaFields(schema) {
  const properties = schema?.properties
  if (!properties || typeof properties !== 'object') return []
  const required = Array.isArray(schema.required) ? schema.required : []
  return Object.entries(properties).map(([key, def]) => ({
    key,
    label: def.title || key,
    type: def.type || 'string',
    format: def.format,
    resource_type: ['video', 'image'].includes(def.resource_type) ? def.resource_type : undefined,
    minimum: def.minimum,
    required: required.includes(key),
  })).sort((left, right) => paramRank(left.key) - paramRank(right.key))
}
