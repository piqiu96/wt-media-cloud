const styles = [
  { label: '自然口语', platform: 'B站', guide: '用日常口语描述素材中的看点，语气自然。' },
  { label: '实战复盘', platform: 'B站', guide: '围绕素材中能确认的一次关键操作，按发生顺序写清看点。' },
  { label: '简洁直述', guide: '先写素材中的具体看点，用短句表达。' },
];

export function copyStyles(platform) {
  return styles.filter(style => !style.platform || style.platform === platform);
}

export function copyDraft(platform) {
  const first = copyStyles(platform)[0];
  return { style: first.label, instruction: first.guide };
}

export function copyFieldLabel(platform, field) {
  if (field === 'description') return platform === 'B站' ? '简介' : platform === '百家号' ? '作品描述' : '正文';
  if (field === 'tags') return platform === 'B站' ? '标签' : '话题';
  return { title: '发布标题', topics: '话题', shortTitle: '封面短标题', subTitle: '封面副标题' }[field] || field;
}
