(() => {
  'use strict';
  const translations = {
    ru: {title: 'Руководство', settings: 'Настройки', back: 'Назад в приложение', search: 'Поиск по руководству', placeholder: 'Название или описание функции', sections: 'Разделов: ', empty: 'Ничего не найдено', loading: 'Загрузка руководства…', failed: 'Не удалось открыть руководство.'},
    en: {title: 'User guide', settings: 'Settings', back: 'Back to the app', search: 'Search the guide', placeholder: 'Feature name or description', sections: 'Sections: ', empty: 'No matching sections', loading: 'Loading the guide…', failed: 'Could not open the guide.'},
    zh: {title: '用户指南', settings: '设置', back: '返回应用', search: '搜索指南', placeholder: '功能名称或说明', sections: '章节：', empty: '未找到相关章节', loading: '正在加载指南…', failed: '无法打开指南。'},
  };
  const $ = id => document.getElementById(id);
  const language = globalThis.SecretaryI18n?.language || 'ru';
  const words = translations[language] || translations.ru;
  document.documentElement.lang = language === 'zh' ? 'zh-CN' : language;
  document.title = `${words.title} — AI Secretary`;
  $('help-title').textContent = words.title;
  $('help-back').href = location.pathname.startsWith('/admin/') ? '/admin' : '/app/';
  $('help-back').setAttribute('aria-label', words.back);
  $('help-settings').textContent = words.settings;
  $('help-search-label').textContent = words.search;
  $('help-search').placeholder = words.placeholder;
  $('help-loading').textContent = words.loading;

  function showGuide(markdown) {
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
    sections.forEach(({element, title}) => {
      const anchor = document.createElement('a');
      anchor.href = `#${element.id}`;
      anchor.textContent = title;
      toc.append(anchor);
    });
    const empty = document.createElement('p');
    empty.textContent = words.empty;
    empty.hidden = true;
    toc.after(empty);
    const search = $('help-search');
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
    search.addEventListener('input', filter);
    filter();
  }

  fetch(`/app/assets/user-guide.${language}.md`)
    .then(response => {
      if (!response.ok) throw new Error(String(response.status));
      return response.text();
    })
    .then(showGuide)
    .catch(() => { $('help-content').textContent = words.failed; });
})();
