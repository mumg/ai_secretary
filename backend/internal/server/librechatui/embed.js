(() => {
  document.documentElement.classList.add('secretary-embed');
  if (parent === window) return;

  function publishConversation() {
    const conversation = location.pathname.match(/\/c\/([0-9a-f-]{36})\/?$/i)?.[1];
    if (conversation) parent.postMessage({ type: 'secretary:librechat-conversation', conversation }, location.origin);
  }

  for (const method of ['pushState', 'replaceState']) {
    const navigate = history[method];
    history[method] = function (...args) {
      const result = navigate.apply(this, args);
      publishConversation();
      return result;
    };
  }
  addEventListener('popstate', publishConversation);
  publishConversation();
})();
