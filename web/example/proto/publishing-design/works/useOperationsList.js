import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'

export function useOperationsList(name, defaults, rows, insideList = () => true) {
  const storageKey = `operations-list:${name}`
  let saved
  try { saved = JSON.parse(sessionStorage.getItem(storageKey) || 'null') } catch { saved = null }
  const filters = reactive({ ...defaults, ...saved?.filters })
  const applied = reactive({ ...defaults, ...(saved?.applied || saved?.filters) })
  const page = ref(saved?.page || 1), pageSize = ref([10, 20, 50].includes(saved?.pageSize) ? saved.pageSize : 10)
  const pages = computed(() => Math.max(1, Math.ceil(rows().length / pageSize.value)))
  const visible = computed(() => rows().slice((page.value - 1) * pageSize.value, page.value * pageSize.value))
  function apply() {
    Object.assign(applied, filters)
    page.value = 1
  }
  function reset() {
    Object.assign(filters, defaults)
    apply()
  }
  watch(pageSize, () => { page.value = 1 })
  onMounted(() => watch(pages, max => { page.value = Math.min(page.value, max) }))
  function remember() {
    saved = { filters: { ...filters }, applied: { ...applied }, page: page.value, pageSize: pageSize.value, scroll: window.scrollY }
    sessionStorage.setItem(storageKey, JSON.stringify(saved))
  }
  function restore() { nextTick(() => window.scrollTo(0, saved?.scroll || 0)) }
  onMounted(restore)
  onBeforeUnmount(() => { if (insideList()) remember() })
  return { filters, applied, apply, page, pageSize, visible, remember, restore, reset }
}
