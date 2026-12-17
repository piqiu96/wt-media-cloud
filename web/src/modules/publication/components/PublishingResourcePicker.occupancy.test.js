import { createSSRApp } from 'vue';
import { renderToString } from 'vue/server-renderer';
import { beforeEach, expect, it, vi } from 'vitest';
const clients=vi.hoisted(()=>({publication:{outputs:vi.fn()},compose:{listComposeOutputs:vi.fn()}}));
vi.mock('../../../shared/api/publication.js',()=>({createPublicationClient:()=>clients.publication}));
vi.mock('../../../shared/api/compose.js',()=>({createComposeClient:()=>clients.compose}));
import Picker from './PublishingResourcePicker.vue';
let state,emit;
beforeEach(async()=>{
 vi.clearAllMocks();emit=vi.fn();
 await renderToString(createSSRApp({setup(_,context){state=Picker.setup({kind:'output',visible:true,category:'1',account:{team_id:1}}, {...context,emit});return ()=>null;}}));
});
it('uses the publish-owned page and rejects occupied rows without scanning publication pages',async()=>{
 const base={category_id:1,team_id:1,platforms:['baidu'],video:{status:'ready'}};
 const occupied={...base,id:129,occupied:true},available={...base,id:131,occupied:false};
 clients.publication.outputs.mockResolvedValue({items:[occupied,available],total:41});
 await state.load();
 expect(clients.publication.outputs).toHaveBeenCalledWith(expect.objectContaining({platform:'baidu',category_id:'1',only_available:true,page:1,page_size:10}));
 expect(clients.compose.listComposeOutputs).not.toHaveBeenCalled();
 expect(state.total.value).toBe(41);
 state.select(occupied);expect(emit).not.toHaveBeenCalled();
 state.select(available);expect(emit).toHaveBeenCalledWith('selected',available);
 expect(state.outputSpecParts({media:{duration_ms:125400,width:1080,height:1920},file_size_bytes:10485760})).toEqual(['02:05', '1080×1920', '10.0 MB']);
});
it('clears previously available candidates if occupancy cannot be refreshed',async()=>{
 clients.publication.outputs.mockResolvedValueOnce({items:[{id:131,occupied:false}],total:1}).mockRejectedValueOnce(new Error('无法读取成片占用'));
 await state.load();expect(state.rows.value).toHaveLength(1);
 await state.load();expect(state.error.value).toBe('无法读取成片占用');expect(state.rows.value).toEqual([]);
});
it('excludes another draft even when its summary is hidden, and allows only the matching draft', async () => {
 const source = {category_id:'1',team_id:'1',platforms:['baidu'],video:{status:'ready'}};
 const own = {...source,id:'1',occupied:true,occupancy_status:'soft_reserved',reserved_batch:{id:'42',name:'本批'}};
 const other = {...source,id:'2',occupied:true,occupancy_status:'soft_reserved'};
 const free = {...source,id:'3',occupancy_status:'none'};
 const hard = {...source,id:'4',occupancy_status:'hard_occupied',occupied:true};
 clients.publication.outputs.mockResolvedValue({items:[own,other,free,hard],total:4});
 let batchPicker;
 await renderToString(createSSRApp({setup(_,context){
   batchPicker=Picker.setup({batch:true,batchId:'42',kind:'output',platform:'baidu',category:'1',teamId:'1',excludedIds:[]}, {...context,emit});
   return ()=>null;
 }}));
 await batchPicker.load();
 expect(batchPicker.rows.value).toEqual([own,free,hard]);
 expect(batchPicker.reason(own)).toBe('');
 expect(batchPicker.reason(other)).toBe('该成片已被其他批次预占');
 expect(batchPicker.reason(hard)).toBe('该成片已被当前平台的任务占用');
});
