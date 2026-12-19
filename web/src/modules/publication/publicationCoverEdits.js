import { coverCropRect } from './coverCrop.js';
import { coverCropMatches, coverProfileProblem, coverRenderInput, coverResultMatches, publicationCoverSlot } from './coverPreparation.js';

const slotWrites = new Map();

export function writePublicationCover(draftKey, slot, current, write) {
  const key = JSON.stringify([draftKey, slot]);
  const previous = slotWrites.get(key) || Promise.resolve();
  // 草稿位置可被覆盖。已发出的写请求必须结束，才能写入同位置的新版本。
  const operation = previous.then(() => current() ? write() : undefined);
  const completion = operation.then(() => undefined, () => undefined);
  slotWrites.set(key, completion);
  completion.then(() => { if (slotWrites.get(key) === completion) slotWrites.delete(key); });
  return operation;
}

export async function readCoverBitmap(files, source, signal) {
  const data = await files.readImage(source, { signal });
  signal.throwIfAborted();
  const bitmap = await createImageBitmap(new Blob([data]));
  if (signal.aborted) {
    bitmap.close();
    signal.throwIfAborted();
  }
  return bitmap;
}

export function publicationCropRect(bitmap, profile, platform, position) {
  const rect = coverCropRect(bitmap.width, bitmap.height, profile.aspect, position);
  const problem = coverProfileProblem({ ...rect, format: 'jpeg' }, profile, platform);
  if (problem) throw new Error(problem);
  return rect;
}

export function directCover(source, profile, platform, position) {
  const id = String(source.file_id || source.id);
  const file = { ...source, id, file_id: id };
  delete file.crop;
  if (!coverProfileProblem(file, profile, platform)) return file;
  const { x, y } = position || { x: 0.5, y: 0.5 };
  publicationCropRect(source.metadata || source, profile, platform, { x, y });
  return { ...file, crop: { source_file_id: id, x, y }, origin: source.output_id ? 'cropped_output' : 'publication_crop' };
}

export function cropPreviewStyle(crop) {
  return crop ? { objectFit: 'cover', objectPosition: `${crop.x * 100}% ${crop.y * 100}%` } : {};
}

function templateMatches(template, profile, category, platform) {
  return Boolean(template.enabled && template.published_revision &&
    (!template.platform_codes?.length || template.platform_codes.includes(platform)) &&
    (!template.category_ids?.length || template.category_ids.map(String).includes(String(category))) &&
    !coverProfileProblem({ width: template.canvas_width, height: template.canvas_height, format: 'png' }, profile, platform));
}

export async function selectPublicationTemplates(client, { profiles, category, platform, signal }) {
  const pageSize = 100;
  const templates = [];
  for (let page = 1; ; page++) {
    signal?.throwIfAborted();
    const result = await client.listCoverTemplate({ enabled: true, content_status: 'published', category_id: category, platform, page, page_size: pageSize });
    if (!Array.isArray(result?.items) || !Number.isSafeInteger(Number(result.total))) throw new Error('模板列表返回不完整');
    templates.push(...result.items);
    if (page * pageSize >= Number(result.total)) break;
    if (!result.items.length) throw new Error('模板列表返回不完整');
  }
  return Object.fromEntries(profiles.map(profile => {
    const matching = templates.filter(template => templateMatches(template, profile, category, platform));
    return [profile.key, [...matching.filter(template => template.category_ids?.length), ...matching.filter(template => !template.category_ids?.length)]];
  }));
}

export function recipeForTemplate(template) {
  return {
    template_id: String(template?.id || ''), published_revision: template?.published_revision || 0,
    background_mode: template?.published_config?.backgroundMode || 'business',
    background_crop: undefined,
  };
}

export async function renderPublicationCovers(client, settings) {
  const { profiles, configs, output, platform, category, draftKey, signal, current } = settings;
  const rowKey = crypto.randomUUID();
  const results = {}, errors = {};
  const apply = (outcomes, use) => {
    outcomes.forEach((outcome, index) => {
      const profile = profiles[index];
      if (outcome.status === 'fulfilled') use(profile, outcome.value);
      else errors[profile.key] = outcome.reason?.message || '封面生成失败，请重试';
    });
  };
  const previews = await Promise.allSettled(profiles.map(async profile => {
    const config = configs[profile.key];
    const input = coverRenderInput(config, output, rowKey, rowKey);
    const template = await client.getCoverTemplate(config.template_id);
    if (!current()) return;
    if (!templateMatches(template, profile, category, platform) || template.published_revision !== config.published_revision ||
        recipeForTemplate(template).background_mode !== config.background_mode) {
      throw new Error('模板已更新或停用，请重新选择可用模板');
    }
    Object.assign(input, {
      publication_draft_key: draftKey, publication_category_id: category, publication_slot: publicationCoverSlot(platform, profile),
    });
    const { artwork } = await client.renderCover({ ...input, preview_only: true }, { signal });
    if (!artwork?.preview || !artwork.preview_image || !artwork.render_input_hash || artwork.row_key !== rowKey || artwork.input_revision !== rowKey) {
      throw new Error('预览与当前配置不一致，请重新生成');
    }
    if (!coverCropMatches(artwork.snapshot?.background_crop, input.background_crop)) {
      throw new Error('未能应用底图裁切，请重试');
    }
    return { input, hash: artwork.render_input_hash };
  }));
  if (!current()) return { results, errors };
  const ready = {};
  apply(previews, (profile, preview) => { ready[profile.key] = preview; });
  if (Object.keys(errors).length) return { results, errors };
  const stored = await Promise.allSettled(profiles.map(profile => {
    const { input, hash } = ready[profile.key];
    return writePublicationCover(draftKey, input.publication_slot, current, async () => {
      const { artwork } = await client.renderCover({ ...input, preview_only: false, expected_render_input_hash: hash });
      const problem = coverProfileProblem(artwork?.file, profile, platform);
      if (!coverResultMatches(artwork, input) || artwork.render_input_hash !== hash) throw new Error('封面与当前配置不一致，请重新生成');
      if (problem) throw new Error(problem);
      return artwork;
    });
  }));
  if (current()) apply(stored, (profile, artwork) => { if (artwork) results[profile.key] = artwork; });
  return { results, errors };
}
