const { test } = require('node:test');
const assert = require('node:assert/strict');
const { LinuxServices, unitQuote } = require('../linux-services.cjs');

const connection = {
  apiPort: 18000, parserPort: 18080, databasePort: 15432, embeddingPort: 18090,
  httpsPort: 18443, httpPort: 18081, publicHost: '',
};

test('Linux user units run bundled components without secrets or elevated privileges',
  { skip: process.platform === 'win32' }, () => {
  const services = new LinuxServices({ payload: '/tmp/ai-secretary-payload',
    data: '/tmp/AI Secretary test', label: 'net.muratov.secretary.test' });
  services.runtime = '/tmp/AI Secretary test/runtime/0.1.0';
  services.libraryPath = `${services.runtime}/postgres/lib`;
  for (const name of ['database', 'embedding', 'parser', 'api', 'worker', 'proxy']) {
    const unit = services.unit(name, connection);
    assert.match(unit, /WantedBy=default\.target/);
    assert.match(unit, /NoNewPrivileges=true/);
    assert.match(unit, /UMask=0077/);
    assert.match(unit, /Restart=always/);
    assert.match(unit, /ExecStart="\/tmp\/AI Secretary test\/runtime\/0\.1\.0\//);
    assert.match(unit, /WorkingDirectory=\/tmp\/AI Secretary test\n/);
    assert.doesNotMatch(unit, /PGPASSWORD|database-password[^\n]*=/);
    assert.doesNotMatch(unit, /User=root/);
  }
  assert.match(services.unit('api', connection), /After=.*database\.service.*parser\.service/);
  assert.equal(services.environment(connection).LOCAL_WEB_ONLY, 'true');
  assert.equal(services.environment(connection).LISTEN_ADDR, '127.0.0.1:18000');
  assert.equal(services.agentFile('api'), `${services.agents}/net.muratov.secretary.test.api.service`);
});

test('systemd command arguments escape spaces, percent and dollar signs', () => {
  assert.equal(unitQuote('/tmp/A B%$"', true), '"/tmp/A B%%$$\\""');
});
