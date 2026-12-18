FROM debian:bookworm-slim
RUN apt-get update \
    && apt-get install -y --no-install-recommends clang llvm make libc6-dev linux-libc-dev \
    && rm -rf /var/lib/apt/lists/*
