import { describe, expect, it, vi } from 'vitest';
import { publicationCropRect, renderPublicationCovers, selectPublicationTemplates, writePublicationCover } from './publicationCoverEdits.js';

const sharedTemplate = { id: '1', enabled: true, published_revision: 2, canvas_width: 1280, canvas_height: 720, category_ids: [], published_config: { backgroundMode: 'business' } };
const portraitTemplate = { ...sharedTemplate, id: '2', canvas_width: 720, canvas_height: 960, category_ids: ['9'] };
const specificTemplate = { ...sharedTemplate, id: '3', category_ids: ['9'] };

it('prefers category templates even across pages and keeps other platforms and ratios out', async () => {
  const listCoverTemplate = vi.fn(async ({ page }) => ({
    items: page === 1 ? [sharedTemplate, portraitTemplate, { ...specificTemplate, platform_codes: ['bilibili'] },
      { ...specificTemplate, id: '5', canvas_width: 640, canvas_height: 360 }]
      : [specificTemplate, { ...portraitTemplate, id: '4', published_revision: 0 }],
    total: 101,
  }));
  const profiles = [{ key: 'horizontal', aspect: [16, 9] }, { key: 'portrait', aspect: [3, 4] }];
  const result = await selectPublicationTemplates({ listCoverTemplate }, { category: '9', platform: 'baidu', profiles });
  expect(result.horizontal.map(row => row.id)).toEqual(['3', '1']);
  expect(result.portrait).toEqual([portraitTemplate]);
});

it('queues writes to the same draft slot and skips obsolete queued writes', async () => {
  let finish;
  const first = vi.fn(() => new Promise(resolve => { finish = resolve; }));
  const obsolete = vi.fn();
  const latest = vi.fn(() => 'latest');
  const otherSlot = vi.fn(() => 'other');
  const running = writePublicationCover('draft', 'baidu-portrait', () => true, first);
  await Promise.resolve();
  const skipped = writePublicationCover('draft', 'baidu-portrait', () => false, obsolete);
  const final = writePublicationCover('draft', 'baidu-portrait', () => true, latest);
  expect(await writePublicationCover('draft', 'baidu-landscape', () => true, otherSlot)).toBe('other');
  expect(latest).not.toHaveBeenCalled();
  finish('first');
  expect(await running).toBe('first');
  expect(await skipped).toBeUndefined();
  expect(await final).toBe('latest');
  expect(obsolete).not.toHaveBeenCalled();
});

it('centres pixel-exact crops and applies the existing platform minima', () => {
  expect(publicationCropRect({ width: 1280, height: 720 }, { aspect: [3, 4] }, 'baidu')).toEqual({
    x: 370, y: 0, width: 540, height: 720,
  });
  expect(publicationCropRect({ width: 1280, height: 720 }, { aspect: [4, 3] }, 'bilibili', { x: 1, y: 0.5 })).toEqual({
    x: 320, y: 0, width: 960, height: 720,
  });
  expect(() => publicationCropRect({ width: 710, height: 400 }, { aspect: [3, 4] }, 'baidu')).toThrow('414×552');
});

const profiles = [{ key: 'horizontal', aspect: [16, 9] }, { key: 'portrait', aspect: [3, 4] }];
const configs = Object.fromEntries(profiles.map((profile, index) => [profile.key, {
  template_id: String(index + 1), published_revision: 2, title: '短标题', background_mode: 'business', background_source: 'output',
}]));
const settings = { profiles, configs, platform: 'baidu', category: '9', draftKey: 'draft', output: { id: '8', thumbnail: { file_id: '9' } }, current: () => true };
function renderer() {
  return {
    getCoverTemplate: vi.fn(async id => id === '1' ? sharedTemplate : portraitTemplate),
    renderCover: vi.fn(async input => ({ artwork: {
      preview: input.preview_only, row_key: input.row_key, input_revision: input.input_revision,
      render_input_hash: input.template_id.repeat(64),
      snapshot: { template_id: input.template_id, published_revision: 2, title: input.title, background_output_id: '8', background_crop: input.background_crop },
      ...(input.preview_only ? { preview_image: 'cG5n' } : {
        file: { id: '99', resource_path: '/file', metadata: input.template_id === '1' ? { width: 1280, height: 720 } : { width: 720, height: 960 } },
      }),
    } })),
  };
}

describe('paired renders', () => {
  it('previews both and confirms the exact server hashes via one operation', async () => {
    const client = renderer();
    const { results, errors } = await renderPublicationCovers(client, settings);
    expect(errors).toEqual({});
    expect(Object.keys(results)).toEqual(['horizontal', 'portrait']);
    expect(client.renderCover.mock.calls.map(([input]) => [input.publication_slot, input.preview_only, input.expected_render_input_hash])).toEqual([
      ['baidu-landscape', true, undefined], ['baidu-portrait', true, undefined],
      ['baidu-landscape', false, '1'.repeat(64)], ['baidu-portrait', false, '2'.repeat(64)],
    ]);
  });

  it('does not mutate either draft slot if one preview fails', async () => {
    const client = renderer();
    const render = client.renderCover.getMockImplementation();
    client.renderCover.mockImplementation(input => input.template_id === '2' ? Promise.reject(new Error('标题溢出')) : render(input));
    const { results, errors } = await renderPublicationCovers(client, settings);
    expect(results).toEqual({});
    expect(errors.portrait).toBe('标题溢出');
    expect(client.renderCover.mock.calls.every(([input]) => input.preview_only)).toBe(true);
  });

  it('reports the failed write separately from a successfully stored sibling', async () => {
    const client = renderer();
    const render = client.renderCover.getMockImplementation();
    client.renderCover.mockImplementation(input => input.template_id === '2' && !input.preview_only
      ? Promise.reject(new Error('私有存储不可用')) : render(input));
    const { results, errors } = await renderPublicationCovers(client, settings);
    expect(Object.keys(results)).toEqual(['horizontal']);
    expect(errors).toEqual({ portrait: '私有存储不可用' });
  });

  it('does not commit after its source context changes during preview', async () => {
    const client = renderer();
    let current = true;
    const render = client.renderCover.getMockImplementation();
    client.renderCover.mockImplementation(async input => {
      const result = await render(input);
      current = false;
      return result;
    });
    const { results } = await renderPublicationCovers(client, { ...settings, current: () => current });
    expect(results).toEqual({});
    expect(client.renderCover.mock.calls.every(([input]) => input.preview_only)).toBe(true);
  });

  it('passes independent crops through preview and commit, and refuses an unacknowledged crop', async () => {
    const client = renderer();
    const crop = { x: 0.17, y: 0.5 };
    const adjusted = { ...configs, portrait: { ...configs.portrait, background_crop: crop } };
    const { results } = await renderPublicationCovers(client, { ...settings, configs: adjusted });
    expect(results.portrait.snapshot.background_crop).toEqual(crop);
    expect(client.renderCover.mock.calls.map(([input]) => input.background_crop)).toEqual([undefined, crop, undefined, crop]);

    client.renderCover.mockClear();
    const render = client.renderCover.getMockImplementation();
    client.renderCover.mockImplementation(async input => {
      const response = await render(input);
      delete response.artwork.snapshot.background_crop;
      return response;
    });
    const rejected = await renderPublicationCovers(client, { ...settings, configs: adjusted });
    expect(rejected.results).toEqual({});
    expect(rejected.errors.portrait).toContain('未能应用');
    expect(client.renderCover.mock.calls.every(([input]) => input.preview_only)).toBe(true);
  });
});
