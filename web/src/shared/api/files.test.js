import { describe, expect, it, vi } from 'vitest'
import { createFilesClient } from './files.js'
import { setSessionToken } from './http.js'

describe('operations files', () => {
  it('uploads actual multipart bytes with the Desktop session header', async () => {
    const fetch = vi.fn(async () => new Response(JSON.stringify({ errcode: 0, data: { id: 1 } })))
    const client = createFilesClient({ base: 'https://cloud.example/api/v1', fetch })
    const file = new File(['png bytes'], '原名.png', { type: 'image/png' })
    setSessionToken('desktop-test-session')
    try {
      await client.upload('开头图片', file)
      const [url, options] = fetch.mock.calls[0]
      expect(url).toBe('https://cloud.example/api/v1/files')
      expect(options.headers['X-Session-Token']).toBe('desktop-test-session')
      expect(options.headers['Content-Type']).toBeUndefined()
      expect(options.body.get('name')).toBe('开头图片')
      expect(await options.body.get('file').text()).toBe('png bytes')
    } finally { setSessionToken('') }
  })

  it('validates permanent bucket URLs strictly', () => {
    const client = createFilesClient({ base: 'https://cloud.example/api/v1' })
    const public_url = 'https://wt-media.bucket.example/file-ku/files/upload/image/1_abcdef123456.png'
    expect(client.publicURL({ public_url, name: 'renamed' })).toBe(public_url)
    for (const invalid of [undefined, '', 'http://bucket.example/a', 'javascript:alert(1)', 'https://u:p@bucket.example/a', 'https://bucket.example/a?signature=x', 'https://bucket.example/a#fragment']) {
      expect(() => client.publicURL({ public_url: invalid, resource_path: '/api/v1/file-resources/' + 'a'.repeat(64) })).toThrow('文件链接无效')
    }
  })

  it('reads editable image bytes directly via simple CORS GET without custom headers', async () => {
    const fetch = vi.fn(async () => new Response('image bytes'))
    const client = createFilesClient({ base: 'https://cloud.example/api/v1', fetch })
    const resource_path = 'https://wt-media.bucket.example/file-ku/files/generated/publication/1/abc123.png'
    const { signal } = new AbortController()
    setSessionToken('desktop-test-session')
    try {
      expect(new TextDecoder().decode(await client.readImage({ resource_path }, { signal }))).toBe('image bytes')
      expect(fetch).toHaveBeenCalledWith(resource_path, {
        method: 'GET',
        mode: 'cors',
        credentials: 'omit',
        signal,
      })
    } finally { setSessionToken('') }
  })

  it('reloads the image once when WebKit rejects a cached response without CORS headers', async () => {
    const resource_path = 'https://wt-media.bucket.example/cover.png'
    const fetch = vi.fn().mockRejectedValueOnce(new TypeError('Load failed'))
      .mockResolvedValueOnce(new Response('fresh image'))
    const { signal } = new AbortController()
    const bytes = await createFilesClient({ fetch }).readImage({ resource_path }, { signal })
    expect(new TextDecoder().decode(bytes)).toBe('fresh image')
    expect(fetch).toHaveBeenCalledTimes(2)
    expect(fetch).toHaveBeenNthCalledWith(2, resource_path, {
      method: 'GET', mode: 'cors', credentials: 'omit', signal, cache: 'reload',
    })
  })

  it('stops after one reload and skips retries for cancellations and HTTP errors', async () => {
    const file = { resource_path: 'https://wt-media.bucket.example/cover.png' }
    const fetch = vi.fn().mockRejectedValue(new TypeError('Load failed'))
    const client = createFilesClient({ fetch })
    await expect(client.readImage(file)).rejects.toThrow('Load failed')
    expect(fetch).toHaveBeenCalledTimes(2)
    fetch.mockClear()
    const controller = new AbortController()
    const pending = client.readImage(file, { signal: controller.signal })
    controller.abort()
    await expect(pending).rejects.toThrow()
    expect(fetch).toHaveBeenCalledTimes(1)
    fetch.mockClear().mockResolvedValueOnce(new Response(null, { status: 403 }))
    await expect(client.readImage(file)).rejects.toThrow('图片读取失败（403）')
    expect(fetch).toHaveBeenCalledTimes(1)
  })

  it('supports direct HTTPS URLs for images and Cloud resource paths for videos', () => {
    const client = createFilesClient({ base: 'https://cloud.example/api/v1' })
    const videoPath = '/api/v1/file-resources/' + 'a'.repeat(64)
    expect(client.resourceURL({ resource_path: videoPath })).toBe('https://cloud.example' + videoPath)
    const imageURL = 'https://wt-media.bucket.example/file-ku/files/upload/image/1_abcdef123456.png'
    expect(client.resourceURL({ resource_path: imageURL })).toBe(imageURL)
    expect(() => client.resourceURL({ resource_path: 'http://insecure.example/path' })).toThrow()
    expect(() => client.resourceURL({ resource_path: '/api/v1/file-access/1/2/' + 'a'.repeat(64) })).toThrow()
  })
})
