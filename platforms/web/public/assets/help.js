(() => {
  'use strict';
  const translations = {
    ru: {title: 'Руководство', history: 'История изменений', settings: 'Настройки', back: 'Назад в приложение', search: 'Поиск по руководству', historySearch: 'Поиск по истории изменений', placeholder: 'Название или описание функции', historyPlaceholder: 'Версия или изменение', sections: 'Разделов: ', empty: 'Ничего не найдено', loading: 'Загрузка…', failed: 'Не удалось открыть документ.'},
    en: {title: 'User guide', history: 'Changelog', settings: 'Settings', back: 'Back to the app', search: 'Search the guide', historySearch: 'Search the changelog', placeholder: 'Feature name or description', historyPlaceholder: 'Version or change', sections: 'Sections: ', empty: 'No matching sections', loading: 'Loading…', failed: 'Could not open the document.'},
    zh: {title: '用户指南', history: '更新记录', settings: '设置', back: '返回应用', search: '搜索指南', historySearch: '搜索更新记录', placeholder: '功能名称或说明', historyPlaceholder: '版本或更新内容', sections: '章节：', empty: '未找到相关章节', loading: '正在加载…', failed: '无法打开文档。'},
  };
  const $ = id => document.getElementById(id);
  const language = globalThis.SecretaryI18n?.language || 'ru';
  const words = translations[language] || translations.ru;
  document.documentElement.lang = language === 'zh' ? 'zh-CN' : language;
  $('help-guide-tab').textContent = words.title;
  $('help-changelog-tab').textContent = words.history;
  $('help-back').href = location.pathname.startsWith('/admin/') ? '/admin' : '/app/';
  $('help-back').setAttribute('aria-label', words.back);
  $('help-settings').textContent = words.settings;
  const search = $('help-search');
  let currentView = '';
  let requestId = 0;

  function setViewLabels(view) {
    const title = view === 'changelog' ? words.history : words.title;
    document.title = `${title} — AI Secretary`;
    $('help-title').textContent = title;
    $('help-search-label').textContent = view === 'changelog' ? words.historySearch : words.search;
    search.placeholder = view === 'changelog' ? words.historyPlaceholder : words.placeholder;
    $('help-guide-tab').setAttribute('aria-pressed', String(view === 'guide'));
    $('help-changelog-tab').setAttribute('aria-pressed', String(view === 'changelog'));
  }

  function showDocument(markdown) {
    const renderer = window.markdownit({html: false, linkify: true, typographer: true});
    const content = $('help-content');
    content.innerHTML = renderer.render(markdown);
    content.querySelectorAll('a').forEach(link => {
      if (/^https?:\/\//.test(link.href)) {
        link.target = '_blank';
        link.rel = 'noopener noreferrer';
      }
    });
    const sections = [];
    let current;
    for (const node of [...content.children]) {
      if (node.tagName === 'H2') {
        current = document.createElement('section');
        current.id = `section-${sections.length + 1}`;
        content.insertBefore(current, node);
        sections.push({element: current, title: node.textContent});
      }
      if (current) current.append(node);
    }
    const toc = $('help-toc');
    toc.replaceChildren();
    sections.forEach(({element, title}) => {
      const anchor = document.createElement('a');
      anchor.href = `#${element.id}`;
      anchor.textContent = title;
      toc.append(anchor);
    });
    const empty = $('help-empty');
    empty.textContent = words.empty;
    function filter() {
      const query = search.value.trim().toLocaleLowerCase(language);
      let visible = 0;
      sections.forEach(({element}, index) => {
        const match = !query || element.textContent.toLocaleLowerCase(language).includes(query);
        element.hidden = !match;
        toc.children[index].hidden = !match;
        if (match) visible++;
      });
      empty.hidden = visible !== 0;
      $('help-count').textContent = `${words.sections}${visible}`;
    }
    search.oninput = filter;
    filter();
  }

  function loadView(view) {
    if (view === currentView) return;
    currentView = view;
    const id = ++requestId;
    setViewLabels(view);
    search.value = '';
    $('help-count').textContent = '';
    $('help-toc').replaceChildren();
    $('help-empty').hidden = true;
    $('help-content').textContent = words.loading;
    const path = view === 'changelog' ? '/app/assets/changelog.md' : `/app/assets/user-guide.${language}.md`;
    fetch(path)
      .then(response => {
        if (!response.ok) throw new Error(String(response.status));
        return response.text();
      })
      .then(markdown => { if (id === requestId) showDocument(markdown); })
      .catch(() => { if (id === requestId) $('help-content').textContent = words.failed; });
  }

  $('help-guide-tab').addEventListener('click', () => loadView('guide'));
  $('help-changelog-tab').addEventListener('click', () => loadView('changelog'));
  loadView(new URLSearchParams(location.search).get('view') === 'changelog' ? 'changelog' : 'guide');
})();
