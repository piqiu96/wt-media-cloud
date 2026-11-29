<script setup>
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { canRunLocalAgent, canUseLocalAgent, isDesktop } from '../utils.js'
import { SYSTEM_MANAGEMENT_PATHS, canUseDesktopEnv, canViewSystemPath } from '../shared/utils/roles.js'
import { resolveAppVersion } from '../shared/utils/appVersion.js'
import { createSessionClient } from '../shared/api/session.js'
import DownloadCentreDrawer from '../modules/transfer/DownloadCentreDrawer.vue'
import { useDownloadCentre } from '../modules/transfer/downloadCentre.js'
import BrandLogo from '../shared/ui/BrandLogo.vue'
import SystemAvatar from '../shared/ui/SystemAvatar.vue'
import WorkEnvPill from '../apps/desktop/features/local-agent/WorkEnvPill.vue'

const route = useRoute()
const router = useRouter()
const downloadCentre = useDownloadCentre()
const narrowViewport = window.matchMedia('(max-width: 760px)')
const collapsed = ref(narrowViewport.matches)
function syncNavigationSize(event) { collapsed.value = event.matches }
narrowViewport.addEventListener('change', syncNavigationSize)
watch(() => route.path, () => { if (narrowViewport.matches) collapsed.value = true })
const SIDEBAR_EXPANDED_GROUPS_KEY = 'wt-media:sidebar-expanded-groups'
const expandedGroups = ref(readExpandedGroups())
const sessionClient = createSessionClient()
const currentUser = ref(null)
const appVersion = ref('')

const menuItems = [
  { value: 'discovery', title: '内容挖掘', icon: 'browse', children: [
    { title: '内容池', path: '/content-pool', icon: 'browse' },
    { title: '挖掘策略', path: '/discovery-strategies', icon: 'setting' },
    { title: '挖掘任务', path: '/crawl-tasks', icon: 'time' },
  ] },
  { value: 'production', title: '内容生产', icon: 'browse-gallery', children: [
    { title: '素材库', path: '/material-library', icon: 'browse-gallery' },
    { title: '我的素材', path: '/my-material', icon: 'file-icon' },
    { title: '合成策略', path: '/compose-strategy', icon: 'setting' },
    { title: '合成任务', path: '/compose', icon: 'play-circle' },
    { title: '成片管理', path: '/finished-media', icon: 'video' },
  ] },
  { value: 'operations', title: '运营执行', icon: 'send', children: [
    { value: 'publishing', title: '发布管理', icon: 'send', children: [
      { title: '发布计划', path: '/publish-plans', icon: 'calendar' },
      { title: '发布批次', path: '/publish-batches', icon: 'view-list' },
      { title: '发布任务', path: '/publish', icon: 'send' },
    ] },
    { value: 'work-management', title: '作品管理', icon: 'video', children: [
      { title: '作品列表', path: '/work', icon: 'video' },
    ]},
    { title: '互动管理', path: '/interact', icon: 'chat' },
  ] },
  { value: 'operation-resources', title: '运营资源', icon: 'folder', children: [
    { title: '浏览器窗口', path: '/browser-windows', icon: 'desktop' },
    { title: '代理管理', path: '/proxies', icon: 'link' },
    { title: '社媒账号', path: '/accounts', icon: 'user' },
  ] },
  { value: 'operation-tools', title: '运营工具', icon: 'tools', children: [
    { title: '封面模板', path: '/cover-template', icon: 'image' },
    { title: '图片库', path: '/image-library', icon: 'image' },
    { title: '视频库', path: '/video-library', icon: 'video' },
    { title: '文件管理', path: '/files', icon: 'folder' },
  ] },
  { value: 'system', title: '系统管理', icon: 'setting', children: [
    { title: '用户管理', path: '/users', icon: 'user-setting' },
    { title: '运营团队', path: '/operation-teams', icon: 'view-organization' },
    { title: '类目管理', path: '/categories', icon: 'categorypad' },
  ] },
]

// 浏览器窗口是运营/高级运营的桌面端本机资源；开户仍是普通运营专属。代理列表
// 与网页版一致，不再受本机页面可见性限制。
const localOnlyPaths = new Set(['/browser-windows'])
const localAgentAllowed = computed(() => canUseLocalAgent(currentUser.value))
// 顶栏的本机执行状态给真正会拉起 sidecar 的角色（运营 + 高级运营），与本地专属
// 页面的可见性不是同一件事：高级运营能进窗口和代理，但进不了开户。
const localAgentRunnable = computed(() => canRunLocalAgent(currentUser.value))
const desktopEnvAllowed = computed(() => canUseDesktopEnv(currentUser.value))

async function refreshUser() {
  try {
    currentUser.value = await sessionClient.me()
  } catch {
    currentUser.value = null
  }
}
onMounted(async () => {
  appVersion.value = await resolveAppVersion()
  await refreshUser()
  window.addEventListener('wt-media:profile-updated', refreshUser)
})
onUnmounted(() => {
 window.removeEventListener('wt-media:profile-updated', refreshUser)
 narrowViewport.removeEventListener('change', syncNavigationSize)
})

const allItems = computed(() => {
  const hiddenPaths = new Set()
  if (isDesktop() && !localAgentAllowed.value) {
    for (const path of localOnlyPaths) hiddenPaths.add(path)
  }
  // 系统管理：用户管理仅管理员；运营团队 / 类目管理 高级运营 + 管理员。
  // Cloud Web 与 Desktop 走同一条规则。
  for (const path of SYSTEM_MANAGEMENT_PATHS) {
    if (!canViewSystemPath(currentUser.value?.role, path)) hiddenPaths.add(path)
  }
  const sourceItems = menuItems
  return sourceItems
    .map((item) => {
      if (!item.children) return hiddenPaths.has(item.path) ? null : item
      const children = item.children.filter((child) => !hiddenPaths.has(child.path))
      return children.length > 0 ? { ...item, children } : null
    })
    .filter(Boolean)
})

function findMenuTrail(items, path) {
  for (const item of items) {
    if (item.path === path) return [item]
    const children = item.children ? findMenuTrail(item.children, path) : []
    if (children.length) return [item, ...children]
  }
  return []
}

const activeMenuTrail = computed(() => findMenuTrail(allItems.value, route.path))
const breadcrumbItems = computed(() => activeMenuTrail.value.length
  ? activeMenuTrail.value.map((item) => item.title)
  : [route.meta?.title || String(route.name || '')])

watch(activeMenuTrail, (trail) => {
  const activeGroups = trail.filter((item) => item.children).map((item) => item.value)
  const missingGroups = activeGroups.filter((value) => !expandedGroups.value.includes(value))
  if (missingGroups.length) expandedGroups.value = [...expandedGroups.value, ...missingGroups]
}, { immediate: true })

watch(expandedGroups, (groups) => {
  try {
    localStorage.setItem(SIDEBAR_EXPANDED_GROUPS_KEY, JSON.stringify(groups))
  } catch {
    // Keep navigation usable if browser storage is unavailable.
  }
}, { deep: true })

function readExpandedGroups() {
  try {
    const storedGroups = JSON.parse(localStorage.getItem(SIDEBAR_EXPANDED_GROUPS_KEY) || '[]')
    return Array.isArray(storedGroups) ? storedGroups.filter((group) => typeof group === 'string') : []
  } catch {
    return []
  }
}

function navigate(path) {
  if (path) router.push(path)
}

async function logout() {
  try {
    await sessionClient.logout()
  } finally {
    currentUser.value = null
    router.replace('/login')
  }
}
</script>

<template>
  <t-layout class="app-shell">
    <t-aside class="app-aside" :width="collapsed ? '64px' : '248px'">
      <div class="sidebar-header" :class="{ 'is-collapsed': collapsed }" @click="router.push('/')">
        <BrandLogo :compact="collapsed" />
        <div v-if="!collapsed" class="sidebar-meta">
          <span class="sidebar-env">{{ isDesktop() ? '桌面端' : '网页版' }}</span>
          <span v-if="isDesktop() && appVersion" class="sidebar-version">v{{ appVersion }}</span>
        </div>
      </div>
      <div class="business-navigation">
      <t-menu
        :value="route.path"
        :collapsed="collapsed"
        theme="light"
        v-model:expanded="expandedGroups"
        @change="navigate"
      >
        <template v-for="item in allItems" :key="item.path || item.value">
          <t-submenu v-if="item.children" :value="item.value" :title="item.title">
            <template #icon>
              <t-icon :name="item.icon" />
            </template>
            <template v-for="child in item.children" :key="child.path || child.value">
              <t-submenu v-if="child.children" :value="child.value" :title="child.title">
                <t-menu-item v-for="page in child.children" :key="page.path" :value="page.path">
                  {{ page.title }}
                </t-menu-item>
              </t-submenu>
              <t-menu-item v-else :value="child.path">
                {{ child.title }}
              </t-menu-item>
            </template>
          </t-submenu>
          <t-menu-item v-else :value="item.path">
            <template #icon>
              <t-icon :name="item.icon" />
            </template>
            {{ item.title }}
          </t-menu-item>
        </template>
      </t-menu>
      </div>
      <div v-if="isDesktop() && desktopEnvAllowed" class="desktop-utility">
        <button type="button" class="desktop-settings-link" :class="{ 'is-active': route.path === '/settings' }" :aria-current="route.path === '/settings' ? 'page' : undefined" :title="collapsed ? '桌面设置' : undefined" aria-label="桌面设置" @click="router.push('/settings')">
          <t-icon name="setting" /><span v-if="!collapsed">桌面设置</span>
        </button>
      </div>
    </t-aside>

    <t-layout class="app-main">
      <t-header class="topbar">
        <div style="display:flex; align-items:center; gap:12px">
          <t-button variant="text" @click="collapsed = !collapsed">
            <t-icon :name="collapsed ? 'menu-unfold' : 'menu-fold'" />
          </t-button>
          <t-breadcrumb aria-label="当前页面位置">
            <t-breadcrumb-item v-for="item in breadcrumbItems" :key="item">{{ item }}</t-breadcrumb-item>
          </t-breadcrumb>
        </div>
        <div style="display:flex; gap:8px; align-items:center">
          <!--
            下载中心挂在顶栏而不是素材库里：一条下载可以来自素材库、我的素材或日后的
            成片导出，它不属于其中任何一页。面板本身只有一份（modules/transfer），
            页面用 `useDownloadCentre().open()` 把它叫出来。
          -->
          <WorkEnvPill v-if="isDesktop() && localAgentRunnable" />
          <t-button variant="text" @click="downloadCentre.open">
            <t-icon name="download" />
            下载中心
          </t-button>
          <t-dropdown trigger="click">
            <button type="button" class="profile-trigger" aria-label="打开个人菜单">
              <SystemAvatar :avatar-id="currentUser?.avatar_id || 'sky'" :size="30" />
              <span class="profile-name">{{ currentUser?.nickname || currentUser?.username || '我的账号' }}</span>
              <t-icon name="chevron-down" />
            </button>
            <t-dropdown-menu>
              <t-dropdown-item @click="router.push('/personal-info')">我的账号</t-dropdown-item>
              <t-dropdown-item @click="logout">退出</t-dropdown-item>
            </t-dropdown-menu>
          </t-dropdown>
        </div>
      </t-header>

      <t-content class="content-area">
        <router-view />
      </t-content>

      <DownloadCentreDrawer />
    </t-layout>
  </t-layout>
</template>

<style scoped>
.app-shell { height: 100%; }
.app-aside {
  height: 100%;
  display: flex;
  flex-direction: column;
  overflow: hidden;
  flex-shrink: 0;
  background: #FAFAF8;
  border-right: 1px solid rgba(0, 0, 0, 0.04);
  font-family: "PingFang SC", "Microsoft YaHei", "Noto Sans SC", sans-serif;
  transition: width 0.2s ease;
}
/* Only content-area scrolls. Hidden overflow lets focusing a table action
   scroll this shell sideways and move the footer across the sidebar. */
.app-main { height: 100%; min-width: 0; overflow: clip; }
.business-navigation { flex: 1; min-height: 0; overflow-y: auto; overflow-x: hidden; }
.desktop-utility { flex: none; padding: 12px 16px; border-top: 1px solid var(--wt-border); }
.desktop-settings-link { display: flex; align-items: center; gap: 10px; width: 100%; min-height: 36px; border: 0; border-radius: 6px; padding: 8px; background: transparent; color: var(--wt-text-secondary); font: inherit; cursor: pointer; white-space: nowrap; }
.desktop-settings-link:hover { background: var(--wt-bg-hover); }
.desktop-settings-link.is-active { background: var(--wt-primary-light, #e8f0ff); color: var(--wt-primary); }
.desktop-settings-link:focus-visible { outline: 2px solid var(--wt-primary); outline-offset: 2px; }
.sidebar-header {
  flex-shrink: 0;
  height: 76px;
  padding: 0 20px;
  display: flex;
  align-items: center;
  gap: 10px;
  box-sizing: border-box;
  cursor: pointer;
}
.sidebar-header.is-collapsed { justify-content: center; padding: 0; }
.sidebar-meta { margin: auto 0 3px; display: flex; flex-direction: column; align-items: flex-end; gap: 1px; }
.sidebar-env, .sidebar-version { color: #9aa8bd; font-size: 11px; line-height: 1.4; white-space: nowrap; }
.profile-trigger { display: inline-flex; align-items: center; gap: 9px; min-height: 38px; padding: 2px 8px 2px 4px; border: 0; border-radius: 9px; color: #243957; background: transparent; cursor: pointer; font: inherit; }
.profile-trigger:hover, .profile-trigger:focus-visible { background: #eff6ff; outline: none; }
.profile-name { max-width: 140px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-weight: 600; }

/* Shared Cloud/Desktop navigation: icons identify top-level sections only. */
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
/* One 16px step for level three; do not accumulate the outer gutter. */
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
.topbar {
  display: flex; align-items: center; justify-content: space-between;
  padding: 0 24px; background: #FFFDFC;
  border-bottom: 1px solid rgba(0, 0, 0, 0.04); height: 52px;
  flex-shrink: 0;
}
.content-area {
  flex: 1; overflow: auto; min-width: 0; min-height: 0;
  padding: 24px; background: var(--td-bg-color-page);
}
.content-area > * { min-width: 0; max-width: 100%; }
@media (max-width: 760px) {
 .app-aside { position:fixed; inset:0 auto 0 0; z-index:20; }
 .app-main { margin-left:64px; }
 .content-area { padding:20px 16px; }
 .topbar { padding:0 8px; }
 .topbar :deep(.t-breadcrumb), .profile-name { display:none; }
}
</style>
