module.exports = {
  appId: 'net.muratov.secretary.remote',
  productName: 'AI Secretary Remote',
  extraMetadata: { homepage: 'https://github.com/mumg/ai_secretary',
    description: 'AI Secretary remote desktop client',
    author: { name: 'AI Secretary contributors', email: 'noreply@github.com' },
    desktopName: 'ai-secretary-remote' },
  artifactName: 'AI-Secretary-Remote-${version}-${os}-${arch}.${ext}',
  directories: { output: '../../dist/light-desktop', buildResources: '../linux/assets' },
  files: ['main.cjs', 'preload.cjs', 'connect.html', 'connect.cjs', 'package.json', {from:'../macos/desktop-notifications.cjs',to:'desktop-notifications.cjs'}, {from:'../macos/assets/notification-icon.png',to:'notification-icon.png'}],
  extraResources: [
    { from: '../web/public', to: 'web', filter: ['app.html', 'reports.html', 'report-new.html', 'help.html', 'assets/**'] },
    { from: 'bin', to: 'bin' }
  ],
  asar: true,
  mac: { target: [{ target: 'dmg', arch: ['universal'] }], category: 'public.app-category.productivity',
    minimumSystemVersion: '13.0', icon: '../macos/assets/secretary.icns' },
  win: { target: [{ target: 'nsis', arch: ['x64'] }], icon: '../windows/assets/secretary.ico',
    requestedExecutionLevel: 'asInvoker' },
  nsis: { oneClick: false, perMachine: false, allowToChangeInstallationDirectory: true },
  linux: {
    target: [{ target: 'AppImage', arch: ['x64'] }, { target: 'deb', arch: ['x64'] },
      { target: 'rpm', arch: ['x64'] }],
    category: 'Office', icon: '../linux/assets', executableName: 'ai-secretary-remote',
    desktop: { entry: { Name: 'AI Secretary Remote', Comment: 'AI Secretary remote client' } },
  },
  deb: { depends: ['libgtk-3-0', 'libnss3', 'libasound2', 'libxss1', 'libgbm1'] },
  rpm: { depends: ['gtk3', 'nss', 'alsa-lib', 'libXScrnSaver', 'mesa-libgbm'] },
  publish: null
};
