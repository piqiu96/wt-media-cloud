import { directCover } from './publicationCoverEdits.js';
import { generationInput, matchesCandidateField } from './batchPreparation.js';
import { generationValues, parseBilibiliTags, platformCoverProfiles } from './platformContent.js';
import { coverMatchesProfile, coverReference, coverRenderInput, coverResultMatches, publicationCoverSlot, selectMatchingCover } from './coverPreparation.js';
import { publicationScheduleUTC } from './dateTime.js';

const streamLimit = 50;
const changed = '当前输入已变化，请核对后重试';

async function streamRows(items, send, signal, receive) {
  for (let offset = 0; offset < items.length && !signal?.aborted; offset += streamLimit) {
    const pending = [];
    try {
      await send({ items: items.slice(offset, offset + streamLimit) }, { signal, onEvent({ event, data }) {
        if (!signal?.aborted && (event === 'item_result' || event === 'item_error')) {
          pending.push(receive(event, data));
        }
      } });
    } finally {
      await Promise.all(pending);
    }
  }
}

export async function generateBatchCopy({ rows, platform, fields, instruction, overwrite, current, apply, report, send, signal }) {
  const requests = new Map();
  for (const row of rows) {
    const values = generationValues(platform, row.content, row.cover_title);
    const missing = fields.filter(field => overwrite || !values[field]?.trim());
    if (missing.length) requests.set(row.row_key, generationInput(row, platform, missing, instruction));
  }
  const limits = { title: 80, description: platform === 'bilibili' ? 2000 : 50, tags: 209, topics: 50, cover_title: 100 };
  await streamRows([...requests.values()], send, signal, (event, data) => {
    const request = requests.get(data.row_key);
    if (event === 'item_error') return report(data.row_key, data.message || '文案生成失败');
    const patch = {};
    for (const field of request.fields) {
      if (!matchesCandidateField(current(data.row_key), request, field)) {
        report(data.row_key, changed);
        continue;
      }
      const value = data.result?.content?.[field];
      const length = typeof value === 'string' ? (platform === 'bilibili' && field !== 'cover_title' ? value.length : [...value].length) : Infinity;
      const blankAllowed = field === 'topics' || (field === 'description' && platform === 'bilibili');
      if (length > limits[field] || (!blankAllowed && !value.trim()) || data.result?.field_revisions?.[field] !== request.field_revisions[field]) {
        report(data.row_key, '文案生成结果不完整或超出字数限制');
        continue;
      }
      if (field === 'tags') {
        try { parseBilibiliTags(value); }
        catch (error) { report(data.row_key, error.message); continue; }
      }
      patch[field] = value;
    }
    if (Object.keys(patch).length) apply(data.row_key, patch, []);
  });
}

function coverStillCurrent(row, request, profile, template) {
  return matchesCandidateField(row, request, profile.crop) && matchesCandidateField(row, request, profile.file) && matchesCandidateField(row, request, profile.render) &&
    (!template || matchesCandidateField(row, request, 'cover_title'));
}

const specificationFor = (platform, profile) => platform === 'bilibili'
  ? (profile.key === 'landscape' ? 'recommendation' : 'space')
  : (profile.key === 'landscape' ? 'landscape' : 'portrait');

export async function prepareBatchCovers({ rows, platform, method, configs, overwrite, outputFor, draftKey, current, apply, report, image, signal }) {
  const profiles = platformCoverProfiles(platform);
  const requests = new Map();
  const stock = new Map();
  for (const row of rows) {
    if (signal?.aborted) return;
    const missing = profiles.filter(profile => overwrite || (!row.content[profile.crop] && (!row.content[profile.file] || row.content[profile.file] === '0')));
    if (!missing.length) continue;
    const basis = generationInput(row, platform, ['cover_title', ...missing.flatMap(profile => [profile.file, profile.render, profile.crop])], '');
    const output = outputFor(row);
    const specs = [];
    const covers = [];
    for (const profile of missing) {
      try {
        if (method === 'template') {
          const title = row.cover_title?.trim() || '';
          const { row_key, input_revision, ...input } = coverRenderInput({ ...configs[profile.key], title },
            output && { ...output, id: row.composite_output_id }, row.row_key, row.input_revision);
          specs.push({ ...input, specification: specificationFor(platform, profile) });
          continue;
        }
        const key = `${row.category_id}:${profile.key}`;
        if (method === 'library' && !stock.has(key)) stock.set(key, selectMatchingCover(image, row.category_id, profile, platform));
        const file = method === 'library' ? await stock.get(key) : output?.thumbnail;
        if (!file?.file_id || !file.resource_path) throw new Error('没有符合规格的封面');
        if (!coverStillCurrent(current(row.row_key), basis, profile, false)) throw new Error(changed);
        covers.push({ profile, file: directCover(method === 'library' ? file : { ...file, format: 'png', output_id: row.composite_output_id, origin: 'output' }, profile, platform) });
      } catch (error) { report(row.row_key, `${profile.label} · ${error.message}`); }
    }
    if (covers.length && !signal?.aborted) apply(row.row_key, {}, covers.filter(({ profile }) => coverStillCurrent(current(row.row_key), basis, profile, false)));
    if (specs.length) requests.set(row.row_key, {
      row_key: basis.row_key, input_revision: basis.input_revision, field_revisions: basis.field_revisions,
      platform, category_id: row.category_id, publication_draft_key: draftKey(row), specs,
    });
  }
  await streamRows([...requests.values()], image.renderCover, signal, async (event, data) => {
    if (event === 'item_error') return report(data.row_key, data.message || '封面生成失败');
    const request = requests.get(data.row_key);
    const covers = [];
    for (const { specification, ...spec } of request.specs) {
      const profile = profiles.find(item => specificationFor(platform, item) === specification);
      try {
        const preview = data.result?.artworks?.find(item => item.specification === specification);
        if (!preview?.preview || !preview.render_input_hash || preview.row_key !== request.row_key || preview.input_revision !== request.input_revision)
          throw new Error('封面渲染结果不匹配');
        if (!coverStillCurrent(current(request.row_key), request, profile, true)) throw new Error(changed);
        const input = { ...spec, row_key: request.row_key, input_revision: request.input_revision,
          publication_draft_key: request.publication_draft_key, publication_slot: publicationCoverSlot(platform, profile),
          publication_category_id: request.category_id, expected_render_input_hash: preview.render_input_hash,
        };
        const { artwork } = await image.renderCover(input, { signal });
        if (!coverResultMatches(artwork, input) || artwork.render_input_hash !== preview.render_input_hash || !coverMatchesProfile(artwork.file, profile, platform))
          throw new Error('生成封面与当前规格不符');
        covers.push({ profile, file: artwork.file, render: coverReference(artwork) });
      } catch (error) { if (!signal?.aborted) report(data.row_key, `${profile.label} · ${error.message}`); }
    }
    if (signal?.aborted) return;
    const accepted = covers.filter(({ profile }) => coverStillCurrent(current(request.row_key), request, profile, true));
    if (accepted.length < covers.length) report(data.row_key, changed);
    if (accepted.length) apply(data.row_key, {}, accepted);
  });
}

export function batchSchedule(rows, start, end, overwrite = false) {
  const parse = (input, field) => {
    try {
      const value = Date.parse(publicationScheduleUTC(input));
      if (Number.isFinite(value)) return value;
    } catch {
      // 共享转换严格验证日期，调度表单把错误定位到对应控件。
    }
    throw Object.assign(new Error('请选择有效的北京时间'), { field });
  };
  const first = parse(start, 'start');
  if (first <= Date.now()) throw Object.assign(new Error('请选择未来的开始时间'), { field: 'start' });
  const last = parse(end, 'end');
  if (last < first) throw Object.assign(new Error('结束时间须不早于开始时间'), { field: 'end' });
  const targets = rows.filter(row => overwrite || !row.scheduled_publish_at);
  const minutes = (last - first) / 60_000;
  if (minutes < targets.length - 1) throw Object.assign(new Error('请延长时间区间，确保各条发布时间至少相隔一分钟'), { field: 'end' });
  return targets.map((row, index) => ({
    rowKey: row.row_key,
    time: new Date(first + Math.floor(index * minutes / Math.max(1, targets.length - 1)) * 60_000).toISOString(),
  }));
}
