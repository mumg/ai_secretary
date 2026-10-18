FROM ubuntu:22.04@sha256:5ec03bb3441e8b0bf3b4f9cd4629a1ae763010dc3035bb8da3ae6cf026486401

ARG DEBIAN_FRONTEND=noninteractive
RUN apt-get update && apt-get install -y --no-install-recommends \
    build-essential bison flex ca-certificates curl && rm -rf /var/lib/apt/lists/*

WORKDIR /build
RUN curl --fail --location --retry 3 -o postgresql-17.6.tar.bz2 \
    https://ftp.postgresql.org/pub/source/v17.6/postgresql-17.6.tar.bz2 \
    && echo 'e0630a3600aea27511715563259ec2111cd5f4353a4b040e0be827f94cd7a8b0  postgresql-17.6.tar.bz2' | sha256sum -c - \
    && tar -xjf postgresql-17.6.tar.bz2
WORKDIR /build/postgresql-17.6
RUN ./configure --prefix=/opt/ai-secretary/postgres --without-readline --without-zlib --without-icu --disable-nls \
    && make -j4 && make install \
    && make -C contrib/pg_trgm -j4 && make -C contrib/pg_trgm install \
    && cp COPYRIGHT /opt/ai-secretary/postgres/COPYRIGHT
