'use strict';
const language = navigator.language.toLowerCase().startsWith('zh') ? 'zh' : navigator.language.toLowerCase().startsWith('ru') ? 'ru' : 'en';
const copy = {
  ru: ['Для подключения выберите файл, полученный в настройках основного приложения.', 'Выбрать файл подключения', 'Подключение…', 'Тема', 'Как в системе', 'Светлая', 'Тёмная'],
  en: ['To connect, select the file downloaded from the main application settings.', 'Choose connection file', 'Connecting…', 'Theme', 'System', 'Light', 'Dark'],
  zh: ['请选择从主应用设置中下载的连接文件。', '选择连接文件', '正在连接…', '主题', '跟随系统', '浅色', '深色']
}[language];
document.documentElement.lang = language;
document.getElementById('instructions').textContent = copy[0];
document.getElementById('theme-label').textContent = copy[3];
const themeSelect = document.getElementById('theme');
for (const [index, option] of [...themeSelect.options].entries()) option.textContent = copy[index + 4];
const media = matchMedia('(prefers-color-scheme: dark)');
const themes = ['system', 'light', 'dark'];
let theme = themes.includes(window.SecretaryConnection.themePreference) ? window.SecretaryConnection.themePreference : 'dark';
const applyTheme = () => {
  document.documentElement.dataset.theme = theme === 'system' ? (media.matches ? 'dark' : 'light') : theme;
};
themeSelect.value = theme;
themeSelect.addEventListener('change', () => {
  theme = themeSelect.value;
  applyTheme();
  void window.SecretaryConnection.saveTheme(theme).catch(() => {});
});
media.addEventListener?.('change', () => { if (theme === 'system') applyTheme(); });
applyTheme();
const button = document.getElementById('import');
button.textContent = copy[1];
button.addEventListener('click', async () => {
  button.disabled = true;
  document.getElementById('error').textContent = '';
  document.getElementById('status').textContent = copy[2];
  const result = await window.SecretaryConnection.importFile();
  if (!result.ok) {
    document.getElementById('error').textContent = result.error || '';
    document.getElementById('status').textContent = '';
  }
  button.disabled = false;
});
