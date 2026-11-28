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

export async function encodeCoverCrop(image, crop, aspect) {
  const canvas = document.createElement('canvas');
  const [aspectWidth, aspectHeight] = aspect;
  const units = Math.min(crop.width / aspectWidth, Math.floor(1920 / Math.max(...aspect)));
  canvas.width = units * aspectWidth;
  canvas.height = units * aspectHeight;
  const context = canvas.getContext('2d', { alpha: false });
  context.fillStyle = '#fff';
  context.fillRect(0, 0, canvas.width, canvas.height);
  context.drawImage(image, crop.x, crop.y, crop.width, crop.height, 0, 0, canvas.width, canvas.height);
  for (const quality of [0.92, 0.8, 0.65]) {
    const blob = await new Promise(resolve => canvas.toBlob(resolve, 'image/jpeg', quality));
    if (blob?.size && blob.type === 'image/jpeg' && blob.size <= 5 * 1024 * 1024) return blob;
  }
  throw new Error('无法生成不超过 5MB 的 JPEG 封面');
}
