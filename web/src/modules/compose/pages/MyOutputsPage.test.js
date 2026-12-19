import { readFileSync } from 'node:fs'
import { describe,expect,it } from 'vitest'
import MyOutputsPage from './MyOutputsPage.vue'
import ComposeOutputTable from '../components/ComposeOutputTable.vue'
const read=file=>readFileSync(new URL(file,import.meta.url),'utf8')
const source=read('./MyOutputsPage.vue'), table=read('../components/ComposeOutputTable.vue')
describe('output asset workspace',()=>{
 it('renders one list and an independent detail with device actions',()=>{
  expect(MyOutputsPage).toBeTruthy();expect(ComposeOutputTable).toBeTruthy()
  expect(source).not.toContain('<t-tabs')
  expect(source).toContain('params.batch_id=batchID.value')
  expect(source).toContain('client.listComposeOutputs(query)')
  expect(source).toContain('total.value=data.total||0')
  expect(source).toContain('<ResourceDetailPage')
  expect(source).toContain('await revealSavedFile(')
  expect(table.indexOf('>去发布<')).toBeLessThan(table.indexOf('>详情<'))
  expect(table).toContain('props.admin&&!props.canDownload(row)')
  expect(table).not.toContain('>打开文件<')
 })
 it('preserves cross-page selection with narrow checkboxes and single-output publication preparation',()=>{
  expect(table).toContain("type:'multiple', fixed: 'left',width:44")
  expect(table).toContain('reserve-selected-row-on-paginate')
  expect(source).toContain('knownRows.value[row.id]=row')
  for(const text of [source]){expect(text).toContain('<ResourceSelectionToolbar');expect(text).toContain(':disabled="!!publishingReason"')}
  expect(source).toContain('targets.length!==1');expect(source).toContain('outputUnavailable(targets[0]');expect(source).toContain("query:{output_id:String(targets[0].id)}")
 })
 it('keeps role category boundaries and basic date/video filters without local-page filtering',()=>{
  expect(source).toContain('isAdmin.value||isSenior.value||own.has(category.id)')
  expect(source).toContain('missingOperatorOption(filters.value.operator,operatorFilterOptions.value)')
  expect(source).toContain('operatorIdFromOption(filters.value.operator)')
  expect(source).toContain('params.operator_id=namedOperator')
  expect(source).toContain('<ResourceDateRange')
  expect(source).not.toContain('class="wt-advanced-filters"')
  expect(source).toContain('download_status:filters.value.download_status')
  expect(source).toContain('filters.download_status')
  expect(source).not.toContain('listComposeTasks({})')
 })
 it('opens fresh verified video URLs and passes original source context to the shared creation dialog',()=>{
  expect(source).toContain('client.getComposeOutputVideoUrl(id)')
  expect(source).toContain("previewUrl.value=link?.url||''")
  expect(source).toContain(':source-output="createSource"')
  expect(source).toContain('createSource.value=data')
  expect(source).toContain('<ComposeRelatedDetail')
  expect(source).toContain("router.push({path:'/publish'")
  expect(source).not.toContain('archiveComposeOutput')
 })
})
