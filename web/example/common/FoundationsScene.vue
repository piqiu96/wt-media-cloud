<script setup>
import { ref } from 'vue'
import ResourceCard from '../../src/shared/ui/resource/ResourceCard.vue'
import ResourceNameLink from '../../src/shared/ui/resource/ResourceNameLink.vue'
import ResourceOverlay from '../../src/shared/ui/resource/ResourceOverlay.vue'
import ResourcePageLayout from '../../src/shared/ui/resource/ResourcePageLayout.vue'
import ResourceSection from '../../src/shared/ui/resource/ResourceSection.vue'
import ResourceStatusBadge from '../../src/shared/ui/resource/ResourceStatusBadge.vue'
import { feedback } from '../../src/shared/ui/feedback/index.js'
import { batchStatuses, categories } from './managementData.js'

const emit = defineEmits(['navigate'])
const colors = [
  { label: '品牌蓝', token: '--wt-color-primary' },
  { label: '成功', token: '--wt-color-success' },
  { label: '警告', token: '--wt-color-warning' },
  { label: '危险', token: '--wt-color-danger' },
  { label: '中性', token: '--wt-color-text-secondary' },
]
const typography = [
  { text: '页面标题', sample: 'page', size: '24px / 500' },
  { text: '弹层标题', sample: 'dialog', size: '16px / 500' },
  { text: '一级分区标题', sample: 'section', size: '16px / 500' },
  { text: '二级子块标题', sample: 'subsection', size: '14px / 500' },
  { text: '正文、链接与字段标签', sample: 'body', size: '14px / 400' },
  { text: '表头与筛选标签', sample: 'table', size: '13px / 400' },
  { text: '辅助说明', sample: 'note', size: '12px / 400' },
]
const showDialog = ref(false)
const sampleTags = ref([categories[0]])

function openDetail(event) {
  if (event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return
  event.preventDefault()
  emit('navigate', 'detail', '101')
}

async function removeTag() {
  const tag = sampleTags.value.at(-1)
  if (!tag) return
  const confirmed = await feedback.confirmWarning({
    title: '删除分类', message: `将移除示例中的「${tag}」。发布批次与历史记录保持原样，移除后可重新添加。`,
    confirmText: '删除', danger: true,
  })
  if (confirmed) sampleTags.value.pop()
}
</script>

<template>
  <ResourcePageLayout title="视觉基础" data-testid="foundations-scene">
    <template #actions>
      <t-button theme="default" variant="base" @click="emit('navigate', 'management')">管理列表</t-button>
      <t-button theme="primary" variant="base" data-testid="foundations-dialog" @click="showDialog = true">预览弹窗</t-button>
    </template>

    <div class="foundation-grid">
      <ResourceCard>
        <ResourceSection title="语义色板">
          <dl class="foundation-colors">
            <div v-for="color in colors" :key="color.token">
              <dt><span aria-hidden="true" :style="{ backgroundColor: `var(${color.token})` }" />{{ color.label }}</dt>
              <dd><code>{{ color.token }}</code></dd>
            </div>
          </dl>
        </ResourceSection>
      </ResourceCard>

      <ResourceCard>
        <ResourceSection title="字阶">
          <dl class="foundation-type">
            <div v-for="type in typography" :key="type.sample">
              <dt :class="`type-${type.sample}`">{{ type.text }}</dt>
              <dd>{{ type.size }}</dd>
            </div>
          </dl>
        </ResourceSection>
      </ResourceCard>

      <ResourceCard class="foundation-wide">
        <ResourceSection title="按钮与实体链接">
          <div class="foundation-actions">
            <t-button theme="primary" variant="outline" ghost data-testid="foundations-forms" @click="emit('navigate', 'forms')">表单示例</t-button>
            <t-button theme="primary" variant="dashed" ghost :disabled="sampleTags.length === categories.length"
              @click="sampleTags.push(categories[sampleTags.length])">添加分类</t-button>
            <t-button theme="primary" variant="text" @click="showDialog = true">预览标题</t-button>
            <t-button theme="danger" variant="outline" :disabled="!sampleTags.length" data-testid="foundations-delete" @click="removeTag">删除</t-button>
            <ResourceNameLink behavior="navigate" as="a" href="?scene=detail&amp;id=101" data-testid="foundations-detail" @click="openDetail">春季新品发布</ResourceNameLink>
          </div>
        </ResourceSection>
        <ResourceSection title="状态徽标与分类">
          <div class="foundation-actions" data-testid="foundations-states">
            <ResourceStatusBadge v-for="status in batchStatuses" :key="status.label" v-bind="status" />
            <ResourceStatusBadge label="已停用" />
            <t-tag v-for="tag in sampleTags" :key="tag" theme="default" variant="light-outline">{{ tag }}</t-tag>
          </div>
        </ResourceSection>
      </ResourceCard>
    </div>

    <ResourceOverlay v-if="showDialog" visible title="弹窗标题" @close="showDialog = false">
      <p class="foundation-sample">春季新品发布</p>
      <template #footer><t-button theme="default" variant="base" @click="showDialog = false">关闭</t-button></template>
    </ResourceOverlay>
  </ResourcePageLayout>
</template>

<style scoped>
.foundation-grid { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 16px; }
.foundation-wide { grid-column: 1 / -1; }
@media (max-width: 800px) {
  .foundation-grid { grid-template-columns: minmax(0, 1fr); }
}
.foundation-colors, .foundation-type { margin: 0; }
.foundation-colors > div, .foundation-type > div { display: flex; align-items: center; justify-content: space-between; flex-wrap: wrap; gap: 4px 16px; padding-block: 8px; }
.foundation-colors > div + div, .foundation-type > div + div { border-top: 1px solid var(--wt-border); }
.foundation-colors dt { display: flex; align-items: center; gap: 8px; }
.foundation-colors dt span { width: 24px; height: 24px; border-radius: 4px; }
.foundation-colors dd, .foundation-type dd { margin: 0; color: var(--wt-text-tertiary); font-size: var(--wt-font-size-assist); }
.type-page { font-size: var(--wt-font-size-title); font-weight: 500; line-height: var(--wt-line-height-title); }
.type-dialog { font-size: var(--wt-font-size-dialog); line-height: var(--wt-line-height-dialog); font-weight: 500; }
.type-section { font-size: var(--wt-font-size-section); font-weight: 500; line-height: var(--wt-line-height-section); }
.type-subsection { font-size: var(--wt-font-size-body); font-weight: 500; line-height: var(--wt-line-height-table); }
.type-body { font-size: var(--wt-font-size-body); line-height: var(--wt-line-height-body); }
.type-table { color: var(--wt-text-tertiary); font-size: var(--wt-font-size-table); line-height: var(--wt-line-height-table); }
.type-note { font-size: var(--wt-font-size-assist); line-height: var(--wt-line-height-assist); }
.foundation-actions { display: flex; align-items: center; flex-wrap: wrap; gap: 8px 12px; }
.foundation-sample { margin: 0; }
</style>
