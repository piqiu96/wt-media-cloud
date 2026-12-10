/* 关键词发现使用本地样本，所有操作仅影响当前原型。 */
const discoveryPrompt = `想找　适合做短素材的视频
优先　过程完整、片段可独立使用的内容
排除　无特殊要求`;
const discoveryTitles = [
  ...candidateTitles,
  '对抗路上分复盘：开局换血与支援时机',
  '高地反打，逆风局的最后一波团战',
  '这三个实战细节，拉开了上分差距',
  '双排野辅怎么找机会，三波团战复盘',
  '残血回头反打，队友接控完成翻盘',
  '关键抢龙后反推，对局怎么翻过来的',
  '开局被反野，怎样靠第一波河道团止损',
  '边路四级前，什么时候该放线支援',
  '单排遇到双射手，优势局如何结束比赛',
  '守住高地以后，下一波先清哪条线',
  '被连续抓了三次，对抗路怎么补回经济',
  '打野复盘：这波团应该早点让掉红区',
  '射手不跟团时，辅助怎么保住发育路',
  '顺风局控龙前，先把哪条兵线推出去',
  '打到二十分钟，怎么借超级兵绕开正面团',
  '野辅二打三：用视野差抢到中路先手',
  '从落后五千到反拆水晶，关键是这波转线',
  '三人退守高地，利用兵线等来反打机会',
  '赛季初上分：提前看对面打野的动向',
  '小地图复盘：这次包夹是从哪一秒开始的',
  '残血时别急撤，这个草丛帮忙拉开了距离',
  '中单支援下路前，先看辅助站在哪儿',
  '团战赢了却没推掉塔，下一波该怎么改',
  '开团前后排掉点，打野如何撤出战场',
  '实战上分：一条边线如何逼出两个人',
  '第一波龙团复盘：谁在开龙，谁在卡视野',
  '被对面先手时，辅助的两个救人路线',
  '最后一波水晶团，射手怎样绕开前排',
  '冷门辅助排位实战：留技能挡对面切入',
  '拿到风暴龙王后，三路怎么同步推进',
  '双排上分复盘：提前约好进场时机',
  '高地前不追残血，转中路一波结束比赛'
];

const discoveryTerms = {
  '王者荣耀 上分': discoveryTitles.map((_, index) => index),
  '王者荣耀 逆风翻盘': [2, 4, 7, 8],
  '王者荣耀 团战配合': [1, 6, 2, 8],
  '王者荣耀 关键抢龙': [1, 8, 5],
  '王者荣耀 双排配合': [6, 7, 4],
  '王者荣耀 野辅联动': [6, 3, 8],
  '王者荣耀 辅助开团': [6, 2, 4],
  '王者荣耀 对抗路复盘': [0, 3, 5],
  '王者荣耀 实战细节': [5, 3, 4],
  '王者荣耀 残血反打': [7, 2, 4]
};
const discoveryRecommendationTopics = [
  [/双排|辅助|野辅/, ['王者荣耀 双排配合', '王者荣耀 野辅联动', '王者荣耀 辅助开团']],
  [/抢龙|资源/, ['王者荣耀 关键抢龙', '王者荣耀 实战细节']],
  [/上分/, ['王者荣耀 上分', '王者荣耀 逆风翻盘', '王者荣耀 团战配合']],
  [/残血|逆风|翻盘/, ['王者荣耀 逆风翻盘', '王者荣耀 残血反打', '王者荣耀 关键抢龙']],
  [/开团|团战/, ['王者荣耀 团战配合', '王者荣耀 辅助开团', '王者荣耀 野辅联动']]
];


const linkSampleBase = 7695748247591095603n;
const directSampleURL = 'https://v.douyin.com/demo/';
let discoveryView;

const sampleTopics = ['新手攻略','地图路线','实战高光','玩法教学','通关技巧','细节复盘'];
const gameSamples = {
  '王者荣耀': ['辅助开局与视野布置','野区入侵的三条路线','团战逆风反打','打野如何掌握节奏','守住高地后如何反推','最后一波团战复盘'],
  '原神': ['新手队伍如何配队','蒙德探索路线','深境螺旋实战','元素反应教学','秘境通关技巧','角色轮换与输出复盘'],
  '和平精英': ['新手落点与搜物资','海岛进圈路线','决赛圈实战','压枪与走位教学','城区突围技巧','四排配合细节复盘'],
  '三角洲行动': ['新手行动前如何配装','零号大坝撤离路线','长弓溪谷小队实战','干员协同教学','航天基地任务攻略','从搜集到撤离的完整复盘']
};
for (const [game, samples] of Object.entries(gameSamples)) {
  samples.forEach((title, index) => {
    const term = sampleTopics[index];
    const id = discoveryTitles.push(`${game} · ${title}`) - 1;
    discoveryTerms[`${game} ${term}`] = [id];
    (discoveryTerms[term] ||= []).push(id);
  });
}

function closeDiscoveryPage() {
  if (!discoveryView) return;
  const { root, listScroll } = discoveryView;
  discoveryView = null;
  window.PrototypeControls?.dismiss();
  root.remove();
  document.body.classList.remove('discovering');
  $('.ex-main > .ex-content').hidden = false;
  $('#crumb').textContent = pages[page][0];
  window.scrollTo(0, listScroll);
}

function discover(mode = 'keyword', historyMode = 'push') {
  if (!discoveryView) discoveryView = mountDiscovery();
  discoveryView.switchMode(mode);
  const hash = `#discover-${mode}`;
  if (location.hash !== hash && historyMode !== 'none') {
    history[historyMode === 'push' ? 'pushState' : 'replaceState'](null, '', hash);
  }
  return discoveryView.root;
}

function mountDiscovery() {
  const list = $('.ex-main > .ex-content');
  const listScroll = window.scrollY;
  const root = document.createElement('main');
  root.className = 'discovery-page';
  const teamField = role === 'admin'
    ? select('运营团队', 'import-team', [['', '请选择运营团队'], '游戏运营一组', '游戏运营二组'], filters.team || '', false)
    : field('运营团队', 'import-team', '<input id="import-team" value="游戏运营一组" disabled>');
  const heading = (number, title) => `<h2 class="ex-section-title discovery-heading"><span aria-hidden="true">${number}</span>${title}</h2>`;
  root.innerHTML = `
    <div class="ex-content discovery-scroll">
      <header class="ex-page-head"><h1 tabindex="-1">发现内容</h1></header>
      <section class="ex-panel discovery-card">
        ${heading('01','发现范围')}
        <div class="discovery-context">
          <fieldset class="discovery-method"><legend>发现方式</legend><div>
            <label><input type="radio" name="discovery-mode" value="keyword">关键词发现</label>
            <label><input type="radio" name="discovery-mode" value="id">ID / 链接发现</label>
          </div></fieldset>
          ${teamField}
          ${select('类目', 'import-category', ['其他', ...Object.keys(gameSamples)], filters.category?.length === 1 ? filters.category[0] : '其他', false)}
          ${field('平台', 'import-platform', '<input id="import-platform" value="抖音" disabled>')}
        </div>
      </section>
      <section class="ex-panel discovery-card" data-mode="keyword">
        ${heading('02','发现目标与关键词')}
        <div class="ex-field discovery-goal">
          <div class="discovery-section-head"><label for="discovery-prompt">发现目标</label>
            <span class="ex-field-help"><button type="button" aria-label="发现目标说明" aria-describedby="goal-help"></button><span id="goal-help" class="ex-field-help-content" role="tooltip">写明主题、风格和排除项。AI 推荐会带入当前类目和搜索词。</span></span>
            ${textButton('编辑','edit-goal','aria-controls="discovery-prompt" aria-expanded="false"')}</div>
          <p data-goal-summary></p>
          <textarea id="discovery-prompt" rows="3" maxlength="2000" hidden></textarea>
        </div>
        <div class="discovery-columns">
          <section class="discovery-terms"><h3>AI 推荐词</h3>
            <div class="discovery-input"><div class="ex-field"><input aria-label="补充推荐方向（选填）" id="refinement" maxlength="500" placeholder="补充推荐方向（选填），例如：双排配合"></div>${button('生成','recommend','primary')}</div>
            <div class="discovery-words" data-suggestions></div>
            <div class="discovery-actions">${button('加入搜索词','accept-words','','disabled')}<span class="ex-help" role="status" data-suggestion-status></span></div>
          </section>
          <section class="discovery-terms"><h3 class="discovery-required">搜索词<span class="visually-hidden">（必填）</span></h3>
            <div class="discovery-input"><div class="ex-field"><input aria-label="手动添加搜索词" id="discover-query" placeholder="输入或粘贴搜索词，按回车添加"></div>${button('添加','add-word')}</div>
            <div class="discovery-words" data-words></div><p class="ex-help" data-word-status role="status"></p>
          </section>
        </div>
      </section>
      <section class="ex-panel discovery-card" data-mode="id">
        ${heading('02','按作品查找')}
        <div class="ex-field required"><label for="id-discover-query">作品 ID 或链接</label><textarea id="id-discover-query" rows="3" required placeholder="每行一个作品 ID 或链接，支持批量粘贴"></textarea></div>
        <div class="discovery-actions">${button('搜索','direct-search','primary')}<span class="ex-help">最多 100 个目标</span>${textButton('仅重试失败目标','query-retry','hidden')}</div>
      </section>
      <section class="ex-panel discovery-card discovery-results">
        <div class="discovery-result-head"><div class="discovery-section-head">${heading('03','搜索结果')}<span class="ex-help" data-result-context></span></div>
        <div class="discovery-filters" data-mode="keyword">
          ${select('发布时间','discovery-days',[['0','不限'],['1','近 1 天'],['7','近 7 天'],['182','近半年']],'0',false)}
          ${select('视频时长','discovery-duration',['不限','少于 1 分钟','1–5 分钟','超过 5 分钟'],'不限',false)}
        </div></div>
        <p class="ex-notice" data-report role="status" hidden></p>
        <div class="ex-selection" data-selection hidden><strong data-selection-count></strong>
          ${button('加入内容池','import-selected','primary')}${textButton('取消选择','clear-selection')}
        </div>
        <div data-results></div>
      </section>
    </div>
    <footer class="discovery-footer" aria-label="页面操作">${button('返回','back-pool')}</footer>`;
  list.hidden = true;
  list.after(root);
  document.body.classList.add('discovering');
  $('#crumb').textContent = '内容池 / 发现内容';
  window.scrollTo(0, 0);
  root.querySelectorAll('.discovery-context .ex-field').forEach(field => {
    field.classList.add('required');
    field.querySelector('input,select').required = true;
  });
  enhance(root);
  const find = selector => $(selector, root);
  const action = name => find(`[data-action="${name}"]`);
  const goal = find('#discovery-prompt');
  goal.value = discoveryPrompt;
  const query = find('#discover-query');
  const words = new Set();
  const suggestions = new Set();
  const selectedSuggestions = new Set();
  const selected = new Map();
  const failures = new Map();
  let editing = '', activeWord = '', mode = 'keyword', limit = 30;
  let directIds = [], directAttempted = false, retryTargets = [];
  let visible = [];
  const team = () => find('#import-team').value;
  const category = () => find('#import-category').value;
  const inPool = id => importedCandidates.has(`${team()}:${id}`);
  const authors = ['峡谷阿北', '小七上分记', '阿然游戏说'];

  function switchMode(value) {
    mode = value;
    find(`input[name="discovery-mode"][value="${value}"]`).checked = true;
    root.querySelectorAll('[data-mode]').forEach(panel => { panel.hidden = panel.dataset.mode !== mode; });
    renderResults();
  }

  function renderWords() {
    find('[data-words]').innerHTML = [...words].map(word => {
      const attr = `data-word="${esc(word)}"`;
      if (editing === word) return `<span class="discovery-chip is-editing"><input data-rename-input aria-label="修改搜索词" maxlength="100" value="${esc(word)}">${textButton('保存','save-word',attr)}${textButton('取消','cancel-edit')}</span>`;
      return `<span class="discovery-chip ${word === activeWord ? 'is-current' : ''}">
        ${textButton(esc(word),'search-word',`${attr} aria-pressed="${word === activeWord}"`)}
        ${textButton('✎','edit-word',`${attr} aria-label="编辑 ${esc(word)}"`)}
        ${textButton('×','remove-word',`${attr} aria-label="删除 ${esc(word)}"`)}</span>`;
    }).join('');
    find('[data-word-status]').textContent = words.size ? '点击搜索词切换下方结果。' : '';
  }

  function renderSuggestions() {
    find('[data-suggestions]').innerHTML = [...suggestions].map(word => {
      const added = words.has(word);
      return `<label class="discovery-option"><input type="checkbox" class="ex-check" data-suggestion="${esc(word)}" ${selectedSuggestions.has(word) ? 'checked' : ''} ${added ? 'disabled' : ''}>${esc(word)}${added ? '<small>已加入</small>' : ''}</label>`;
    }).join('');
    updateAcceptButton();
  }

  function updateAcceptButton() {
    action('accept-words').disabled = !selectedSuggestions.size || words.size + selectedSuggestions.size > 100;
  }

  function recommend() {
    const refinement = find('#refinement').value.trim();
    const seeds = [refinement, activeWord, ...words, goal.value.trim()];
    const topic = seeds.map(seed => discoveryRecommendationTopics.find(([match]) => match.test(seed))).find(Boolean);
    const game = category() === '其他' ? Object.keys(gameSamples).find(name => seeds.some(seed => seed.includes(name))) : category();
    const terms = [...sampleTopics].sort((first,second) => Number(refinement.includes(second.slice(0,2))) - Number(refinement.includes(first.slice(0,2))));
    const generic = terms.map(term => [game, term].filter(Boolean).join(' '));
    const candidates = game === '王者荣耀'
      ? [...(topic?.[1] || []), ...Object.keys(discoveryTerms).filter(term => term.startsWith(game))] : generic;
    const batch = [...new Set(candidates)].filter(word => !suggestions.has(word) && !words.has(word)).slice(0, 3);
    batch.forEach(word => suggestions.add(word));
    find('[data-suggestion-status]').textContent = batch.length ? `本轮新增 ${batch.length} 个词` : '没有新的推荐词，可补充方向后再生成。';
    renderSuggestions();
  }

  function addWords(values) {
    const fresh = [...new Set(values.map(word => word.trim()).filter(Boolean))].filter(word => !words.has(word));
    if (fresh.some(word => word.length > 100) || fresh.length + words.size > 100) {
      find('[data-word-status]').textContent = '最多添加 100 个词，每词最多 100 字。';
      return false;
    }
    fresh.forEach(word => { words.add(word); selectedSuggestions.delete(word); });
    renderWords();
    renderSuggestions();
    return true;
  }

  function foldGoal(fold) {
    goal.hidden = fold;
    const summary = find('[data-goal-summary]');
    summary.textContent = goal.value.trim().split(/\n+/).join('　·　') || '尚未填写发现目标';
    summary.title = goal.value;
    summary.hidden = !fold;
    action('edit-goal').textContent = fold ? '编辑' : '完成';
    action('edit-goal').setAttribute('aria-expanded', String(!fold));
  }

  function searchWord(word) {
    activeWord = word;
    limit = 30;
    renderWords();
    renderResults();
  }

  function directSearch(onlyRetry = false) {
    const targets = onlyRetry ? retryTargets : [...new Set(find('#id-discover-query').value.split(/[\s,，、;；]+/).filter(Boolean))];
    if (!targets.length || targets.length > 100) {
      retryTargets = [];
      action('query-retry').hidden = true;
      message('请输入 1 至 100 个作品 ID 或链接。', true);
      return;
    }
    const found = onlyRetry ? new Set(directIds) : new Set();
    retryTargets = [];
    const invalid = [];
    for (const target of targets) {
      const match = target.match(/^(?:https?:\/\/(?:www\.)?douyin\.com\/video\/)?(\d+)(?:\/?(?:\?.*)?)$/);
      if (target === directSampleURL && demoFlags.queryPartial) { retryTargets.push(target); continue; }
      if (!match && !/^https?:\/\/v\.douyin\.com\/[\w-]+\/?$/.test(target)) { invalid.push(target); continue; }
      const id = match ? Number(BigInt(match[1]) - linkSampleBase) : target === directSampleURL ? 1 : -1;
      if (id >= 0 && id < discoveryTitles.length) found.add(id);
    }
    action('query-retry').hidden = !retryTargets.length;
    const issues = [];
    if (invalid.length) {
      const first = invalid[0];
      const example = first.length > 50 ? first.slice(0, 50) + '…' : first;
      issues.push(`无法识别：${example}${invalid.length > 1 ? ` 等 ${invalid.length} 个目标` : ''}`);
    }
    if (retryTargets.length) issues.push(`有 ${retryTargets.length} 个链接查询超时`);
    if (issues.length) message(issues.join('。'), true);
    directAttempted = true;
    directIds = [...found];
    renderResults();
  }

  function keywordIds() {
    if (!activeWord) return [];
    const ids = Object.hasOwn(discoveryTerms, activeWord) ? discoveryTerms[activeWord] :
      discoveryTitles.flatMap((title, id) => activeWord.split(/\s+/).every(term => title.includes(term)) ? [id] : []);
    const days = Number(find('#discovery-days').value);
    const duration = find('#discovery-duration').value;
    return ids.filter(id => {
      const seconds = 30 + id * 15;
      return (!days || id % 21 < days) && (duration === '不限' || (duration === '少于 1 分钟' ? seconds < 60 : duration === '1–5 分钟' ? seconds >= 60 && seconds <= 300 : seconds > 300));
    });
  }

  function renderSelection() {
    find('[data-selection]').hidden = !selected.size;
    find('[data-selection-count]').textContent = `已选 ${selected.size} 条`;
    root.querySelectorAll('[data-pick]').forEach(box => {
      box.checked = selected.has(Number(box.dataset.pick));
      box.closest('tr').classList.toggle('is-selected', box.checked);
    });
    const all = find('[data-pick-all]');
    if (all) {
      all.checked = visible.length > 0 && visible.every(id => selected.has(id));
      all.indeterminate = !all.checked && visible.some(id => selected.has(id));
    }
  }

  function renderResults() {
    const ids = mode === 'keyword' ? keywordIds() : directIds;
    const loaded = mode === 'keyword' ? ids.slice(0,limit) : ids;
    visible = loaded.filter(id => !inPool(id));
    const searched = mode === 'keyword' ? Boolean(activeWord) : directAttempted;
    find('[data-result-context]').textContent = searched ? `${mode === 'keyword' ? `${activeWord} · ` : ''}已加载 ${loaded.length} 条` : '';
    const cols = [['',44],['作品 / 作者',246],['命中词',136],['点赞',75],['收藏',68],['浏览',70],['评论',65],['分享',65],['发布时间',112],['操作',62]];
    const more = mode === 'keyword' && limit < ids.length;
    const blank = !searched ? (mode === 'keyword' ? '选择一个搜索词查看作品' : '输入作品 ID 或链接后搜索') :
      loaded.length ? '本页作品均已入池' : '未找到匹配作品';
    find('[data-results]').innerHTML = (visible.length ? `<div class="ex-table-scroll discovery-table-wrap"><table class="ex-table discovery-table"><colgroup>${cols.map(([,width]) => `<col style="width:${width}px">`).join('')}</colgroup>
      <thead><tr><th><input type="checkbox" class="ex-check" aria-label="全选当前结果" data-pick-all></th>${cols.slice(1).map(([label]) => `<th scope="col">${label}</th>`).join('')}</tr></thead>
      <tbody>${visible.map(id => `<tr><td><input type="checkbox" class="ex-check" data-pick="${id}" aria-label="选择 ${esc(discoveryTitles[id])}"></td>
        <td><div class="discovery-work">${cover(id % 4)}<div>${textButton(esc(discoveryTitles[id]),'sample-work',`data-id="${id}" title="${esc(discoveryTitles[id])}"`)}<small>${textButton(authors[id % 3],'sample-author',`data-id="${id}"`)}</small></div></div></td>
        <td>${mode === 'keyword' ? esc(activeWord) : '—'}</td><td>${(3200 + id * 120).toLocaleString()}</td><td>${300 + id * 25}</td><td>—</td><td>${68 + id * 3}</td><td>${92 + id * 4}</td>
        <td>11-${String(28 - id % 21).padStart(2,'0')} 08:30</td><td>${textButton(failures.has(id) ? '重试' : '加入','import-one',`data-id="${id}"`)}${failures.has(id) ? '<small class="field-error">写入失败</small>' : ''}</td></tr>`).join('')}</tbody></table></div>` :
      `<p class="discovery-empty">${blank}</p>`) + (more ? `<div class="discovery-more">${button('加载更多','more-results')}</div>` : '');
    renderSelection();
  }

  function pick(id, checked) {
    if (!checked) selected.delete(id);
    else if (!selected.has(id)) selected.set(id, mode === 'keyword' ? 'search' : 'link');
  }

  function importRows(ids) {
    const report = find('[data-report]');
    if (!ids.length) return;
    report.hidden = false;
    if (!team() || !category()) {
      report.className = 'ex-notice warning';
      report.textContent = '请选择入池团队和类目。';
      find(`#import-${!team() ? 'team' : 'category'}-trigger`)?.focus();
      return;
    }
    let added = 0, duplicate = 0, failed = 0;
    let nextId = Math.max(...contents.map(row => row.id)) + 1;
    for (const id of ids) {
      if (inPool(id)) duplicate++;
      else if (demoFlags.importFailure && id === ids.at(-1)) {
        demoFlags.importFailure = false;
        pick(id,true);
        failures.set(id, true);
        failed++;
        continue;
      } else {
        const sample = contents.find(row => row.id === 8201 + id % 3);
        contents.unshift({...sample, id: nextId++, title: discoveryTitles[id], author: authors[id % 3], team: team(), category: category(), source: selected.get(id) || (mode === 'keyword' ? 'search' : 'link'), status:'pending', strategy:null, taskId:null, material:null, likes:3200 + id * 120, favorite:300 + id * 25});
        importedCandidates.add(`${team()}:${id}`);
        added++;
      }
      selected.delete(id);
      failures.delete(id);
    }
    report.className = `ex-notice ${failed ? 'warning' : 'success'}`;
    report.textContent = `已加入 ${added} 条${duplicate ? `，已在池 ${duplicate} 条` : ''}${failed ? `，${failed} 条写入失败，可重试` : ''}。`;
    if (scene === 'empty' && added) scene = 'normal';
    drawTable();
    renderResults();
  }

  function rename(word) {
    const editor = find('[data-rename-input]');
    const name = editor.value.trim();
    if (!name || (name !== word && words.has(name))) {
      find('[data-word-status]').textContent = name ? '这个搜索词已存在。' : '请输入搜索词。';
      editor.focus();
      return;
    }
    const updated = [...words].map(item => item === word ? name : item);
    words.clear();
    updated.forEach(item => words.add(item));
    selectedSuggestions.delete(name);
    editing = '';
    if (name !== word && activeWord === word) searchWord('');
    renderWords(); renderSuggestions();
  }

  root.addEventListener('click', event => {
    const control = event.target.closest('[data-action]');
    if (!control || control.disabled) return;
    const {action: kind, word, id} = control.dataset;
    switch (kind) {
      case 'back-pool': location.hash = 'pool'; break;
      case 'edit-goal': foldGoal(!goal.hidden); if (!goal.hidden) goal.focus(); break;
      case 'recommend': recommend(); break;
      case 'accept-words': addWords([...selectedSuggestions]); break;
      case 'add-word': if (addWords(query.value.split(/[,，、;；\r\n]+/))) query.value = ''; break;
      case 'search-word': searchWord(word); break;
      case 'edit-word': editing = word; renderWords(); find('[data-rename-input]').select(); break;
      case 'cancel-edit': editing = ''; renderWords(); break;
      case 'save-word': rename(word); break;
      case 'remove-word': words.delete(word); if (word === activeWord) searchWord(''); renderWords(); renderSuggestions(); break;
      case 'more-results': limit += 30; renderResults(); break;
      case 'direct-search': directSearch(); break;
      case 'query-retry': demoFlags.queryPartial = false; directSearch(true); break;
      case 'clear-selection': selected.clear(); renderSelection(); break;
      case 'import-selected': importRows([...selected.keys()]); break;
      case 'import-one': importRows([Number(id)]); break;
      case 'sample-work':
      case 'sample-author': {
        const isWork = kind === 'sample-work';
        modal(isWork ? '原作品' : '作者主页', `<p>${esc(isWork ? discoveryTitles[Number(id)] : authors[Number(id) % 3])}</p><p class="ex-help">此原型样本未配置外部链接。</p>`, '', 'small');
        break;
      }
    }
  });
  root.addEventListener('change', event => {
    const control = event.target;
    if (control.name === 'discovery-mode') discover(control.value, 'replace');
    else if (control.matches('[data-suggestion]')) {
      if (control.checked) selectedSuggestions.add(control.dataset.suggestion);
      else selectedSuggestions.delete(control.dataset.suggestion);
      updateAcceptButton();
    } else if (control.matches('[data-pick], [data-pick-all]')) {
      (control.hasAttribute('data-pick-all') ? visible : [Number(control.dataset.pick)]).forEach(id => pick(id,control.checked));
      renderSelection();
    } else if (['discovery-days','discovery-duration'].includes(control.id)) {
      limit = 30; renderResults();
    } else if (['import-category','import-team'].includes(control.id)) {
      selected.clear(); failures.clear(); find('[data-report]').hidden = true;
      if (control.id === 'import-category') {
        selectedSuggestions.clear(); suggestions.clear(); renderSuggestions(); find('[data-suggestion-status]').textContent = '';
      }
      renderResults();
    }
  });
  root.addEventListener('keydown', event => {
    if (event.isComposing) return;
    if (event.target === query && event.key === 'Enter') { event.preventDefault(); action('add-word').click(); }
    if (event.target.matches('[data-rename-input]') && ['Escape','Enter'].includes(event.key)) {
      event.preventDefault(); action(event.key === 'Escape' ? 'cancel-edit' : 'save-word').click();
    }
  });
  query.addEventListener('paste', event => {
    const text = event.clipboardData.getData('text');
    if (!/[\r\n,，、；;]/.test(text)) return;
    event.preventDefault();
    if (addWords([query.value, ...text.split(/[\r\n,，、；;]+/)])) query.value = '';
  });
  foldGoal(true); renderWords(); renderSuggestions();
  find('h1').focus({preventScroll:true});
  return {root, listScroll, switchMode};
}
