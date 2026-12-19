<script setup>
import { computed, reactive, ref, watch } from 'vue'
import ResourceOverlay from '../../../../src/shared/ui/resource/ResourceOverlay.vue'
import ResourceSection from '../../../../src/shared/ui/resource/ResourceSection.vue'
import { declarationOptions, platforms } from '../model.js'
import { createReplication, interactionActions, interactionPlatforms, isOwnWork } from './operationsModel.js'
import { replicationAccounts } from './replicationAccounts.js'
import { uidOf } from '../batchExecutionSettings.js'

const props = defineProps({ visible: Boolean, work: Object, db: Object, actor: Object, persist: Function })
const emit = defineEmits(['update:visible', 'created'])
const form = reactive({}), error = ref(''), busy = ref(false)
const ownAccounts = computed(() => props.db.accounts.filter(a => a.enabled && a.ownerId === props.actor.id && a.platform === form.platform))
const asOptions = accounts => accounts.map(a => ({ label: a.name, value: a.id }))
const categories = computed(() => [...new Set(ownAccounts.value.flatMap(account => account.categories || []))])
const referenceAccountId = computed(() => props.work && isOwnWork(props.work) && props.work.platform === form.platform ? props.work.accountId : null)
const publishAccounts = computed(() => {
  const accounts = replicationAccounts(props.db, { ...form, ownerId: props.actor.id, referenceAccountId: referenceAccountId.value })
  return asOptions([...new Map(accounts.map(account => [uidOf(account), account])).values()])
})
const interactionAccounts = computed(() => asOptions(ownAccounts.value.filter(a => !form.publishAccountIds?.includes(a.id))))
const strategies = computed(() => [{id:1,name:'教程通用引导',category:'剪辑教程'},{id:2,name:'游戏精彩时刻',category:'三角洲行动'}])
const actions = interactionActions.map(action => ({ label: action, value: action }))
watch(() => props.visible, visible => {
  if (!visible) return
  Object.assign(form, { name: `复刻 · ${props.work?.title || ''}`, strategy: strategies.value.find(strategy => strategy.category === props.work?.category)?.id || null, quantity: 5, platform: '百家号', publishAccountIds: [], preview: false, enableAfter: false, actions: ['点赞'], accountIds: [], messages: {} })
  changePlatform()
  error.value = ''
})
function changePlatform() {
  form.category = categories.value.includes(props.work?.category) ? props.work.category : categories.value[0] || ''
  form.declaration = ''
  form.publishAccountIds = []
  form.accountIds = []
  form.enableAfter = false
}
function selectPublishAccounts(ids) {
  form.publishAccountIds = ids.slice(0, form.quantity)
  form.accountIds = form.accountIds.filter(id => !form.publishAccountIds.includes(id))
  error.value = ''
}
watch(() => form.quantity, quantity => {
  if (Number.isInteger(quantity) && form.publishAccountIds?.length > quantity) selectPublishAccounts(form.publishAccountIds)
})
async function submit() {
  if (busy.value) return
  error.value = ''
  if (form.enableAfter && (!form.actions.length || !form.accountIds.length ||
      (form.actions.includes('评论') && form.accountIds.some(id => !form.messages[id]?.trim())))) {
    error.value = '请选择发布后互动账号和动作，并补齐评论文案。'
    return
  }
  busy.value = true
  let task
  try {
    const strategy = strategies.value.find(row => row.id === form.strategy)
    const after = form.enableAfter ? { accountIds: [...form.accountIds], actions: [...form.actions], messages: { ...form.messages } } : null
    task = createReplication(props.db, props.work, { ...form, strategy: strategy?.name, strategyId: strategy?.id, after }, props.actor)
    if (!await props.persist()) {
      props.db.operations.replications = props.db.operations.replications.filter(item => item.id !== task.id)
      error.value = '保存失败，当前配置已保留。'
      return
    }
    emit('update:visible', false)
    emit('created', task)
  } catch (reason) { error.value = reason.message }
  finally { busy.value = false }
}
</script>

<template>
  <ResourceOverlay :visible="visible" title="发起爆款复刻" kind="drawer" :width="800" :busy="busy" form-actions @update:visible="emit('update:visible', $event)">
    <div class="ops-stack">
      <div><strong>参考作品</strong><p>{{ work?.title }} · {{ work?.platform }}</p></div>
      <ResourceSection title="合成配置" variant="form"><div class="ops-fields">
        <label class="ops-wide">任务名称<t-input v-model="form.name" /></label>
        <label>合成策略<t-select :popup-props="{ attach: 'body', zIndex: 5500 }" v-model="form.strategy" :options="strategies.map(item => ({ label: `${item.name} · ${item.category}`, value: item.id }))" placeholder="选择合成策略" /></label>
        <label>目标成片数<t-input-number v-model="form.quantity" :min="1" :max="30" /></label>
      </div></ResourceSection>
      <ResourceSection title="发布安排" variant="form"><div class="ops-fields">
        <label>发布平台<t-select :popup-props="{ attach: 'body', zIndex: 5500 }" v-model="form.platform" :options="platforms.map(value => ({ label: value, value }))" @change="changePlatform" /></label>
        <label>发布类目<t-select :popup-props="{ attach: 'body', zIndex: 5500 }" v-model="form.category" :options="categories.map(value => ({ label: value, value }))" @change="selectPublishAccounts([])" /></label>
        <label class="ops-wide">发布账号
          <t-select :popup-props="{ attach: 'body', zIndex: 5500 }" :value="form.publishAccountIds" :options="publishAccounts" :max="form.quantity" placeholder="按成片顺序选择不同的发布账号" multiple filterable @change="selectPublishAccounts" />
          <small class="ops-note">已选 {{ form.publishAccountIds?.length || 0 }} / {{ form.quantity }} 个。每条成片分配一个账号。<template v-if="referenceAccountId"> 原发布账号已排除。</template></small>
          <small v-if="publishAccounts.length < form.quantity" class="ops-error">当前有 {{ publishAccounts.length }} 个可用账号，可减少目标成片数或调整发布范围。</small>
        </label>
        <label>默认创作声明<t-select :popup-props="{ attach: 'body', zIndex: 5500 }" v-model="form.declaration" :options="declarationOptions(form.platform || '百家号')" placeholder="在内容核对时逐条选择" clearable /></label>
        <div class="ops-stack"><t-checkbox v-model="form.preview">发布前预览成片</t-checkbox></div>
        <p class="ops-wide ops-note">成片就绪后，逐条核对实际发布标题、封面和平台字段。</p>
      </div></ResourceSection>
      <ResourceSection v-if="interactionPlatforms.includes(form.platform)" title="发布后互动" variant="form">
        <t-checkbox v-model="form.enableAfter">每条作品核实公开后发起互动</t-checkbox>
        <div v-if="form.enableAfter" class="ops-fields">
          <label>互动账号<t-select :popup-props="{ attach: 'body', zIndex: 5500 }" v-model="form.accountIds" multiple :options="interactionAccounts" placeholder="选择互动账号" /></label>
          <label>互动动作<t-select :popup-props="{ attach: 'body', zIndex: 5500 }" v-model="form.actions" multiple :options="actions" /></label>
          <template v-if="form.actions.includes('评论')"><label v-for="id in form.accountIds" :key="id">{{ interactionAccounts.find(a => a.value === id)?.label }}的评论<t-textarea v-model="form.messages[id]" /></label></template>
        </div>
      </ResourceSection>
      <t-alert v-if="error" theme="error" :message="error" />
    </div>
    <template #footer><t-button variant="outline" :disabled="busy" @click="emit('update:visible', false)">取消</t-button><t-button :loading="busy" @click="submit">创建复刻任务</t-button></template>
  </ResourceOverlay>
</template>
