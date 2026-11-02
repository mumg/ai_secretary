'use strict';
// Node's path permissions do not reliably confine pre-existing symlinks.
// The host rejects them before launch; hosted code cannot introduce links.
const fs = require('node:fs');
function denied() {
  const error = new Error('Links are not permitted in a plugin workspace');
  error.code = 'ERR_ACCESS_DENIED';
  throw error;
}
for (const name of ['link', 'symlink']) {
  fs[name] = denied;
  fs[name + 'Sync'] = denied;
  fs.promises[name] = async () => denied();
}
require('node:module').syncBuiltinESMExports();
