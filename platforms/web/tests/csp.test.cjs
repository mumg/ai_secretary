const { test } = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const http = require('node:http');
const { chromium } = require('playwright-core');

const root = path.resolve(__dirname, '../../..');
const chrome = [process.env.CHROME_BIN,
  '/Applications/Google Chrome.app/Contents/MacOS/Google Chrome',
  '/usr/bin/chromium', '/usr/bin/chromium-browser', '/usr/bin/google-chrome',
].find(file => file && fs.existsSync(file));

test('browser renders the QR under production CSP while data scripts remain blocked', {
  skip: chrome ? false : 'Set CHROME_BIN to run the browser CSP regression test',
}, async t => {
  const policy = process.env.CSP_HEADER_FILE
    ? fs.readFileSync(process.env.CSP_HEADER_FILE, 'utf8').trim()
    : fs.readFileSync(path.join(root, 'infra/caddy/Caddyfile'), 'utf8')
      .match(/Content-Security-Policy "([^"]+)"/)[1].replaceAll('{$PUBLIC_HOST:localhost}', 'localhost');
  const qr = fs.readFileSync(path.join(root, 'platforms/android/app/src/androidTest/assets/mobile-identity/test-identity.png')).toString('base64');
  const server = http.createServer((req, res) => {
    if (req.url === '/check.js') {
      res.writeHead(200, { 'Content-Type': 'text/javascript' });
      res.end(`
        document.addEventListener('securitypolicyviolation', event => {
          if (event.effectiveDirective === 'script-src-elem' && event.blockedURI === 'data')
            document.body.dataset.scriptBlocked = 'yes';
        });
        const image = new Image();
        image.onload = () => { document.body.dataset.qrLoaded = image.naturalWidth > 0 ? 'yes' : 'no'; };
        image.onerror = () => { document.body.dataset.qrLoaded = 'no'; };
        image.src = 'data:image/png;base64,${qr}';
        const script = document.createElement('script');
        script.src = 'data:text/javascript,document.body.dataset.unsafeScript="executed"';
        document.head.append(script);
      `);
      return;
    }
    res.writeHead(200, { 'Content-Type': 'text/html', 'Content-Security-Policy': policy });
    res.end('<!doctype html><html><head><script src="/check.js" defer></script></head><body></body></html>');
  });
  await new Promise(resolve => server.listen(0, '127.0.0.1', resolve));
  t.after(() => server.close());
  const browser = await chromium.launch({ executablePath: chrome, headless: true });
  t.after(() => browser.close());
  const page = await browser.newPage();
  await page.goto(`http://127.0.0.1:${server.address().port}/`);
  await page.waitForFunction(() => document.body.dataset.qrLoaded && document.body.dataset.scriptBlocked);
  const { qrLoaded, scriptBlocked, unsafeScript } = await page.locator('body').evaluate(body => ({ ...body.dataset }));
  assert.equal(qrLoaded, 'yes');
  assert.equal(scriptBlocked, 'yes');
  assert.equal(unsafeScript, undefined);
});
