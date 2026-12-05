<script setup>
import { computed, ref, watch } from 'vue'

const props = defineProps({
  items: { type: Array, required: true },
  activePath: { type: String, required: true },
  collapsed: Boolean,
  storageKey: { type: String, required: true },
  defaultExpanded: { type: Array, default: () => [] },
})
defineEmits(['navigate'])

function readExpandedGroups() {
  try {
    const saved = JSON.parse(localStorage.getItem(props.storageKey) || 'null')
    if (Array.isArray(saved)) return saved.filter(value => typeof value === 'string')
  } catch {}
  return [...props.defaultExpanded]
}

const expandedGroups = ref(readExpandedGroups())
const activeMenuTrail = computed(() => findMenuTrail(props.items, props.activePath))
watch(activeMenuTrail, trail => {
  const missing = trail.filter(item => item.children && !expandedGroups.value.includes(item.value))
  if (missing.length) expandedGroups.value = [...expandedGroups.value, ...missing.map(item => item.value)]
}, { immediate: true })

watch(expandedGroups, groups => {
  try {
    localStorage.setItem(props.storageKey, JSON.stringify(groups))
  } catch {}
})
</script>

<script>
export function findMenuTrail(items, path) {
  for (const item of items) {
    if (item.path === path) return [item]
    const children = item.children ? findMenuTrail(item.children, path) : []
    if (children.length) return [item, ...children]
  }
  return []
}
</script>

<template>
  <nav class="business-navigation" aria-label="功能菜单">
    <t-menu :value="activePath" :collapsed="collapsed" theme="light" v-model:expanded="expandedGroups"
      @change="$emit('navigate', $event)">
      <template v-for="item in items" :key="item.path || item.value">
        <t-submenu v-if="item.children" :value="item.value">
          <template #icon><t-icon :name="item.icon" /></template>
          <template #title>
            <button class="sidebar-group-trigger" type="button" :aria-expanded="expandedGroups.includes(item.value)">{{ item.title }}</button>
          </template>
          <template v-for="child in item.children" :key="child.path || child.value">
            <t-submenu v-if="child.children" :value="child.value">
              <template #title>
                <button class="sidebar-group-trigger" type="button" :aria-expanded="expandedGroups.includes(child.value)">{{ child.title }}</button>
              </template>
              <t-menu-item v-for="page in child.children" :key="page.path" :value="page.path">
                <a :href="page.path" @click.prevent :aria-current="activePath === page.path ? 'page' : undefined">{{ page.title }}</a>
              </t-menu-item>
            </t-submenu>
            <t-menu-item v-else :value="child.path">
              <a :href="child.path" @click.prevent :aria-current="activePath === child.path ? 'page' : undefined">{{ child.title }}</a>
            </t-menu-item>
          </template>
        </t-submenu>
        <t-menu-item v-else :value="item.path">
          <template #icon><t-icon :name="item.icon" /></template>
          <a :href="item.path" @click.prevent :aria-current="activePath === item.path ? 'page' : undefined">{{ item.title }}</a>
        </t-menu-item>
      </template>
    </t-menu>
  </nav>
</template>

<style scoped>
.business-navigation {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  overflow-x: hidden;
  font-family: "PingFang SC", "Microsoft YaHei", "Noto Sans SC", sans-serif;
}
.sidebar-group-trigger {
  padding: 0;
  border: 0;
  background: transparent;
  color: inherit;
  font: inherit;
  cursor: pointer;
}
.business-navigation a {
  display: block;
  color: inherit;
  text-decoration: none;
}
.business-navigation :is(a, button):focus-visible {
  outline: 2px solid var(--td-brand-color);
  outline-offset: -2px;
}
:deep(.t-default-menu) {
  width: 100%;
  padding: 4px 0 24px;
  background: transparent;
  font-family: inherit;
  transition: width 0.2s ease;
}
:deep(.t-default-menu .t-menu__item) {
  box-sizing: border-box;
  height: 42px;
  margin: 0 12px;
  padding: 0 12px;
  border-radius: 7px;
  color: #414957;
  font-size: 15px;
  font-weight: 500;
  line-height: 42px;
  transition: background-color 0.2s ease, color 0.2s ease;
}
:deep(.t-default-menu .t-menu > .t-submenu + .t-submenu) { margin-top: 10px; }
:deep(.t-default-menu .t-menu__item .t-icon) {
  width: 18px;
  height: 18px;
  margin-right: 10px;
  color: #77808D;
  font-size: 18px;
}
:deep(.t-default-menu .t-menu__item:hover:not(.t-is-active):not(.t-is-disabled)),
:deep(.t-default-menu .t-submenu > .t-menu__item:hover) {
  background: #F0F1EE;
}
:deep(.t-default-menu .t-submenu > .t-menu__item.t-is-opened),
:deep(.t-default-menu .t-submenu.t-is-active > .t-menu__item) {
  color: #414957;
  background: transparent;
}
:deep(.t-default-menu .t-submenu.t-is-active > .t-menu__item .t-icon) { color: #77808D; }
:deep(.t-default-menu .t-menu__sub) {
  margin: 2px 12px 0 40px;
  padding: 0;
  overflow: hidden;
  transition: height 0.2s ease;
}
:deep(.t-default-menu:not(.t-is-collapsed) .t-menu__sub .t-menu__sub) {
  margin: 2px 0 2px 16px;
}
:deep(.t-default-menu .t-menu__sub .t-menu__item) {
  margin: 0;
  padding: 0 12px;
  color: #566171;
  font-weight: 400;
}
:deep(.t-default-menu .t-menu__sub .t-submenu > .t-menu__item) { color: #566171; }
:deep(.t-default-menu .t-menu__sub .t-menu__item.t-is-active:not(.t-is-opened)) {
  padding-left: 9px;
  border-left: 3px solid #2563EB;
  border-radius: 7px;
  color: #2563EB;
  background: #EDF1F8;
  font-weight: 500;
}
:deep(.t-default-menu .t-menu__item .t-fake-arrow) {
  width: 13px;
  height: 13px;
  color: #77808D;
  opacity: 1;
  transition: transform 0.2s ease;
}
:deep(.t-default-menu.t-is-collapsed .t-menu .t-menu__item) { margin: 1px 10px; padding: 0; }
:deep(.t-default-menu.t-is-collapsed .t-menu__item .t-icon) { margin-right: 0; }
</style>
