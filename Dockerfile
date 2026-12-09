# Lightweight build: uses the prebuilt WASM engine and schemas committed in
# the repository, so no emsdk / C++ toolchain is needed.
# To compile the WASM engine from scratch, use Dockerfile.full instead.

FROM --platform=$BUILDPLATFORM node:22-bookworm-slim AS builder

# The build runs without a .git directory; pass the commit explicitly.
ARG COMMIT_SHA=unknown
ENV COMMIT_SHA=${COMMIT_SHA}

RUN npm i -g pnpm@9.12.2

WORKDIR /vrime
COPY package.json pnpm-lock.yaml* .npmrc ./
RUN pnpm i

COPY . .
RUN pnpm run build-app

FROM nginx:1.27-alpine-slim

COPY docker/nginx.conf /etc/nginx/conf.d/default.conf
COPY --from=builder /vrime/dist /usr/share/nginx/html

EXPOSE 80
