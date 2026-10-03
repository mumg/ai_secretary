'use strict';
const language = navigator.language.toLowerCase().startsWith('zh') ? 'zh' : navigator.language.toLowerCase().startsWith('ru') ? 'ru' : 'en';
const copy = {
  ru: ['Для подключения выберите файл, полученный в настройках основного приложения.', 'Выбрать файл подключения', 'Подключение…'],
  en: ['To connect, select the file downloaded from the main application settings.', 'Choose connection file', 'Connecting…'],
  zh: ['请选择从主应用设置中下载的连接文件。', '选择连接文件', '正在连接…']
}[language];
document.documentElement.lang = language;
document.getElementById('instructions').textContent = copy[0];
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
