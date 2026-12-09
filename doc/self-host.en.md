# Self-hosting

[中文](./self-host.md)

VRIME is a **purely static** website. All computation, including the RIME input engine, runs in the browser through
WebAssembly. There is no backend and no database: you only need to put the build output on any static file server.

## Method 1: Docker (recommended)

No Node.js, pnpm or other development environment needed. The image contains the complete site (served by nginx, for
amd64 and arm64).

TL;DR:

1. [Install Docker](https://docs.docker.com/get-docker/) first.
2. Run:

   ```sh
   docker run -d --name vrime --restart unless-stopped \
     -p 8000:80 -p 8443:443 \
     -v vrime-certs:/etc/vrime/certs \
     ghcr.io/zhou9110/vrime:latest
   ```

3. Open <http://localhost:8000>.

* `-p 8000:80 -p 8443:443`: the HTTP and HTTPS ports; the number on the left is the port on your computer and can be changed.
* `-v vrime-certs:...`: keeps the HTTPS certificate, so it stays the same when the container is recreated.
* `--restart unless-stopped`: starts the container again after the computer restarts.

The image comes in two variants:

| Tag | Content | Download size |
| --- | --- | --- |
| `latest`, `2.4.0` | **Full**: includes the speech recognition model, so voice input works out of the box and offline | about 270MB |
| `latest-slim`, `2.4.0-slim` | **Slim**: no speech model, voice input is unavailable, everything else is the same | about 95MB |

**Upgrading**: `docker pull` the new image, `docker rm -f vrime`, then run the `docker run` command above again.
As long as the address and port you open the site with stay the same, the settings and user dictionary saved in your
browser are not affected.

<details>
<summary><b>Advanced: HTTPS (for other devices on your network)</b></summary>

The image serves both HTTP (80) and HTTPS (443, self-signed certificate). On this computer, opening the site through
`localhost` does not need HTTPS. When **other devices** (phones, headsets) open it through a LAN address, browsers only
allow the microphone, app installation and offline caching over HTTPS.

When another device opens `https://<computer address>:8443`, the browser warns that the certificate is not trusted (it
is self-signed and only covers `localhost`). Click "Advanced → Proceed anyway" to use the site, but you cannot install
the app or use it offline.

* To make other devices fully trust the site, put Caddy, Traefik or similar in front and let it provide a trusted certificate; or use the single-file program of Method 4 instead (install its root certificate once).
* `-e VRIME_HTTPS=off`: turns off the HTTPS inside the container (for example when you already have your own reverse proxy).

</details>

<details>
<summary><b>Advanced: building the image yourself</b></summary>

```sh
docker build -t vrime:slim .   # slim
docker build --build-arg ASR_MODEL_URL=https://your-host.example.com/asr -t vrime:full .   # full: downloads the speech model at build time (no trailing slash)
```

[Dockerfile.full](../Dockerfile.full) compiles the whole WASM engine from scratch, which is very slow; you only need it
if you modify the RIME engine.

</details>

## Method 2: Download the prebuilt files

The [Releases](https://github.com/zhou9110/vrime/releases) page provides `vrime-dist.zip`; unzipped, it is a set of
static files you can deploy as they are. Note that it is not updated automatically for every version and may be older
than vrime.org; build from source if you need the latest.

## Method 3: Build from source

The repository already contains the prebuilt WASM and the input schemas, so you only need Node.js and pnpm, not a C++
toolchain.

```sh
git clone https://github.com/zhou9110/vrime.git   # do not use --recurse-submodules
cd vrime
npm i -g pnpm
pnpm i
pnpm run build-app   # the output is in dist/, deploy it to a static server
```

`pnpm run preview` previews it locally (<http://localhost:4173>).
`pnpm run build` is the maintainers' full release pipeline; for self-hosting, `build-app` is enough.

## Method 4: Single-file executable (on your own computer)

One file is the complete site (including the speech recognition model): when run, it starts a server on this computer
and opens the browser, and other devices on the same network (phones, headsets) can reach it too.
There is no prebuilt download yet, so you build it yourself (you need Node.js, pnpm and [Go](https://go.dev/dl/) 1.22+):

```sh
# The speech model is not in the repository: download it into public/ first (once; no trailing slash)
VOICE_RECOGNITION_CDN=https://your-host.example.com/asr pnpm run speech-model

pnpm run exe             # build for this system, output in release/
pnpm run exe -- --all    # build for macOS / Windows / Linux
```

It also builds without the model, just without voice input. Each program is about 290MB.

After starting, the command line shows this computer's address, the LAN address and a QR code: on another device, type
the LAN address (for example `192.168.1.23:788`) or scan the code.

* Default ports are 788 (HTTP) and 789 (HTTPS), falling back to 8080 and 8443 if unavailable. Other devices opening the HTTP address are redirected to HTTPS.
* The first time another device opens it, the browser warns that the certificate is not trusted (the program generates it itself); click "Advanced → Proceed anyway" to use the site.
  On a Meta Quest opened this way, typing and copy/paste are verified to work; voice input has not been tested.
* The program is not signed: copies downloaded from the internet are blocked by macOS Gatekeeper / Windows SmartScreen until you allow them; a copy you built yourself is not.
* The first time it runs, the system firewall may ask whether to allow incoming connections; allow it.

<details>
<summary><b>Advanced: options and certificates</b></summary>

* Command-line options: `-port` / `-https-port` set the ports, `-no-https` turns off HTTPS, `-local` only allows this
  computer, `-no-open` does not open the browser, `-no-qr` does not print the QR code.
* On Linux, 788 / 789 need privileges, otherwise it falls back to 8080 / 8443; you can run `sudo setcap 'cap_net_bind_service=+ep' ./vrime-linux-x64` (this command has not been tested on Linux).
* To make a device fully trust it (so the app can be installed and used offline): on the device open `http://<computer address>:788/vrime-ca.crt` and install and trust the root certificate.
  It can only issue certificates for private-network addresses, `localhost` and `*.local`. A Meta Quest cannot install certificates, so clicking through is the only option there.
* Browsers keep settings and the user dictionary per address (including the port); a different port counts as a different website.

</details>

## Deploying to a hosting platform

Netlify, Vercel, Cloudflare Pages, GitHub Pages and similar platforms all work, with these settings:

| Setting | Value |
| --- | --- |
| Node.js version | 20 or later |
| Install command | `npm i -g pnpm && pnpm i` |
| Build command | `pnpm run build-app` |
| Output directory | `dist` |

## Server requirements

* **HTTPS is required** (except on `localhost`): PWA installation, the service worker and the microphone all need a secure context.
* The MIME type of `.wasm` files must be `application/wasm`; mainstream servers already do this.
* Enabling gzip / brotli compression is recommended: the engine and schema files are large, and compression noticeably speeds up the first load.
* No history fallback is needed; it can be deployed under a sub-path, for example `https://example.com/vrime/` (open it with the trailing `/`).

## Voice input (optional)

Voice input uses the WebAssembly model of [Sherpa-ONNX](https://github.com/k2-fsa/sherpa-onnx).
These two files (about 210MB in total) are **not in the repository**: `sherpa-onnx-wasm-main-asr.wasm` and
`sherpa-onnx-wasm-main-asr.data`. The Docker full image includes them; with the other methods, without them only voice
input stops working and the rest is not affected. To enable it:

1. Put the two files in `public/` (or in the root of `dist/` after the build), so they are served from the same origin as the site;
2. Or host them at another address (object storage or a CDN, which must allow CORS) and pass an address **ending in `/`** at build time:

   ```sh
   VOICE_RECOGNITION_CDN=https://your-host.example.com/asr/ pnpm run build-app
   ```

`pnpm run speech-model` downloads them into `public/` from an address that already hosts them (here
`VOICE_RECOGNITION_CDN` has **no** trailing `/`).

> **Known issue**: writing the roughly 200MB `.data` file to the browser cache fails (`AbortError`), so the model may be
> downloaded again every time you open the voice panel; mind the traffic on a slow network.

## Advanced

* To modify the input schemas or recompile the WASM, see [customize.md](./customize.md) and the [README](../README.md).
* `LIBRESERVICE_CDN`, `RIME_CDN`: move the engine and fonts to a CDN; normally not needed for self-hosting.
* License: AGPL-3.0-or-later. If you modify it and offer it as a service to others, you must publish your modified source code; see [LICENSE](../LICENSE).
