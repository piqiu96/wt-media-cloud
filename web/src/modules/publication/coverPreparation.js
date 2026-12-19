import { coverCropRect } from './coverCrop.js';

export function publicationCoverSlot(platform, profile) {
  if (platform === 'bilibili') return profile.key === 'landscape' ? 'bilibili-feed' : 'bilibili-space';
  return profile.key === 'landscape' ? 'baidu-landscape' : 'baidu-portrait';
}

export function coverRenderInput(config, output, rowKey, revision) {
  if (
    !config.template_id ||
    !config.published_revision ||
    !config.title?.trim()
  )
    throw new Error("请选择模板并填写封面标题");
  const input = {
    template_id: String(config.template_id),
    expected_published_revision: config.published_revision,
    title: config.title,
    row_key: rowKey,
    input_revision: revision,
  };
  if (config.background_mode === "business") {
    if (config.background_source === "image") {
      if (!config.background_image_asset_id) throw new Error("请选择可用底图");
      input.background_image_asset_id = String(
        config.background_image_asset_id,
      );
    } else {
      if (!output?.id || !output?.thumbnail?.file_id)
        throw new Error("成片没有可用封面，请从图片库选择底图");
      input.background_output_id = String(output.id);
      if (config.background_file_id) input.background_file_id = String(config.background_file_id);
    }
    if (config.background_crop) input.background_crop = { ...config.background_crop };
  }
  return input;
}
export function coverReference(result) {
  const s = result.snapshot;
  return {
    template_id: String(s.template_id),
    published_revision: s.published_revision,
    title: s.title,
    background_image_asset_id: String(s.background_image_asset_id || "0"),
    background_output_id: String(s.background_output_id || "0"),
    render_input_hash: result.render_input_hash,
  };
}
export function coverResultMatches(result, input) {
  if (
    !result?.file?.id ||
    !result.file.resource_path ||
    result.preview !== false ||
    !result.render_input_hash ||
    result.row_key !== input.row_key ||
    result.input_revision !== input.input_revision
  )
    return false;
  const s = result.snapshot;
  return (
    !!s &&
    String(s.template_id) === input.template_id &&
    s.published_revision === input.expected_published_revision &&
    s.title === input.title &&
    coverCropMatches(s.background_crop, input.background_crop) &&
    (!input.background_file_id || String(s.background_file_id) === input.background_file_id) &&
    (!input.background_output_id ||
      String(s.background_output_id) === input.background_output_id) &&
    (!input.background_image_asset_id ||
      String(s.background_image_asset_id) === input.background_image_asset_id)
  );
}
export function coverCropMatches(actual, expected) {
  return !expected || (actual?.x === expected.x && actual?.y === expected.y);
}
export function emptyCoverConfig() {
  return {
    method: "image",
    template_id: "",
    published_revision: 0,
    title: "",
    background_mode: "business",
    background_source: "output",
    background_image_asset_id: "",
  };
}
export function coverConfigFromReference(ref, snapshot) {
  return {
    ...emptyCoverConfig(),
    method: "template",
    template_id: ref.template_id,
    published_revision: ref.published_revision,
    title: ref.title,
    background_mode:
      snapshot?.document?.backgroundMode ||
      ((ref.background_output_id && ref.background_output_id !== "0") ||
      (ref.background_image_asset_id && ref.background_image_asset_id !== "0")
        ? "business"
        : "solid"),
    background_source:
      ref.background_image_asset_id && ref.background_image_asset_id !== "0"
        ? "image"
        : "output",
    background_image_asset_id:
      ref.background_image_asset_id === "0"
        ? ""
        : ref.background_image_asset_id,
    ...(ref.background_output_id !== "0" && snapshot?.background_file_id && { background_file_id: String(snapshot.background_file_id) }),
    ...(snapshot?.background_crop && { background_crop: { ...snapshot.background_crop } }),
  };
}

export function coverMatchesRatio(file, width, height) {
  const metadata = file?.metadata || file;
  return (
    Number(metadata?.width) > 0 &&
    Number(metadata?.height) > 0 &&
    Number(metadata.width) * height === Number(metadata.height) * width &&
    (!file?.size_bytes || Number(file.size_bytes) <= 5 * 1024 * 1024)
  );
}

export function coverProfileProblem(file, profile, platform = 'baidu') {
  const [width, height] = profile.aspect;
  if (!coverMatchesRatio(file, width, height)) return `请选择 ${width}:${height} 且不超过 5MB 的封面`;
  const metadata = file?.metadata || file;
  if (platform === 'bilibili' && !['png', 'jpeg'].includes(metadata?.format)) {
    return 'B站封面仅支持PNG或JPEG图片';
  }
  const minimum = platform === 'baidu' && (width === 16 && height === 9 ? [720, 405]
    : width === 3 && height === 4 ? [414, 552] : null);
  if (minimum && (metadata.width < minimum[0] || metadata.height < minimum[1])) {
    return `请选择至少 ${minimum[0]}×${minimum[1]} 像素的百家号封面`;
  }
  return '';
}

export function coverMatchesProfile(file, profile, platform = 'baidu') {
  return !coverProfileProblem(file, profile, platform);
}

export async function selectMatchingCover(client, category, profile, platform) {
  let general = null, croppable = null;
  for (let page = 1; page <= 1000; page++) {
    const result = await client.listImageAsset({ usage: 'cover', enabled: true, category_id: category,
      page, page_size: 100 });
    if (!Array.isArray(result?.items) || !Number.isSafeInteger(Number(result.total))) throw new Error('图片列表返回不完整');
    for (const file of result.items) {
      if (!file.file_id || !file.resource_path) continue;
      if (!coverMatchesProfile(file, profile, platform)) {
        const metadata = file.metadata || file;
        if (!croppable && metadata.width >= profile.aspect[0] && metadata.height >= profile.aspect[1]) {
          const rect = coverCropRect(metadata.width, metadata.height, profile.aspect);
          if (!coverProfileProblem({ ...rect, format: 'jpeg' }, profile, platform)) croppable = file;
        }
        continue;
      }
      if ((file.category_ids || []).map(String).includes(String(category))) return file;
      if (!(file.category_ids || []).length && !general) general = file;
    }
    if (page * 100 >= result.total) return general || croppable;
    if (!result.items.length) throw new Error('图片列表分页不完整，请重试');
  }
  throw new Error('符合规格的图片未能完整核实，请从图片库手动选择');
}
