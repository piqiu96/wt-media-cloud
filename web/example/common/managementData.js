import { ref } from 'vue'

export const batchStatuses = {
  running: { label: '发布中', tone: 'info' },
  ready: { label: '待发布', tone: 'warning' },
  completed: { label: '已完成', tone: 'success' },
  failed: { label: '发布失败', tone: 'danger' },
}

export const platforms = [
  { value: 'bilibili', label: 'B站' },
  { value: 'baidu', label: '百家号' },
]
export const categories = ['动作', '策略', '竞技']

const names = [
  '春季新品发布', '周末对战集锦', '新手闯关攻略', '荒野地图导览', '赛事高光合集', '阵容搭配指南',
  '新版本实机体验', '限时活动攻略', '城市赛复盘', '支线任务图鉴', '赛季玩法解读', '双人挑战回顾',
  '夜间竞速特辑', '进阶战术拆解', '擂台对决实录', '装备进阶指南', '新地图巡游', '冠军视角特辑',
  '夏日活动预告', '关卡速通技巧', '战队训练片段', '角色外观展示', '资源分配教学', '月度精彩回顾',
]
const people = ['林岚', '许言', '江宁']
const accounts = ['星河游戏社', '北岸攻略站', '青松竞技场']
const statusCycle = ['running', 'ready', 'completed', 'failed']

export const managementRows = ref(names.map((name, index) => {
  const categoryIndex = index % categories.length
  const status = statusCycle[index % statusCycle.length]
  const target = index === 0 ? 3 : 4 + index % 5
  return {
    id: String(101 + index), name, status, target,
    platform: platforms[index % platforms.length].value,
    category: categories[categoryIndex],
    owner: people[categoryIndex],
    createdBy: people[(categoryIndex + 2) % people.length],
    account: accounts[categoryIndex],
    autoPublish: [true, false, null, false][index % 4],
    extendedActions: index === 0,
    published: status === 'completed' ? target : status === 'running' ? 1 : 0,
    scheduled: status === 'running' ? (index === 0 ? 1 : 2) : 0,
    createdAt: '2026-12-01 09:00',
    updatedAt: `2026-12-${String(8 - index % 6).padStart(2, '0')} 10:30`,
  }
}))

let nextBatchId = 101 + managementRows.value.length
const batchTime = new Intl.DateTimeFormat('sv-SE', { dateStyle: 'short', timeStyle: 'short', timeZone: 'Asia/Shanghai' })

export function createBatch(name, source) {
  const id = String(nextBatchId++)
  const now = batchTime.format(new Date())
  return {
    id, name, status: 'ready', target: source?.target ?? 3,
    platform: source?.platform ?? platforms[0].value,
    category: source?.category ?? categories[0],
    account: source?.account ?? accounts[0],
    owner: source?.owner ?? people[0],
    createdBy: people[0],
    autoPublish: null, extendedActions: false, published: 0, scheduled: 0,
    createdAt: now, updatedAt: now,
  }
}

export function updateBatch(batch, changes) {
  Object.assign(batch, changes, { updatedAt: batchTime.format(new Date()) })
}

export function batchMetrics(batch) {
  return [
    { key: 'target', label: '发布目标', value: batch.target, unit: '条' },
    { key: 'published', label: '已公开', value: batch.published, unit: '条', tone: 'success' },
    { key: 'scheduled', label: '已预约', value: batch.scheduled, unit: '条' },
  ]
}
