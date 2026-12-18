import { createSSRApp,h } from 'vue'
import { renderToString } from 'vue/server-renderer'
import { describe,expect,it } from 'vitest'
import ComposeOutputDetail from './ComposeOutputDetail.vue'
const detail={output:{id:42,name:'原素材 · 原设置',file_name:'原素材-42.mp4',file_size_bytes:2048,created_at:'2026-10-15T10:00:00Z',video:{status:'ready'},media:{duration_ms:12500,width:720,height:1280}},trace:{material:{id:157,title:'原素材'},strategy:{id:24,name:'原策略',template_schema:{properties:{ad_start_min_seconds:{title:'开始秒数',type:'integer'},ad_video_file_id:{title:'广告视频',type:'integer',resource_type:'video'}}}},compose_task:{id:252,batch_id:30,setting_name:'原设置',template_code:'insert',template_version:2,platforms:['baidu'],config_snapshot:{ad_start_min_seconds:3,ad_video_file_id:17},video_assets:{17:{filename:'广告.mp4',duration:3}}},publishing:{available:false,reason:'发布能力尚未交付',platforms:[{platform:'baidu',status:null}]}}}
async function render(props){const app=createSSRApp({render:()=>h(ComposeOutputDetail,props)});for(const name of ['t-button','t-link'])app.component(name,{setup:(_,ctx)=>()=>h('button',ctx.slots.default?.())});return renderToString(app)}
describe('output asset detail',()=>{
 it('renders expanded asset sections without a player or cover placeholder',async()=>{
  const html=await render({detail,management:true})
  for(const label of ['基本信息','成片 ID','候选封面','成片名称','负责人','成片预览','制作来源','适用平台'])expect(html).toContain(label)
  expect(html).not.toContain('<video');expect(html).not.toContain('暂时无法预览');expect(html).not.toContain('<details')
  expect(html.indexOf('基本信息')).toBeGreaterThan(html.indexOf('成片预览'))
 })
 it('opens the real file URL by its fixed filename and compacts measured metadata',async()=>{
  const html=await render({detail,inlineVideo:true,previewUrl:'https://media.test/real.mp4'})
  expect(html).toContain('src="https://media.test/real.mp4"');expect(html).toContain('原素材-42.mp4');expect(html).toContain('controls')
  expect(html).toContain('12.5');expect(html).toContain('720 × 1280');expect(html).toContain('2.0 KB')
 })
 it('shows business names, arranged status and lightweight preview without cards',async()=>{
  const trace={...detail.trace,compose_task:{...detail.trace.compose_task,display_name:'测试任务',batch_name:'测试批次',template_name:'拼接模板'},publishing:{platforms:[{platform:'baidu',status:'arranged'}]}}
  const html=await render({detail:{...detail,trace},summary:true,previewUrl:'https://media.test/video'})
  for(const text of ['测试任务','测试批次','拼接模板','已安排','复制临时链接'])expect(html).toContain(text)
  expect(html).not.toContain('resource-card')
 })
 it('renders a player when opened from a publication task',async()=>{
  const html=await render({detail,inlineVideo:true,previewUrl:'https://media.test/real.mp4'})
  expect(html).toMatch(/<video[^>]+src="https:\/\/media.test\/real.mp4"[^>]+controls/)
 })
 it('uses original final parameters and exact schema, never current strategy defaults or signed guide URL',async()=>{
  const html=await render({detail,linkable:true,templates:[{code:'insert',version:99,schema:{properties:{wrong:{title:'错误新版默认'}}}}]})
  for(const value of ['开始秒数','3 秒','原设置','30','252','广告.mp4'])expect(html).toContain(value)
  expect(html).not.toContain('错误新版默认');expect(html).not.toContain('下载地址已隐藏');expect(html).not.toContain('策略当前参数');expect(html).not.toMatch(/#\d/)
 })
 it('does not invent platform publishing state or missing historical names and measurements',async()=>{
  const html=await render({detail:{...detail,output:{id:42,media:{},video:{status:'unknown',reason:'尚未核验'}},trace:detail.trace}})
  expect(html).toContain('发布情况');expect(html).not.toContain('未安排');expect(html).not.toContain('已安排');expect(html).not.toContain('待发布')
  expect(html).toContain('文件名未记录');expect(html).toContain('分辨率 —');expect(html).toContain('文件大小 —');expect(html).not.toContain('undefined')
 })
})
