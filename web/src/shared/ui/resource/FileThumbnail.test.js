import { createSSRApp } from 'vue'
import { renderToString } from 'vue/server-renderer'
import { describe, expect, it } from 'vitest'
import FileThumbnail from './FileThumbnail.vue'

describe('FileThumbnail', () => {
  it('renders native lazy img directly from thumbnailUrl before publicUrl', async () => {
    const html = await renderToString(
      createSSRApp(FileThumbnail, {
        thumbnailUrl: 'https://wt-media.bucket.example/file-ku/files/thumbnail/1_abcdef123456.webp',
        publicUrl: 'https://wt-media.bucket.example/file-ku/files/upload/image/1_abcdef123456.png',
      }),
    )
    expect(html).toContain('loading="lazy"')
    expect(html).toContain('decoding="async"')
    expect(html).toContain('https://wt-media.bucket.example/file-ku/files/thumbnail/1_abcdef123456.webp')
  })

  it('prefers preferredSrc when supplied and falls back to placeholder when empty', async () => {
    const withPreferred = await renderToString(
      createSSRApp(FileThumbnail, {
        preferredSrc: 'https://platform.example/cover.jpg',
        thumbnailUrl: 'https://wt-media.bucket.example/file-ku/files/thumbnail/1_abcdef123456.webp',
      }),
    )
    expect(withPreferred).toContain('https://platform.example/cover.jpg')

    const empty = await renderToString(createSSRApp(FileThumbnail, {}))
    expect(empty).not.toContain('<img')
  })
})
