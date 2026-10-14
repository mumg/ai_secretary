# Keep PostgreSQL 17 and its Alpine runtime so existing clusters retain their ABI.
FROM postgres:17.6-alpine AS extension-build
RUN apk add --no-cache build-base
ADD --checksum=sha256:a9094dfb85ccdde3cbb295f1086d4c71a20db1d26bf1d6c39f07a7d164033eb4 https://github.com/pgvector/pgvector/archive/refs/tags/v0.8.1.tar.gz /tmp/pgvector.tar.gz
RUN mkdir /src && tar -xzf /tmp/pgvector.tar.gz -C /src --strip-components=1 \
    && make -C /src OPTFLAGS="" with_llvm=no \
    && make -C /src install with_llvm=no

FROM postgres:17.6-alpine
ARG APP_VERSION
LABEL org.opencontainers.image.version=${APP_VERSION}
COPY --from=extension-build /usr/local/lib/postgresql/vector.so /usr/local/lib/postgresql/vector.so
COPY --from=extension-build /usr/local/share/postgresql/extension/vector* /usr/local/share/postgresql/extension/
COPY --from=extension-build /src/LICENSE /usr/local/share/pgvector/LICENSE
