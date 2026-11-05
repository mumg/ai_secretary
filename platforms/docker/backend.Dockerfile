FROM --platform=$BUILDPLATFORM golang:1.26.0-alpine AS server-build
WORKDIR /src/backend
COPY platforms/windows/go.mod platforms/windows/go.sum /src/platforms/windows/
COPY platforms/windows/internal /src/platforms/windows/internal
COPY platforms/windows/diagnostics /src/platforms/windows/diagnostics
COPY backend/go.mod backend/go.sum ./
RUN go mod download
COPY backend/cmd ./cmd
COPY backend/internal ./internal
COPY version ./version
ARG TARGETOS=linux
ARG TARGETARCH
ARG APP_VERSION
RUN test "$APP_VERSION" = "$(cat version)" \
    && CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath \
       -ldflags "-s -w -X main.version=$APP_VERSION" -o /out/improver ./cmd/improver

FROM python:3.13.7-alpine AS web-build
COPY platforms/web/public /web
COPY platforms/browser-extension /extension
RUN python /extension/build.py --output /tmp/extension.zip --backend-web /web

FROM node:24-alpine AS editor-build
WORKDIR /editor-runtime
COPY platforms/editor-runtime/package.json platforms/editor-runtime/package-lock.json ./
RUN npm ci --ignore-scripts --no-audit --no-fund
COPY platforms/editor-runtime/worker.cjs ./

FROM alpine:3.22
RUN apk add --no-cache ca-certificates nodejs chromium \
    && addgroup -S -g 10001 improver \
    && adduser -S -D -u 10001 -G improver improver \
    && mkdir -p /data/attachments /app \
    && chown -R improver:improver /data /app
WORKDIR /app
COPY --from=server-build /out/improver /usr/local/bin/improver
COPY --from=web-build /web /app/web
COPY --from=editor-build /editor-runtime /app/editor-runtime
COPY backend/third_party /app/third_party
USER improver
ENV WEB_DIR=/app/web LISTEN_ADDR=0.0.0.0:8000
ENV SECRETARY_EDITOR_RUNTIME=/usr/bin/node SECRETARY_EDITOR_RUNTIME_ENTRY=/app/editor-runtime/worker.cjs SECRETARY_EDITOR_BROWSER=/usr/bin/chromium
ARG APP_VERSION
ARG SOURCE_REVISION=unknown
LABEL org.opencontainers.image.title="AI Секретарь" \
    org.opencontainers.image.source="https://github.com/mumg/ai_secretary" \
    org.opencontainers.image.version="${APP_VERSION}" \
    org.opencontainers.image.revision="${SOURCE_REVISION}"
EXPOSE 8000
CMD ["improver", "serve"]
