import { describe, it, expect } from 'vitest';
import { operationURL, readOperationRoute, navigationGroups, legacyOperationURL } from '../routes.js';
import { publishingCategories } from '../model.js';

describe('统一工作台路由', () => {
  it('详情可直接恢复，完整保留成片来源', () => {
    expect(readOperationRoute(new URL('http://localhost/example/operations/publishing/tasks/12'))).toMatchObject({page:'tasks',taskId:12});
    expect(operationURL('tasks', {taskId:12})).toBe('/example/operations/publishing/tasks/12');
    expect(legacyOperationURL(new URL('http://localhost/example/operations/review/content-mining?scene=S01'))).toBe(operationURL('mining-strategies') + '?scene=S01');
    expect(legacyOperationURL(new URL('http://localhost/example/proto/content-operations/#tasks'))).toBeNull();
    expect(navigationGroups.map(group => group.id)).not.toContain('operation-resources');
    for (const page of ['content-mining', 'mining-strategies', 'mining-tasks']) {
      expect(navigationGroups.flatMap(group => group.pages).map(item => item.id)).toContain(page);
      expect(readOperationRoute(new URL(operationURL(page), 'http://localhost')).page).toBe(page);
    }
    expect(operationURL('personal')).toBe('/example/operations/account/profile');
    expect(readOperationRoute(new URL('http://localhost/example/operations/desktop/settings')).page).toBe('settings');
    expect(navigationGroups.flatMap(g=>g.pages).some(p=>['personal','settings'].includes(p.id))).toBe(false);
    expect(readOperationRoute(new URL("http://localhost/example/operations/settings/publishing")).page).toBe("tasks");
    expect(navigationGroups.flatMap(group => group.pages).map(page => page.id)).toEqual(expect.arrayContaining(['works', 'replications', 'interaction-tasks', 'comments']));
  });
});
it('生产资源与演示类目共同出现在新版发布范围中',()=>{
  const db={assets:[{category:'拍摄技巧'}],accounts:[{categories:['剪辑教程']}]};
  expect(publishingCategories(db)).toEqual(expect.arrayContaining(['三角洲行动','拍摄技巧','剪辑教程']));
  expect(new Set(publishingCategories(db)).size).toBe(publishingCategories(db).length);
});
