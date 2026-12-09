# Lightweight build: uses the prebuilt WASM engine and schemas committed in
# the repository, so no emsdk / C++ toolchain is needed.
# To compile the WASM engine from scratch, use Dockerfile.full instead.
#
# Two variants:
#   slim (default)  docker build -t vrime .
#       No speech model in the image (about 330MB smaller). Voice input is
#       unavailable, unless ASR_CDN_URL is given:
#         docker build --build-arg ASR_CDN_URL=https://host/path -t vrime .
#       then the address is built into the web app and the browser downloads the
#       model from there when voice input is used (needs internet access).
#   full            docker build --build-arg ASR_MODEL_URL=https://host/path -t vrime .
#       Downloads sherpa-onnx-wasm-main-asr.{wasm,data} (~210MB) from
#       ASR_MODEL_URL (no trailing slash) and ships them in the image, so voice
#       input works offline.
# Both URL arguments may be given with or without a trailing slash. Use at most
# one; if both are given, ASR_MODEL_URL wins.

FROM --platform=$BUILDPLATFORM node:22-bookworm-slim AS builder

# The build runs without a .git directory; pass the commit explicitly.
ARG COMMIT_SHA=unknown
ENV COMMIT_SHA=${COMMIT_SHA}

RUN npm i -g pnpm@9.12.2

WORKDIR /vrime
COPY package.json pnpm-lock.yaml* .npmrc ./
RUN pnpm i

COPY . .

# Not named VOICE_RECOGNITION_CDN on purpose: build ARGs are visible to every
# later RUN, and the web build would then bake that CDN into the app instead
# of loading the models from the image itself.
ARG ASR_MODEL_URL=
ARG ASR_CDN_URL=
RUN if [ -n "$ASR_MODEL_URL" ]; then \
      VOICE_RECOGNITION_CDN="${ASR_MODEL_URL%/}" pnpm run speech-model; \
    fi
# ASR_CDN_URL (slim): the browser appends the file name to this address, so it
# needs a trailing slash. Ignored when the model is shipped in the image.
RUN if [ -n "$ASR_CDN_URL" ] && [ -z "$ASR_MODEL_URL" ]; then \
      export VOICE_RECOGNITION_CDN="${ASR_CDN_URL%/}/"; \
    fi; \
    pnpm run build-app

FROM nginx:1.27-alpine-slim

# openssl is only used at container start, to create the optional self-signed
# HTTPS certificate (see docker/40-vrime-https.sh).
RUN apk add --no-cache openssl

COPY docker/nginx.conf /etc/nginx/conf.d/default.conf
COPY docker/site.conf /etc/nginx/vrime-site.conf
COPY docker/https.conf /etc/vrime/https.conf
COPY --chmod=755 docker/40-vrime-https.sh /docker-entrypoint.d/40-vrime-https.sh
COPY --from=builder /vrime/dist /usr/share/nginx/html

EXPOSE 80 443
