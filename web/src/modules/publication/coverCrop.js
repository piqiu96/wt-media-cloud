export function coverCropRect(width, height, aspect, position = { x: 0.5, y: 0.5 }) {
  const [aspectWidth, aspectHeight] = aspect;
  const units = Math.floor(Math.min(width / aspectWidth, height / aspectHeight));
  if (units < 1) throw new Error('原图尺寸太小，无法裁剪为所需比例');
  const cropWidth = units * aspectWidth;
  const cropHeight = units * aspectHeight;
  return {
    x: Math.round((width - cropWidth) * position.x),
    y: Math.round((height - cropHeight) * position.y),
    width: cropWidth,
    height: cropHeight,
  };
}
