<script setup>
import { ref, nextTick } from 'vue'
import { useMediaQuery } from '../../../src/shared/composables/useMediaQuery.js'
import BrandLogo from '../../../src/shared/ui/BrandLogo.vue'
import SidebarMenu from '../../../src/shared/ui/SidebarMenu.vue'
import { commonGalleryPath } from '../../common/routes.js'
import { navigationGroups, operationURL, readOperationRoute } from './routes.js'
import { prototypePeople } from './prototypeSession.js'

defineProps({ page: String, actor: String, localEnabled: { type: Boolean, default: true } })
const emit = defineEmits(['navigate', 'actor-change'])
const narrow = useMediaQuery('(max-width: 680px)')
const side = ref(null)
const trigger = ref(null)
const menuItems = navigationGroups.map(group => ({
  value: group.id,
  title: group.label,
  icon: group.icon,
  children: group.pages.map(page => ({ title: page.label, path: operationURL(page.id) })),
}))
const defaultExpanded = ['discovery', 'production']
const home = operationURL('materials')

function close() {
  if (!side.value?.open) return
  side.value.close()
  nextTick(() => trigger.value?.$el.focus())
}

function navigate(path) {
  close()
  emit('navigate', readOperationRoute(new URL(path, location.origin)).page)
}

function handleActor(event, actor) {
  const value = event.target.value
  event.target.value = actor
  close()
  emit('actor-change', value)
}
</script>

<template>
  <t-button v-if="narrow" ref="trigger" class="operations-menu-toggle" variant="text" aria-label="展开菜单" @click="side.showModal()">
    <t-icon name="menu-unfold" />
  </t-button>
  <component :is="narrow ? 'dialog' : 'aside'" ref="side" class="operations-nav" aria-label="内容运营导航"
    @cancel.prevent="close" @click="event => { if (narrow && event.target === side) close() }">
    <div class="operations-nav-body">
      <div class="operations-brand-row">
        <a :href="home" class="operations-brand" @click.prevent="navigate(home)">
          <BrandLogo image="/example/proto/publishing-design/logo.png" />
        </a>
        <t-button v-if="narrow" variant="text" aria-label="关闭菜单" @click="close">
          <t-icon name="close" />
        </t-button>
      </div>
      <SidebarMenu :items="menuItems" :active-path="operationURL(page)" :default-expanded="defaultExpanded"
        storage-key="wt-media:prototype-sidebar-expanded-groups" @navigate="navigate" />
      <footer class="operations-nav-footer">
        <label class="operations-actor">
          <span>当前使用者 · 原型演示</span>
          <select :value="actor" aria-label="当前使用者" @change="handleActor($event, actor)">
            <option v-for="person in prototypePeople" :key="person.id" :value="person.name">{{ person.name }} · {{ person.role }}</option>
          </select>
        </label>
        <a :href="`${commonGalleryPath}/`" class="operations-footer-link" @click="close">
          <t-icon name="view-module" /><span>公共组件画廊</span>
        </a>
        <a v-if="localEnabled" :href="operationURL('settings')" class="operations-nav-link operations-footer-link operations-settings-entry"
          :aria-current="page === 'settings' ? 'page' : undefined" @click.prevent="navigate(operationURL('settings'))">
          <t-icon name="setting" /><span>桌面设置</span>
        </a>
      </footer>
    </div>
  </component>
</template>

<style scoped>
.operations-nav {
  position: fixed;
  inset: 0 auto 0 0;
  z-index: 100;
  width: var(--operations-sidebar-width);
  height: 100dvh;
  box-sizing: border-box;
  margin: 0;
  padding: 0;
  border: 0;
  border-right: 1px solid rgba(0, 0, 0, .04);
  background: #FAFAF8;
  color: var(--wt-color-text-primary);
  font: 14px/1.6 var(--wt-font-family);
}
.operations-nav-body { display: flex; flex-direction: column; height: 100%; }
.operations-brand-row { flex: none; display: flex; align-items: center; justify-content: space-between; height: 76px; padding: 0 20px; }
.operations-brand { display: inline-flex; text-decoration: none; }
.operations-nav-footer { flex: none; padding: 12px 16px 16px; border-top: 1px solid var(--wt-border); }
.operations-actor { display: flex; flex-direction: column; gap: 6px; color: var(--wt-text-secondary); font-size: 11px; }
.operations-actor select { padding: 6px 4px; width: 100%; border: 1px solid var(--td-component-border); border-radius: 4px; background: var(--td-bg-color-container); color: var(--wt-text-primary); font: 12px var(--wt-font-family); }
.operations-footer-link { display: flex; align-items: center; gap: 10px; min-height: 36px; margin-top: 8px; padding: 8px; border-radius: var(--wt-radius-md); color: var(--wt-text-secondary); text-decoration: none; }
.operations-footer-link:hover { background: var(--wt-bg-hover); }
.operations-settings-entry[aria-current] { background: var(--wt-primary-light); color: var(--wt-primary); }
.operations-menu-toggle { position: fixed; top: 12px; left: 12px; z-index: 110; }
.operations-nav::backdrop { background: rgba(0, 0, 0, .35); }
@media (max-width: 680px) {
  .operations-nav { width: 248px; max-height: 100dvh; max-width: 85vw; }
  .operations-nav:not([open]) { display: none; }
}
</style>
