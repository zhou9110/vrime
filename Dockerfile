# Lightweight build: uses the prebuilt WASM engine and schemas committed in
# the repository, so no emsdk / C++ toolchain is needed.
# To compile the WASM engine from scratch, use Dockerfile.full instead.
#
# Two variants:
#   slim (default)  docker build -t vrime .
#       No speech model: voice input is unavailable (about 330MB smaller).
#   full            docker build --build-arg ASR_MODEL_URL=https://host/path -t vrime .
#       Downloads sherpa-onnx-wasm-main-asr.{wasm,data} (~210MB) from
#       ASR_MODEL_URL (no trailing slash) and ships them in the image, so voice
#       input works offline.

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
RUN if [ -n "$ASR_MODEL_URL" ]; then \
      VOICE_RECOGNITION_CDN="$ASR_MODEL_URL" pnpm run speech-model; \
    fi
RUN pnpm run build-app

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
