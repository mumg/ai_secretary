# Isolated editor runtime

Generic browser implementation of [the editor SDK](../../plugin-sdk/EDITORS.md).
The Docker backend includes Node, Chromium and this worker. Run as an unprivileged
user with Chromium sandboxing enabled. Compose supplies `seccomp.json`, allowing
Chromium to create its user namespaces; neither `SYS_ADMIN` nor `--no-sandbox`
is used. Hosts must permit unprivileged user namespaces.

The seccomp profile is the unchanged upstream Playwright v1.58.2 profile:
https://github.com/microsoft/playwright/blob/v1.58.2/utils/docker/seccomp_profile.json
SHA-256: `cc3e61cabda6bbc1e53e54d27ba4d55a9d3be829b6dd1a596f4a7b31b1cc7849`.
See the [upstream Docker guidance](https://playwright.dev/docs/docker).

The worker accepts a bounded JSON job on stdin and emits one
`SECRETARY_EDITOR_RESULT:` line. All HTTP and WebSocket requests are intercepted;
only verified files below the job root are served. Documents and browser logs
are not emitted. The worker closes its isolated browser on completion or cancel.
