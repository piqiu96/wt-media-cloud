export const STRATEGY_ASPECTS = [
  { value: 'landscape', label: '横屏' },
  { value: 'portrait', label: '竖屏' },
]
export const MEDIA_ASPECTS = [...STRATEGY_ASPECTS, { value: 'square', label: '方屏' }]
const imageLabels = { landscape: '横版', portrait: '竖版', square: '方图' }

export function classifyAspect(width, height) {
  if (!(width > 0 && height > 0)) return ''
  return Number(width) > Number(height) ? 'landscape' : Number(height) > Number(width) ? 'portrait' : 'square'
}

export function aspectLabel(aspect, mediaKind = 'video') {
  if (mediaKind === 'image') return imageLabels[aspect] || ''
  return MEDIA_ASPECTS.find(item => item.value === aspect)?.label || ''
}
