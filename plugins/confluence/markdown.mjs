import MarkdownIt from "./vendor/markdown-it.cjs";

// Confluence's storage representation is XML with XHTML elements and ac/ri
// extensions. Never pass raw Markdown HTML through as executable storage markup.
const markdown = new MarkdownIt({ html: false, xhtmlOut: true });
const escape = markdown.utils.escapeHtml;
const cdata = (text) => String(text).replaceAll("]]>", "]]]]><![CDATA[>");
const languages = {
  js: "javascript",
  ts: "typescript",
  py: "python",
  sh: "bash",
  shell: "bash",
  yml: "yaml",
  "c++": "cpp",
};
markdown.renderer.rules.fence = (tokens, index) => {
  const token = tokens[index];
  const hint = token.info.trim().split(/\s+/)[0];
  const language = languages[hint] || hint;
  const parameter = /^[a-zA-Z0-9_+/-]{1,40}$/.test(language)
    ? `<ac:parameter ac:name="language">${escape(language)}</ac:parameter>`
    : "";
  return `<ac:structured-macro ac:name="code">${parameter}<ac:plain-text-body><![CDATA[${cdata(token.content)}]]></ac:plain-text-body></ac:structured-macro>\n`;
};
markdown.renderer.rules.code_block = markdown.renderer.rules.fence;
markdown.renderer.rules.s_open = () =>
  '<span style="text-decoration: line-through;">';
markdown.renderer.rules.s_close = () => "</span>";
markdown.renderer.rules.image = (tokens, index, options, env, renderer) => {
  const token = tokens[index];
  const src = token.attrGet("src") || "";
  const alt = renderer.renderInlineAsText(token.children || [], options, env);
  if (!/^https?:\/\//i.test(src)) return escape(alt);
  return `<ac:image ac:alt="${escape(alt)}"><ri:url ri:value="${escape(src)}" /></ac:image>`;
};

export function markdownToStorage(body) {
  // XML 1.0 cannot represent these control characters, even when escaped.
  const clean = String(body).replace(
    /[\u0000-\u0008\u000B\u000C\u000E-\u001F\uFFFE\uFFFF]/g,
    "",
  );
  return markdown.render(clean).trim();
}
