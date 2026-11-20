/* Search the reading card without rewriting its text or formatted markup. */
(() => {
  'use strict';
  const ignored = 'script,style,noscript,input,textarea,select,svg,[hidden],[aria-hidden="true"],[contenteditable="true"],.cm-editor,.monaco-editor';
  const blocks = 'p,div,li,td,th,h1,h2,h3,h4,h5,h6,pre,blockquote,dt,dd,summary,article,section';
  const escapePattern = text => Array.from(text, char => '.+*?^$()[]{}|'.includes(char) || char.charCodeAt(0) === 92 ? String.fromCharCode(92) + char : char).join('');

  function rangesFor(root, query) {
    const pattern = query.trim().split(/\s+/).map(escapePattern).join('\\s+');
    if (!pattern) return [];
    const expression = new RegExp(pattern, 'giu'), ranges = [];
    let text = '', parts = [], block = null;
    const flush = () => {
      expression.lastIndex = 0;
      for (const match of text.matchAll(expression)) {
        const end = match.index + match[0].length;
        const first = parts.find(part => part.end > match.index);
        const last = parts.find(part => part.end >= end);
        if (!first || !last) continue;
        const range = document.createRange();
        range.setStart(first.node, match.index - first.start);
        range.setEnd(last.node, end - last.start);
        ranges.push(range);
      }
      text = ''; parts = [];
    };
    const walker = document.createTreeWalker(root, NodeFilter.SHOW_ELEMENT | NodeFilter.SHOW_TEXT, {
      acceptNode(node) {
        if (node.nodeType === Node.TEXT_NODE) return node.data ? NodeFilter.FILTER_ACCEPT : NodeFilter.FILTER_REJECT;
        if (node.matches(ignored)) return NodeFilter.FILTER_REJECT;
        const style = getComputedStyle(node);
        if (style.display === 'none' || style.visibility === 'hidden') return NodeFilter.FILTER_REJECT;
        for (let parent = node.parentElement; parent && parent !== root; parent = parent.parentElement) {
          if (parent.tagName === 'DETAILS' && !parent.open && !parent.querySelector('summary')?.contains(node)) return NodeFilter.FILTER_REJECT;
        }
        return NodeFilter.FILTER_ACCEPT;
      },
    });
    for (let node = walker.nextNode(); node; node = walker.nextNode()) {
      if (node.nodeType === Node.ELEMENT_NODE) {
        if (node.tagName === 'BR') text += '\n';
        continue;
      }
      // Direct text children of a closed <details> have no wrapper to filter.
      if (node.parentElement.tagName === 'DETAILS' && !node.parentElement.open) continue;
      const parentBlock = node.parentElement.closest(blocks) || root;
      if (parentBlock !== block) { flush(); block = parentBlock; }
      parts.push({ node, start: text.length, end: text.length + node.data.length });
      text += node.data;
    }
    flush();
    return ranges;
  }

  function attach(root, { isAvailable = () => true, getKey = () => '' } = {}) {
    if (!root) return null;
    const tr = globalThis.SecretaryI18n?.t || (text => text);
    const bar = document.createElement('div');
    bar.className = 'card-findbar'; bar.hidden = true; bar.role = 'search';
    bar.setAttribute('aria-label', tr('Поиск по карточке'));
    bar.innerHTML = '<input type="search" autocomplete="off" spellcheck="false"><span class="card-find-count" role="status" aria-live="polite" aria-atomic="true"></span><button type="button" data-previous>↑</button><button type="button" data-next>↓</button><button type="button" data-close>×</button>';
    root.before(bar);
    const input = bar.querySelector('input'), count = bar.querySelector('[role="status"]');
    input.placeholder = tr('Найти в карточке'); input.setAttribute('aria-label', tr('Найти в карточке'));
    const previous = bar.querySelector('[data-previous]'), next = bar.querySelector('[data-next]');
    for (const [button, label] of [[previous, 'Предыдущее совпадение'], [next, 'Следующее совпадение'], [bar.querySelector('[data-close]'), 'Закрыть поиск']]) {
      button.title = tr(label); button.setAttribute('aria-label', tr(label));
    }
    const native = Boolean(globalThis.CSS?.highlights && globalThis.Highlight);
    const overlay = document.createElement('div');
    overlay.className = 'card-find-marks'; overlay.setAttribute('aria-hidden', 'true');
    if (!native) document.body.append(overlay);
    let matches = [], active = -1, key = '', timer, frame, restoreFocus;
    const available = () => isAvailable() && root.isConnected && !root.hidden && root.getClientRects().length > 0;
    const clear = () => {
      globalThis.CSS?.highlights?.delete('card-find');
      globalThis.CSS?.highlights?.delete('card-find-active');
      overlay.replaceChildren();
    };
    function paint() {
      clear();
      if (bar.hidden || !available()) return;
      if (native) {
        const all = new Highlight(), current = new Highlight();
        for (const range of matches) all.add(range);
        if (matches[active]) current.add(matches[active]);
        current.priority = 1;
        CSS.highlights.set('card-find', all); CSS.highlights.set('card-find-active', current);
      } else {
        const box = root.getBoundingClientRect(), fragment = document.createDocumentFragment();
        matches.forEach((range, index) => {
          for (const rect of range.getClientRects()) {
            const top = Math.max(rect.top, box.top, 0), left = Math.max(rect.left, box.left, 0);
            const right = Math.min(rect.right, box.right, innerWidth), bottom = Math.min(rect.bottom, box.bottom, innerHeight);
            if (right <= left || bottom <= top) continue;
            const mark = document.createElement('span');
            mark.className = index === active ? 'card-find-mark active' : 'card-find-mark';
            Object.assign(mark.style, { top: `${top}px`, left: `${left}px`, width: `${right - left}px`, height: `${bottom - top}px` });
            fragment.append(mark);
          }
        });
        overlay.append(fragment);
      }
    }
    function reveal() {
      const range = matches[active];
      if (!range) return;
      for (let element = range.startContainer.parentElement; element; element = element.parentElement) {
        const rect = range.getClientRects()[0], box = element.getBoundingClientRect(), style = getComputedStyle(element);
        if (!rect) break;
        if (/auto|scroll/.test(style.overflowY) && (rect.top < box.top + 8 || rect.bottom > box.bottom - 8)) element.scrollTop += rect.top - box.top - element.clientHeight / 2;
        if (/auto|scroll/.test(style.overflowX) && (rect.left < box.left || rect.right > box.right)) element.scrollLeft += rect.left - box.left - element.clientWidth / 2;
        if (element === root) break;
      }
    }
    function update(scroll = false) {
      previous.disabled = next.disabled = !matches.length;
      count.textContent = !input.value.trim() ? '' : matches.length ? `${active + 1} / ${matches.length}` : tr('Совпадений нет');
      input.setAttribute('aria-invalid', String(Boolean(input.value.trim() && !matches.length)));
      if (scroll) reveal();
      paint();
    }
    function refresh(reset = false) {
      clearTimeout(timer);
      if (bar.hidden) return;
      if (!available()) { close(false); return; }
      const changed = key !== getKey(); key = getKey();
      matches = rangesFor(root, input.value);
      active = matches.length ? reset || changed ? 0 : Math.max(0, Math.min(active, matches.length - 1)) : -1;
      update(reset || changed);
    }
    function open() {
      if (!available()) return false;
      if (bar.hidden) {
        restoreFocus = document.activeElement;
        const selection = getSelection();
        if (root.contains(selection?.anchorNode) && selection.toString().trim().length <= 200 && selection.toString().trim()) input.value = selection.toString().trim();
      }
      bar.hidden = false; refresh(); input.focus({ preventScroll: true }); input.select();
      return true;
    }
    function close(focus = true) {
      clearTimeout(timer); bar.hidden = true; matches = []; active = -1; clear();
      if (focus) (restoreFocus?.isConnected && restoreFocus !== document.body && restoreFocus !== document.documentElement && restoreFocus.getClientRects().length ? restoreFocus : root).focus({ preventScroll: true });
    }
    function move(direction) {
      clearTimeout(timer);
      refresh();
      if (!matches.length) return;
      active = (active + direction + matches.length) % matches.length;
      update(true);
    }
    function keydown(event) {
      if (event.defaultPrevented || document.querySelector('dialog[open]')) return;
      const modifier = event.ctrlKey || event.metaKey;
      if (modifier && !event.altKey && !event.shiftKey && (event.code === 'KeyF' || event.key.toLowerCase() === 'f')) {
        if (event.target.closest?.('textarea,[contenteditable="true"],.cm-editor,.monaco-editor')) return;
        if (open()) { event.preventDefault(); event.stopPropagation(); }
      } else if (!bar.hidden && available()) {
        if (event.key === 'Escape') { event.preventDefault(); event.stopPropagation(); close(); }
        else if (event.key === 'F3' || modifier && !event.altKey && (event.code === 'KeyG' || event.key.toLowerCase() === 'g') || event.key === 'Enter' && event.target === input) {
          event.preventDefault(); event.stopPropagation(); move(event.shiftKey ? -1 : 1);
        }
      }
    }
    const onScroll = () => { if (!native && !bar.hidden) { cancelAnimationFrame(frame); frame = requestAnimationFrame(paint); } };
    const observer = new MutationObserver(() => { if (!bar.hidden) { clearTimeout(timer); timer = setTimeout(() => refresh(), 100); } });
    observer.observe(root, { childList: true, subtree: true, characterData: true, attributes: true, attributeFilter: ['open', 'hidden', 'class'] });
    input.addEventListener('input', () => { clearTimeout(timer); timer = setTimeout(() => refresh(true), 100); });
    previous.onclick = () => move(-1); next.onclick = () => move(1); bar.querySelector('[data-close]').onclick = () => close();
    window.addEventListener('keydown', keydown, true);
    window.addEventListener('scroll', onScroll, true); window.addEventListener('resize', onScroll);
    return { open, close, refresh, destroy() {
      observer.disconnect(); close(false); cancelAnimationFrame(frame);
      window.removeEventListener('keydown', keydown, true); window.removeEventListener('scroll', onScroll, true); window.removeEventListener('resize', onScroll);
      bar.remove(); overlay.remove();
    } };
  }
  window.SecretaryCardFind = { attach };
})();
