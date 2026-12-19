// Desktop 路由 — 含业务页面 + Desktop 独有页面，不含 Cloud 管理页面
import { createRouter, createWebHistory } from "vue-router"

// The table is exported rather than built inside `createDesktopRouter`, because
// building a router needs a browser history and the routes do not. A page's
// wiring — its path, its name, and that its component file is where it says it
// is — is then checkable without a DOM, which is the only environment the test
// runner here has (`localSettingsWiring.test.js`).
export const desktopRoutes = [
  { path: "/login", name: "Login", component: () => import("../../modules/auth/pages/LoginPage.vue") },
  { path: "/task-logs/:kind/:id", name: "TaskLog", component: () => import("../../modules/tasklogs/TaskLogPage.vue") },
  {
    path: "/",
    component: () => import("../../layout/AppLayout.vue"),
    children: [
      { path: "", name: "Dashboard", component: () => import("../../modules/dashboard/pages/DashboardPage.vue") },
      { path: "personal-info", name: "PersonalInfo", component: () => import("../../modules/auth/pages/PersonalInfoPage.vue"), meta: { title: '我的账号' } },
      { path: "discovery", redirect: "/content-pool" },
      { path: "content-pool", name: "ContentPool", component: () => import("../../modules/contentpool/pages/ContentPoolPage.vue") },
      { path: "discovery-strategies", name: "DiscoveryStrategies", component: () => import("../../modules/contentpool/pages/DiscoveryStrategiesPage.vue") },
      { path: "crawl-tasks", name: "CrawlTasks", component: () => import("../../modules/contentpool/pages/CrawlTasksPage.vue") },
      { path: "material-library", name: "MaterialLibrary", component: () => import("../../modules/materials/pages/MaterialLibraryPage.vue") },
      { path: "my-material", name: "MyMaterial", component: () => import("../../modules/materials/pages/MyMaterialsPage.vue") },
      { path: "compose-strategy", name: "ComposeStrategy", component: () => import("../../modules/compose/pages/ComposeStrategyPage.vue") },
      { path: "compose", name: "Compose", component: () => import("../../modules/compose/pages/ComposeTasksPage.vue") },
      { path: "finished-media", name: "FinishedMedia", component: () => import("../../modules/compose/pages/MyOutputsPage.vue") },
      { path: "work", name: "Work", component: () => import("../../modules/work/pages/WorkPage.vue") },
      { path: "work-replication", name: "WorkReplication", component: () => import("../../modules/work/pages/ReplicationPage.vue") },
      { path: "publish-plans", name: "PublishPlans", component: () => import("../../modules/publication/pages/PublishingPlansPage.vue") },
      { path: "publish-batches", name: "PublishBatches", component: () => import("../../modules/publication/pages/PublishingBatchesPage.vue") },
      { path: "publish", name: "Publish", component: () => import("../../modules/publication/pages/PublishingPage.vue") },
      { path: "interact", name: "Interact", component: () => import("../../modules/interaction/InteractionTaskPage.vue") },
      { path: "comments", name: "Comments", component: () => import("../../modules/interaction/CommentsPage.vue") },
      { path: "comment-templates", name: "CommentTemplates", component: () => import("../../modules/interaction/CommentTemplatesPage.vue") },
      { path: "cover-template", name: "CoverTemplate", component: () => import("../../modules/image/pages/CoverTemplatePage.vue") },
      { path: "image-library", name: "ImageLibrary", component: () => import("../../modules/image/pages/ImageLibraryPage.vue") },
      { path: "video-library", name: "VideoLibrary", component: () => import("../../modules/files/pages/VideoLibraryPage.vue") },
      { path: "files", name: "Files", component: () => import("../../modules/files/pages/FilesPage.vue") },
      { path: "stats", name: "Stats", component: () => import("../../shared/ui/ComingSoon.vue") },
      // 社媒账号三角色可见（本地操作按账号归属在页面内判定）；浏览器窗口与代理对
      // 运营和高级运营开放（D08），开户仍是普通运营的本机执行面；其余角色由
      // main.ts 拦回内容池。
      { path: "accounts", name: "Accounts", component: () => import("../../modules/accounts/pages/AccountsPage.vue") },
      { path: "browser-windows", name: "BrowserWindows", component: () => import("../../modules/profiles/pages/ProfilesPage.vue"), meta: { localOnly: true } },
      { path: "proxies", name: "Proxies", component: () => import("../../modules/proxy/pages/ProxyPage.vue") },
      // 系统管理复用 Cloud 的同一批组件文件，而不是在 Desktop 再写一套。
      { path: "users", name: "Users", component: () => import("../cloud/pages/users/UsersPage.vue") },
      { path: "operation-teams", name: "OperationTeams", component: () => import("../cloud/pages/users/TeamsPage.vue") },
      { path: "categories", name: "Categories", component: () => import("../cloud/pages/users/CategoriesPage.vue") },
      // Desktop 独有页面
      { path: "logs", name: "LocalLogs", redirect: { path: "/settings", query: { tab: "log" } } },
      { path: "settings", name: "LocalSettings", meta: { title: "桌面设置" }, component: () => import("./features/local-settings/LocalSettingsPage.vue") },
    ],
  },
]

export function createDesktopRouter() {
  const router = createRouter({
    history: createWebHistory(),
    routes: desktopRoutes,
  })

  return router
}
