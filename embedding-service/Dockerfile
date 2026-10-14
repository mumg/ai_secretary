FROM debian:bookworm-slim AS engine-build
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates cmake g++ make && rm -rf /var/lib/apt/lists/*
ADD --checksum=sha256:d07ca001968d167743b97841298845bdabf86cc5a4e555f39e522e57b7ea0207 https://github.com/ggml-org/llama.cpp/archive/refs/tags/b11609.tar.gz /tmp/llama.tar.gz
RUN mkdir /src && tar -xzf /tmp/llama.tar.gz -C /src --strip-components=1 \
    && cmake -S /src -B /build -DCMAKE_BUILD_TYPE=Release -DBUILD_SHARED_LIBS=OFF \
       -DGGML_NATIVE=OFF -DGGML_OPENMP=OFF -DGGML_BLAS=OFF -DGGML_RPC=OFF \
       -DLLAMA_OPENSSL=OFF -DLLAMA_CURL=OFF -DLLAMA_BUILD_TESTS=OFF \
       -DLLAMA_BUILD_EXAMPLES=OFF -DLLAMA_BUILD_SERVER=ON -DLLAMA_BUILD_UI=OFF -DLLAMA_USE_PREBUILT_UI=OFF \
    && cmake --build /build --target llama-server -j 4

FROM python:3.12-slim AS model-build
COPY embedding-service/model.json embedding-service/download_model.py /model/
RUN python /model/download_model.py /model/model.gguf

FROM node:24.14.0-bookworm-slim
ARG APP_VERSION
LABEL org.opencontainers.image.version=${APP_VERSION}
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates libstdc++6 \
    && rm -rf /var/lib/apt/lists/* \
    && groupadd --gid 10001 improver && useradd --uid 10001 --gid 10001 --no-create-home improver \
    && mkdir -p /service/engine /models /run/embedding && chown -R 10001:10001 /models /run/embedding
WORKDIR /service
COPY --from=engine-build /build/bin/llama-server /service/engine/llama-server
COPY --from=engine-build /src/LICENSE /service/engine/LICENSE
COPY --from=model-build /model/model.gguf /service/model.gguf
COPY embedding-service/desktop.cjs embedding-service/llama-runtime.cjs embedding-service/container.cjs embedding-service/model.json embedding-service/MODEL-LICENSE embedding-service/MODEL-NOTICE /service/
USER 10001:10001
ENV EMBEDDING_HOST=0.0.0.0 EMBEDDING_PORT=8090 EMBEDDING_DATA_DIR=/models
VOLUME ["/models", "/run/embedding"]
EXPOSE 8090
HEALTHCHECK --interval=10s --start-period=180s --timeout=5s CMD node -e "fetch('http://127.0.0.1:8090/live').then(r=>process.exit(r.ok?0:1)).catch(()=>process.exit(1))"
CMD ["node", "container.cjs"]
