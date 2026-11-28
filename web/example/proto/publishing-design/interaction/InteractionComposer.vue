<script setup>
import { computed, reactive, ref, watch } from 'vue'
import ResourceOverlay from '../../../../src/shared/ui/resource/ResourceOverlay.vue'
import ResourceSection from '../../../../src/shared/ui/resource/ResourceSection.vue'
import { createInteraction, interactionActions, interactionPlatforms } from '../works/operationsModel.js'
import { feedback } from '../../../../src/shared/ui/feedback/index.js'

const props = defineProps({ visible: Boolean, workIds: Array, works: Array, db: Object, actor: Object, persist: Function })
const emit = defineEmits(['update:visible', 'created'])
const base = reactive({}), individual = reactive({}), suggested = reactive({})
const selected = ref([]), expanded = ref([]), error = ref(''), busy = ref(false)
const fresh = () => ({ accountIds: [], actions: ['点赞'], messages: {} })
const targets = computed(() => props.works.filter(work => selected.value.includes(work.id)))
const platforms = computed(() => [...new Set(targets.value.map(work => work.platform))])
const options = computed(() => props.works.filter(work => interactionPlatforms.includes(work.platform)).map(work => ({ label: `${work.title} · ${work.platform}`, value: work.id })))
const templates = ['这段讲得很清楚。', '学到了，收藏了！', '这个思路可以试一下。']
watch(() => props.visible, visible => {
  if (!visible) return
  Object.keys(base).forEach(key => delete base[key])
  Object.keys(individual).forEach(key => delete individual[key])
  Object.keys(suggested).forEach(key => delete suggested[key])
  selected.value = (props.workIds || []).filter(id => options.value.some(option => option.value === id))
  expanded.value = []
  error.value = ''
}, { immediate: true })
watch(platforms, values => values.forEach(platform => { base[platform] ||= fresh() }), { immediate: true })
const accounts = platform => props.db.accounts.filter(a => a.enabled && a.platform === platform && a.ownerId === props.actor.id).map(a => ({ label: a.name, value: a.id }))
const actions = interactionActions.map(action => ({ label: action, value: action }))
function fill(config) {
  config.accountIds.forEach((id, index) => { config.messages[id] ||= templates[index % templates.length] })
}
const suggestions = work => [
  `「${work.title}」这段讲得很清楚，想看后续实战。`,
  `看了「${work.title}」，最有帮助的是具体操作。`,
  `想了解「${work.title}」里提到的细节。`,
]
function recommend(work) { suggested[work.id] = suggestions(work) }

function toggle(work) {
  if (expanded.value.includes(work.id)) expanded.value = expanded.value.filter(id => id !== work.id)
  else {
    individual[work.id] ||= { accountIds: [...base[work.platform].accountIds], actions: [...base[work.platform].actions], messages: { ...base[work.platform].messages } }
    expanded.value.push(work.id)
  }
}
function reset(work) {
  delete individual[work.id]
  expanded.value = expanded.value.filter(id => id !== work.id)
}
function repeatedComments(config) {
  if (!config?.actions.includes('评论')) return false
  const messages = config.accountIds.map(id => config.messages[id]?.trim()).filter(Boolean)
  return new Set(messages).size < messages.length
}
async function submit() {
  if (busy.value) return
  error.value = ''
  if (!targets.value.length) { error.value = '请至少选择一条作品。'; return }
  const tasks = []
  for (const work of targets.value) {
    try {
      tasks.push(createInteraction(props.db, work, individual[work.id] || base[work.platform], props.actor.id, props.workIds?.some(Boolean) ? '作品列表' : '手动创建'))
    } catch (reason) { error.value = `${work.title} · ${reason.message}`; return }
  }
  busy.value = true
  try {
    props.db.operations.interactions.unshift(...tasks)
    if (!await props.persist()) {
      const ids = new Set(tasks.map(task => task.id))
      props.db.operations.interactions = props.db.operations.interactions.filter(task => !ids.has(task.id))
      error.value = '保存失败，当前配置已保留。'
      return
    }
    feedback.toast.success(`已创建 ${tasks.length} 个互动任务`)
    emit('created', tasks)
    emit('update:visible', false)
  } finally { busy.value = false }
}
</script>

<template>
  <ResourceOverlay :visible="visible" title="发起互动" kind="drawer" :width="960" :busy="busy" form-actions @update:visible="emit('update:visible', $event)">
    <div class="ops-stack">
      <ResourceSection title="目标作品" variant="form"><label class="ops-field">选择作品<t-select :popup-props="{ attach: 'body', zIndex: 5500 }" v-model="selected" multiple filterable :options="options" placeholder="选择一条或多条作品" /></label></ResourceSection>
      <ResourceSection v-for="platform in platforms" :key="platform" :title="`${platform}统一配置`" variant="form">
        <div v-if="base[platform]" class="ops-fields">
          <label>互动账号<t-select :popup-props="{ attach: 'body', zIndex: 5500 }" v-model="base[platform].accountIds" multiple filterable :options="accounts(platform)" /></label>
          <label>互动动作<t-select :popup-props="{ attach: 'body', zIndex: 5500 }" v-model="base[platform].actions" multiple :options="actions" /></label>
          <template v-if="base[platform].actions.includes('评论')">
            <div class="ops-wide"><t-button variant="outline" size="small" @click="fill(base[platform])">填入通用模板</t-button></div>
            <label v-for="id in base[platform].accountIds" :key="id">{{ accounts(platform).find(a => a.value === id)?.label }}的评论<t-textarea v-model="base[platform].messages[id]" /></label>
          </template>
        </div>
      </ResourceSection>
      <ResourceSection v-if="targets.length" title="按作品调整" variant="form">
      <section v-for="work in targets" :key="work.id" class="ops-form-section">
        <div class="ops-section-heading"><strong>{{ work.title }}</strong><div class="ops-actions">
          <t-button v-if="individual[work.id]" size="small" variant="text" @click="reset(work)">恢复统一配置</t-button>
          <t-button size="small" variant="text" @click="toggle(work)">{{ expanded.includes(work.id) ? '收起' : '逐条调整' }}</t-button>
        </div></div>
        <div v-if="expanded.includes(work.id) && individual[work.id]" class="ops-fields">
          <label>互动账号<t-select :popup-props="{ attach: 'body', zIndex: 5500 }" v-model="individual[work.id].accountIds" multiple filterable :options="accounts(work.platform)" /></label>
          <label>互动动作<t-select :popup-props="{ attach: 'body', zIndex: 5500 }" v-model="individual[work.id].actions" multiple :options="actions" /></label>
          <template v-if="individual[work.id].actions.includes('评论')">
            <div class="ops-actions ops-wide">
              <t-button size="small" variant="outline" @click="fill(individual[work.id])">填入通用模板</t-button>
              <t-button size="small" variant="outline" @click="recommend(work)">AI 推荐（演示）</t-button>
            </div>
            <label v-for="id in individual[work.id].accountIds" :key="id">{{ accounts(work.platform).find(a => a.value === id)?.label }}的评论<t-textarea v-model="individual[work.id].messages[id]" /><t-select v-if="suggested[work.id]" :options="suggested[work.id].map(message => ({ label: message, value: message }))" :popup-props="{ attach: 'body', zIndex: 5500 }" placeholder="替换为一条 AI 推荐" @change="individual[work.id].messages[id] = $event" /></label>
          </template>
        </div>
        <template v-else>
          <p class="ops-note">{{ (individual[work.id] || base[work.platform])?.actions.join('、') }} · {{ (individual[work.id] || base[work.platform])?.accountIds.length || 0 }} 个账号</p>
          <ul v-if="(individual[work.id] || base[work.platform])?.actions.includes('评论')">
            <li v-for="id in (individual[work.id] || base[work.platform]).accountIds" :key="id">{{ accounts(work.platform).find(a => a.value === id)?.label }} · {{ (individual[work.id] || base[work.platform]).messages[id] || '待填写' }}</li>
          </ul>
        </template>
        <t-alert v-if="repeatedComments(individual[work.id] || base[work.platform])" theme="warning" message="有多个账号使用相同的评论文案。" />
      </section>
      </ResourceSection>
      <t-alert v-if="error" theme="error" :message="error" />
    </div>
    <template #footer>
      <t-button theme="default" variant="outline" :disabled="busy" @click="emit('update:visible', false)">取消</t-button>
      <t-button :loading="busy" :disabled="!targets.length" @click="submit">创建 {{ targets.length }} 个互动任务</t-button>
    </template>
  </ResourceOverlay>
</template>
