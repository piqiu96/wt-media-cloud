import { expect, it } from 'vitest';
import * as actions from './batchContentActions.js';
import { editCandidate } from './batchPreparation.js';

const candidate = (key, content = {}, schedule = undefined) => ({
  row_key:key, input_revision:'1', field_revisions:{}, category_id:'2', media_account_id:'3',
  composite_output_id:key === 'one' ? '41':'42', content, scheduled_publish_at:schedule,
});

it('writes copy during the SSE callback and skips filled fields and stale revisions', async () => {
  const rows = [candidate('one', {description:'原有标题'}), candidate('two')];
  const failed = [];
  await actions.generateBatchCopy({ rows, platform:'baidu', fields:['description','cover_title'], instruction:'简洁文案',
    current:key=>rows.find(row=>row.row_key===key),
    apply(key, patch) { const index = rows.findIndex(row=>row.row_key===key); rows[index] = editCandidate(rows[index], patch); },
    report:(key,message)=>failed.push([key,message]),
    send:async ({items}, {onEvent}) => {
      expect(items[0].fields).toEqual(['cover_title']);
      onEvent({event:'item_result',data:{...items[0],result:{content:{cover_title:'短题'},field_revisions:items[0].field_revisions}}});
      expect(rows[0].cover_title).toBe('短题');
      rows[1] = editCandidate(rows[1], {description:'人工改写'});
      onEvent({event:'item_result',data:{...items[1],result:{content:{description:'流式标题',cover_title:'次条短题'},field_revisions:items[1].field_revisions}}});
    },
  });
  expect(rows[0].content.description).toBe('原有标题');
  expect(rows[1]).toMatchObject({content:{description:'人工改写'},cover_title:'次条短题'});
  expect(failed).toEqual([['two',expect.stringContaining('已变化')]]);
});

it('staggers blank schedules in Beijing time while preserving existing scheduled rows', () => {
  const rows = [candidate('one'), candidate('held',{},'2099-02-01T09:05:00.000Z'), candidate('two')];
  expect(actions.batchSchedule(rows,'2099-02-01T17:00','2099-02-01T17:20')).toEqual([
    {rowKey:'one',time:'2099-02-01T09:00:00.000Z'}, {rowKey:'two',time:'2099-02-01T09:20:00.000Z'},
  ]);
  expect(() => actions.batchSchedule(rows,'2099-02-01T17:20','2099-02-01T17:00')).toThrow();
});

it('finalizes template covers as each row streams in and applies only the missing ratio', async () => {
  const row = {...candidate('one', {cover_file_id:'19'}), cover_title:'该行短题'};
  const hash = 'a'.repeat(64), applied = [];
  const file = {id:'91',resource_path:'/api/v1/file-access/91',metadata:{width:414,height:552}};
  await actions.prepareBatchCovers({ rows:[row], platform:'baidu', method:'template',
    configs:{portrait:{template_id:'5',published_revision:1,background_mode:'solid'}},
    draftKey:()=> 'draft', outputFor:()=>null, current:()=>row,
    apply:(key,patch,covers)=>applied.push([key,patch,covers]), report:(_,message)=>{throw new Error(message);},
    image:{ async renderCover(input, {onEvent}) {
      if (input.items) {
        const [item] = input.items;
        expect(item.specs).toEqual([{specification:'portrait',template_id:'5',expected_published_revision:1,title:'该行短题'}]);
        onEvent({event:'item_result',data:{...item,result:{artworks:[{specification:'portrait', preview:true,
          render_input_hash:hash,row_key:'one',input_revision:'1'}]}}});
        await new Promise(resolve=>setTimeout(resolve,0));
        expect(applied).toHaveLength(1);
        return;
      }
      expect(input).toMatchObject({publication_draft_key:'draft',publication_slot:'baidu-portrait',expected_render_input_hash:hash});
      return {artwork:{preview:false,render_input_hash:hash,row_key:'one',input_revision:'1',file,
        snapshot:{template_id:'5',published_revision:1,title:'该行短题'}}};
    } },
  });
  expect(applied[0]).toMatchObject(['one',{},[{profile:{key:'portrait'},file,render:{render_input_hash:hash}}]]);
});

it('prepares both slots from one library source without rendering or uploading', async () => {
  const row = candidate('one');
  const file = { file_id: '56', width: 1280, height: 720, resource_path: '/source', format: 'png', category_ids: ['2'] };
  const results = [];
  await actions.prepareBatchCovers({ rows: [row], platform: 'baidu', method: 'library',
    outputFor: () => null, current: () => row,
    apply: (_, patch, covers) => results.push(...covers), report: (_, message) => { throw new Error(message); },
    image: { listImageAsset: async () => ({ items: [file], total: 1 }) },
  });
  expect(results[0].file.file_id).toBe('56');
  expect(results[0].file.crop).toBeUndefined();
  expect(results[1].file.crop).toEqual({ source_file_id: '56', x: 0.5, y: 0.5 });
});
