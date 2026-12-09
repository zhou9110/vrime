# Self-hosting

[中文](./self-host.md)

VRIME is a **purely static** website. All computation, including the RIME input engine, runs in the browser through
WebAssembly. There is no backend and no database: you only need to put the build output on any static file server.

## Method 1: Docker (recommended)

Docker is the recommended way: you do not need Node.js, pnpm or any other development environment. The image already
contains the complete site (served by nginx, for amd64 and arm64), it is versioned, and upgrading is just switching to
a newer image. All you need is to [install Docker](https://docs.docker.com/get-docker/) first.

```sh
docker run -d --name vrime --restart unless-stopped -p 8000:80 ghcr.io/zhou9110/vrime:latest
```

Then open <http://localhost:8000>. In `-p 8000:80`, `8000` is the port on your computer and can be changed;
`--restart unless-stopped` starts the container again automatically after the computer restarts.

The image comes in two variants:

| Tag | Content | Size (estimated) |
| --- | --- | --- |
| `latest`, `2.4.0` | **Full**: includes the speech recognition model, so voice input works out of the box and offline | about 270MB to pull, about 410MB unpacked |
| `latest-slim`, `2.4.0-slim` | **Slim**: no speech model, voice input is unavailable, everything else is the same | about 95MB to pull, about 210MB unpacked |

Most people should use the full variant. Use the slim one if you only want to type, or want to save space or traffic.
You can also pin a specific version, for example `ghcr.io/zhou9110/vrime:2.4.0`.

**Upgrading**: pull the new image and recreate the container. As long as the address and port you use to open the site
stay the same, the settings and user dictionary saved in your browser are not affected (they live in the browser, not in
the container; a different port counts as a different website):

```sh
docker pull ghcr.io/zhou9110/vrime:latest
docker rm -f vrime
docker run -d --name vrime --restart unless-stopped -p 8000:80 ghcr.io/zhou9110/vrime:latest
```

> **About HTTPS**: the image itself only serves HTTP. On the computer that runs Docker, opening the site through
> `localhost` gives you every feature, including voice input. But when **other devices** (phones, headsets) open it
> through a LAN address, browsers only allow the microphone, app installation and offline caching over HTTPS, so with
> plain HTTP you can only type. If you need that, put Caddy, Traefik or a cloud load balancer in front of the container
> to provide HTTPS (see "Server requirements" below).

### Building the image yourself

```sh
# slim (default)
docker build -t vrime:slim .

# full: download the speech model from the given address at build time (no trailing slash)
docker build --build-arg ASR_MODEL_URL=https://your-host.example.com/asr -t vrime:full .

docker run -d --name vrime -p 8000:80 vrime:full
```

The [Dockerfile](../Dockerfile) in the repository root uses the prebuilt WASM committed to the repository and takes
about a minute (the full variant also needs to download the model). [Dockerfile.full](../Dockerfile.full) compiles the
whole WASM engine from scratch, which takes a long time and a lot of resources; you only need it if you modify the RIME
engine.

> For maintainers: to build the full image in CI, set the repository Actions variable `VOICE_RECOGNITION_CDN` to the
> address that hosts the model (no trailing `/`). Without it the full image fails to build.

## Method 2: Download the prebuilt files

The `latest` release on the [Releases](https://github.com/zhou9110/vrime/releases) page provides `vrime-dist.zip`.
Unzipped, it is a set of static files you can deploy as they are.

> **Note**: this archive is not updated automatically for every version (check the Releases page for when it was last
> updated), so it may be older than the version on vrime.org. If you need the latest version, build from source
> (Method 3).

## Method 3: Build from source

The repository already contains the prebuilt `rime.wasm` / `rime.js` / `rime.data` / `worker.js` and all the input
schemas, so you do **not** need emsdk, cmake, boost or any other C++ toolchain. Node.js and pnpm are enough.

```sh
# 1. Clone the repository (do not use --recurse-submodules)
git clone https://github.com/zhou9110/vrime.git
cd vrime

# 2. Install dependencies
npm i -g pnpm
pnpm i

# 3. Build
pnpm run build-app
```

When it finishes, the output is in the `dist/` directory. Deploy the whole directory to a static server.

To preview the result locally:

```sh
pnpm run preview
```

Then open <http://localhost:4173>.

> **Tip**: the build writes the current git commit into the page as version information. If you build outside a git
> repository (for example from a downloaded source archive), the version shows as `unknown`; you can also set it with
> the `COMMIT_SHA` environment variable.

> **About `pnpm run build`**: this is the full pipeline the maintainers use for releases (type checking, pruning the
> input schemas, recompiling the worker). For self-hosting, `pnpm run build-app` is enough.

## Deploying to a hosting platform

Netlify, Vercel, Cloudflare Pages, GitHub Pages and similar platforms all work, with these settings:

| Setting | Value |
| --- | --- |
| Node.js version | 20 or later |
| Install command | `npm i -g pnpm && pnpm i` |
| Build command | `pnpm run build-app` |
| Output directory | `dist` |

## Server requirements

* **HTTPS is required**: PWA installation, the service worker and the microphone (voice input) all need a secure
  context. `localhost` is the exception, which is convenient for local testing.
* The **MIME type of `.wasm` files** must be `application/wasm`. Mainstream servers and hosting platforms already
  configure this; if you set up a server such as Apache yourself, check it.
* **Enabling gzip / brotli compression is recommended.** `rime.wasm`, `rime.data` and the schema files are large, and
  compression noticeably speeds up the first load. After the first load they are cached, and the app then works offline.
* **No history fallback is needed**: the app is a single page and does not rely on server-side routing.
* **It can be deployed under a sub-path**, for example `https://example.com/vrime/` (open it with the trailing `/`).

## Voice input (optional)

Voice input uses the WebAssembly model of [Sherpa-ONNX](https://github.com/k2-fsa/sherpa-onnx).
These two large model files (about 210MB in total) are **not in the repository**:

* `sherpa-onnx-wasm-main-asr.wasm`
* `sherpa-onnx-wasm-main-asr.data`

The **Docker full** image already includes them, so there is nothing to do.
With the other deployment methods, if you do not provide these two files, only the voice input button stops working
(the download reports an error); the rest of the input features are not affected.
To enable voice input, there are two options:

1. Put the two files in the `public/` directory (or in the root of `dist/` after the build), so that they are served
   from the same origin as the site;
2. Host them at another address (for example object storage or a CDN) and pass an address **ending in `/`** through an
   environment variable at build time:

   ```sh
   VOICE_RECOGNITION_CDN=https://your-host.example.com/asr/ pnpm run build-app
   ```

   That address must allow cross-origin requests (CORS).

If you already have an address that hosts these two files, you can download them into `public/` with
`pnpm run speech-model` (the `VOICE_RECOGNITION_CDN` read by this script has **no** trailing `/`).

> **Known caching issue**: the app tries to cache the model in the browser's IndexedDB, but in our tests writing the
> roughly 200MB `sherpa-onnx-wasm-main-asr.data` to the cache failed with an `AbortError` (only the small `.wasm` file
> was cached). That means the model of about 200MB may be downloaded again every time you open the voice panel. This is
> usually not a problem when the model is served from your own computer or LAN; on a slow network, mind the traffic.

## Updating a deployment

Docker: pull the new image and recreate the container (see Method 1). Other methods: pull the new code, rebuild and
overwrite `dist/`. The app is a PWA with auto-update enabled: the next time a user opens the page, the new version is
fetched in the background and takes effect on the following load.

## Advanced

* To modify or add input schemas, or to recompile the WASM, see [customize.md](./customize.md) and the development
  workflow in the [README](../README.md).
* To move the large files (engine, fonts) to a CDN, set the `LIBRESERVICE_CDN` (and `RIME_CDN`) environment variables at
  build time. For self-hosting you normally do **not** need this: by default every resource is deployed together with
  the site.
* License: this project is released under AGPL-3.0-or-later. If you modify it and offer it as a service to others, the
  license requires you to publish your modified source code; see [LICENSE](../LICENSE).
