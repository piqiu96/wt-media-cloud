export function mountResourceReview(book, catalog) {
  const header = document.querySelector('#book-header')
  const bar = document.createElement('header')
  bar.className = 'resource-review'
  bar.innerHTML = `
    <div class="review-brand"><b></b><span>设计评审稿</span></div>
    <details><summary class="scene-switch"><span></span><strong></strong><span aria-hidden="true">⌄</span></summary>
      <div class="resource-catalog"></div>
    </details>
    <nav aria-label="场景翻页"><button type="button">上一屏</button><button type="button">下一屏</button></nav>`
  const picker = bar.querySelector('details')
  const trigger = picker.querySelector('summary')
  const panel = picker.querySelector('.resource-catalog')
  bar.querySelector('.review-brand b').textContent = book.label
  header.before(bar)
  panel.append(header, catalog)

  const definitions = new Map(window.DESIGN_SCENES?.map(scene => [scene.id, scene]))
  const scenes = []
  let group
  for (const item of catalog.children) {
    if (item.matches('.catalog-group')) {
      group = item
      group.hidden = true
    } else if (item.matches('button')) {
      const scene = definitions.get(item.dataset.go)
      item.hidden = Boolean(scene && scene.module !== 'system' && scene.module !== book.module && scene.view !== 'foreground')
      if (!item.hidden) {
        if (group) group.hidden = false
        if (item.matches('[data-go],[data-scene]')) scenes.push(item)
      }
    }
  }

  function syncTitle() {
    const active = catalog.querySelector('.catalog-item.active')
    if (!active) return
    const number = active.querySelector('.catalog-num').textContent.trim().padStart(2, '0')
    const title = header.querySelector('.book-title')?.textContent.split('　').slice(1).join('　')
    trigger.firstElementChild.textContent = number
    trigger.querySelector('strong').textContent = title || active.lastChild.textContent.trim()
  }
  syncTitle()
  new MutationObserver(syncTitle).observe(header, { childList: true, subtree: true })

  const [previous, next] = bar.querySelectorAll('nav button')
  function step(offset) {
    const current = scenes.findIndex(item => item.classList.contains('active'))
    scenes[(current + offset + scenes.length) % scenes.length]?.click()
  }
  previous.onclick = () => step(-1)
  next.onclick = () => step(1)
  window.addEventListener('click', event => {
    if (!picker.open) return
    if (event.target.closest('#catalog button')) {
      picker.open = false
      trigger.focus()
    } else if (!picker.contains(event.target)) picker.open = false
  }, true)
  window.addEventListener('keydown', event => {
    if (!picker.open || event.key !== 'Escape') return
    event.stopPropagation()
    picker.open = false
    trigger.focus()
  }, true)
}
