module.exports = {
  appId: 'net.muratov.secretary.remote',
  productName: 'AI Secretary Remote',
  artifactName: 'AI-Secretary-Remote-${version}-${os}-${arch}.${ext}',
  directories: { output: '../dist/light-desktop' },
  files: ['main.cjs', 'preload.cjs', 'connect.html', 'connect.cjs', 'package.json'],
  extraResources: [
    { from: '../backend/web', to: 'web', filter: ['app.html', 'reports.html', 'report-new.html', 'help.html', 'assets/**'] },
    { from: 'bin', to: 'bin' }
  ],
  asar: true,
  mac: { target: [{ target: 'dmg', arch: ['universal'] }], category: 'public.app-category.productivity',
    minimumSystemVersion: '13.0', icon: '../macos/assets/secretary.icns' },
  win: { target: [{ target: 'nsis', arch: ['x64'] }], icon: '../windows/assets/secretary.ico',
    requestedExecutionLevel: 'asInvoker' },
  nsis: { oneClick: false, perMachine: false, allowToChangeInstallationDirectory: true },
  publish: null
};
