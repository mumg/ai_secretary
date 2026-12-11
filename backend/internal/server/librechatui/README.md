# LibreChat client

`client.zip` contains the production web client from LibreChat v0.8.9,
licensed under the MIT license in this directory. The source is the `/app/client/dist`
directory in `ghcr.io/librechat-ai/librechat:v0.8.9@sha256:4a3967a47031c1fdba8302a6a341be7671101e40b617f7934ba25aac69fcea2b`.
The archive includes `index.html`, `assets/`, `theme-boot.json`, and
`manifest.webmanifest`, omitting duplicate precompressed assets. The HTML sets
its base to `/librechat/`, loads the sibling embedding files, and omits the
upstream service-worker registration. The Go server serves these assets from
its binary on the same origin as the rest of the application.
