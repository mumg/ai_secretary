ARG CPU_BUILD_IMAGE=debian:bookworm-slim
FROM ${CPU_BUILD_IMAGE} AS engine-build
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates cmake g++ make && rm -rf /var/lib/apt/lists/*
ADD --checksum=sha256:d07ca001968d167743b97841298845bdabf86cc5a4e555f39e522e57b7ea0207 https://github.com/ggml-org/llama.cpp/archive/refs/tags/b11609.tar.gz /tmp/llama.tar.gz
RUN mkdir /src && tar -xzf /tmp/llama.tar.gz -C /src --strip-components=1 \
    && cmake -S /src -B /build -DCMAKE_BUILD_TYPE=Release -DBUILD_SHARED_LIBS=OFF \
       -DGGML_NATIVE=OFF -DGGML_OPENMP=OFF -DGGML_BLAS=OFF -DGGML_RPC=OFF \
       -DLLAMA_OPENSSL=OFF -DLLAMA_CURL=OFF -DLLAMA_BUILD_TESTS=OFF \
       -DLLAMA_BUILD_EXAMPLES=OFF -DLLAMA_BUILD_SERVER=ON -DLLAMA_BUILD_UI=OFF -DLLAMA_USE_PREBUILT_UI=OFF \
    && cmake --build /build --target llama-server -j 4

FROM debian:bookworm-slim AS vulkan-build
ADD --checksum=sha256:8aff188828de76492343e19905f72408c10f5b870a03592155b0e7dd19b76ed0 https://github.com/ggml-org/llama.cpp/releases/download/b11609/llama-b11609-bin-ubuntu-vulkan-x64.tar.gz /tmp/vulkan.tar.gz
RUN mkdir /vulkan && tar -xzf /tmp/vulkan.tar.gz -C /vulkan --strip-components=1

FROM node:24.14.0-trixie-slim@sha256:8c8f12cedb96c3b59642cf30d713943c2b223990c9919b96a141681f62e6e292 AS runtime
ARG APP_VERSION
LABEL org.opencontainers.image.version=${APP_VERSION}
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates libstdc++6 libgomp1 libssl3t64 libvulkan1 mesa-vulkan-drivers \
    && rm -rf /var/lib/apt/lists/* \
    && groupadd --gid 10001 improver && useradd --uid 10001 --gid 10001 --no-create-home improver \
    && mkdir -p /service/engine /models /run/embedding && chown -R 10001:10001 /models /run/embedding
WORKDIR /service
COPY --from=engine-build /build/bin/llama-server /service/engine/llama-server
COPY --from=engine-build /src/LICENSE /service/engine/LICENSE
COPY --from=vulkan-build /vulkan /service/engine/vulkan/
COPY embedding-service/engines-linux.json /service/engine/engines.json
COPY embedding-service/ryzen-ai.cjs embedding-service/desktop.cjs embedding-service/llama-runtime.cjs embedding-service/local-maintenance.cjs embedding-service/llama-log.cjs embedding-service/local-models.cjs embedding-service/llm-models.json embedding-service/embedding-models.json embedding-service/container.cjs embedding-service/model.json embedding-service/MODEL-LICENSE embedding-service/MODEL-NOTICE /service/
USER 10001:10001
ENV EMBEDDING_HOST=0.0.0.0 EMBEDDING_PORT=8090 EMBEDDING_DATA_DIR=/models
VOLUME ["/models", "/run/embedding"]
EXPOSE 8090
HEALTHCHECK --interval=10s --start-period=180s --timeout=5s CMD node -e "fetch('http://127.0.0.1:8090/live').then(r=>process.exit(r.ok?0:1)).catch(()=>process.exit(1))"
CMD ["node", "container.cjs"]

# The larger CUDA runtime is built only with --target cuda. CPU and Vulkan
# hosts do not download it. Official CUDA binaries require glibc >= 2.38 and
# GLIBCXX >= 3.4.32; the pinned Trixie runtime provides both.
FROM debian:bookworm-slim AS cuda-build
ADD --checksum=sha256:79d13d97eeee576a9e5a5194c678fdac67cb038c37a68e77530ba7cd4df0802d https://github.com/ggml-org/llama.cpp/releases/download/b11609/llama-b11609-bin-ubuntu-cuda-12.8-x64.tar.gz /tmp/cuda.tar.gz
ADD --checksum=sha256:4a99871b8b69bac3ae8ca4f6b8a965e426a17330c38af43addc2debea448acab https://github.com/ggml-org/llama.cpp/releases/download/b11609/cudart-llama-b11609-bin-ubuntu-cuda-12.8-x64.tar.gz /tmp/runtime.tar.gz
RUN mkdir /cuda && tar -xzf /tmp/cuda.tar.gz -C /cuda --strip-components=1 \
    && tar -xzf /tmp/runtime.tar.gz -C /cuda --strip-components=1

FROM runtime AS cuda
COPY --from=cuda-build /cuda /service/engine/cuda/
COPY embedding-service/engines-linux-cuda.json /service/engine/engines.json

FROM debian:bookworm-slim AS rocm-build
ADD --checksum=sha256:9808ad5256fea26c1fdc6222c066ca741582c471997a5fd16eca5aead1e97d25 https://github.com/ggml-org/llama.cpp/releases/download/b11609/llama-b11609-bin-ubuntu-rocm-10.0-x64.tar.gz /tmp/rocm.tar.gz
RUN mkdir /rocm && tar -xzf /tmp/rocm.tar.gz -C /rocm --strip-components=1 \
    && test -x /rocm/llama-server && test -s /rocm/libggml-hip.so

FROM runtime AS rocm
COPY --from=rocm-build /rocm /service/engine/rocm/
COPY embedding-service/engines-linux-rocm.json /service/engine/engines.json

FROM runtime AS final
