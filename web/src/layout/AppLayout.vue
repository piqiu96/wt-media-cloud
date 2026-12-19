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
import SidebarMenu, { findMenuTrail } from '../shared/ui/SidebarMenu.vue'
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
      { title: '复刻任务', path: '/work-replication', icon: 'view-list' },
    ]},
    { value: 'interaction', title: '互动管理', icon: 'chat', children: [
      { title: '评论管理', path: '/comments', icon: 'chat' },
      { title: '互动任务', path: '/interact', icon: 'view-list' },
      { title: '评论模板', path: '/comment-templates', icon: 'root-list' },
    ]},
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

const activeMenuTrail = computed(() => findMenuTrail(allItems.value, route.path))
const breadcrumbItems = computed(() => activeMenuTrail.value.length
  ? activeMenuTrail.value.map((item) => item.title)
  : [route.meta?.title || String(route.name || '')])

function navigate(path) {
  if (path) router.push(path)
}

async function logout() {
  try {
    await sessionClient.logout(currentUser.value?.id)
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
      <SidebarMenu
        :items="allItems"
        :active-path="route.path"
        :collapsed="collapsed"
        :storage-key="SIDEBAR_EXPANDED_GROUPS_KEY"
        @navigate="navigate"
      />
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
