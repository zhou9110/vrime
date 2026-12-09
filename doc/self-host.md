# 自行部署 Self-hosting

[English](./self-host.en.md)

VRIME 是一个**纯静态**网站：所有计算（包括 RIME 输入法引擎）都通过 WebAssembly 在浏览器里完成，
不需要后端服务，也不需要数据库。你只需要把构建产物放到任意静态文件服务器上即可。

## 方式一：Docker（推荐）

推荐用 Docker：不需要安装 Node.js、pnpm 等任何开发环境，镜像里已经包含了完整的网站（nginx 托管，支持 amd64 / arm64），
有版本号，升级也只是换一个镜像。只需要先[安装 Docker](https://docs.docker.com/get-docker/)。

```sh
docker run -d --name vrime --restart unless-stopped -p 8000:80 ghcr.io/zhou9110/vrime:latest
```

然后访问 <http://localhost:8000>。`-p 8000:80` 里的 `8000` 是电脑上的端口，可以换成别的；
`--restart unless-stopped` 让它在电脑重启后自动运行。

镜像有两个版本：

| 标签 | 内容 | 大小（估算） |
| --- | --- | --- |
| `latest`、`2.4.0` | **完整版**：内置语音识别模型，语音输入开箱即用、可离线 | 拉取约 270MB，解压后约 410MB |
| `latest-slim`、`2.4.0-slim` | **精简版**：不含语音模型，语音输入不可用，其余功能相同 | 拉取约 95MB，解压后约 210MB |

大多数人用完整版即可；只想打字、想省空间或流量时用精简版。也可以指定具体版本号，例如 `ghcr.io/zhou9110/vrime:2.4.0`。

**升级**：拉取新镜像，再重新创建容器即可，只要访问地址和端口不变，浏览器里保存的设置和用户词库就不受影响（它们存在浏览器里，不在容器里；换了端口会被当成另一个网站）：

```sh
docker pull ghcr.io/zhou9110/vrime:latest
docker rm -f vrime
docker run -d --name vrime --restart unless-stopped -p 8000:80 ghcr.io/zhou9110/vrime:latest
```

### HTTPS（自签名证书）

镜像同时提供 HTTP（80）和 HTTPS（443）。HTTPS 使用容器启动时自动生成的自签名证书。
在运行 Docker 的这台电脑上用 `localhost` 访问，所有功能（包括语音输入）都可用，不需要 HTTPS；
但手机、头显等**其他设备**通过局域网地址访问时，浏览器要求 HTTPS 才允许使用麦克风、安装应用和离线缓存。

```sh
docker run -d --name vrime --restart unless-stopped \
  -p 8000:80 -p 8443:443 \
  -v vrime-certs:/etc/vrime/certs \
  ghcr.io/zhou9110/vrime:latest
```

* `-p 8443:443`：HTTPS 端口，电脑上的端口可以换成别的。
* `-v vrime-certs:/etc/vrime/certs`：把证书保存在卷里。不加的话，每次重新创建容器都会生成新证书，浏览器里的“继续访问”需要重新确认一次。
* `-e VRIME_HTTPS=off`：不需要 HTTPS 时关闭它。

其他设备访问 `https://<电脑地址>:8443` 时，浏览器会提示证书不受信任：证书是自签名的，而且容器无法知道宿主机的局域网地址，
所以证书里只有 `localhost`。点击“高级 → 仍然访问”即可使用。在 Meta Quest 上这样访问时，打字和复制粘贴已验证可用
（验证用的是单文件程序的证书，这个镜像的证书没有在头显上实测），语音输入尚未实测。
这样访问时无法安装应用和离线使用，因为浏览器要求证书受信任才允许注册 Service Worker。

> 想让其他设备完全受信任（可以安装应用、离线使用）：在容器前放置 Caddy、Traefik 或云厂商的负载均衡器，由它提供受信任的证书，
> 并用 `-e VRIME_HTTPS=off` 关闭这里的 HTTPS。

证书有效期约 2 年，剩余不足 30 天时，容器启动时会自动更换；私钥只保存在卷里，不会被网页提供下载。

### 自己构建镜像

```sh
# 精简版（默认）
docker build -t vrime:slim .

# 完整版：构建时从指定地址下载语音模型（地址不带结尾的 /）
docker build --build-arg ASR_MODEL_URL=https://your-host.example.com/asr -t vrime:full .

docker run -d --name vrime -p 8000:80 vrime:full
```

仓库根目录的 [Dockerfile](../Dockerfile) 使用仓库内预编译的 WASM，只需约一分钟（完整版需要另外下载模型）。
[Dockerfile.full](../Dockerfile.full) 则会从零开始编译整个 WASM 引擎，耗时很长、占用资源较多，
只有在你需要修改 RIME 引擎时才有必要使用。

> 维护者：CI 构建完整版时需要在仓库的 Actions 变量中设置 `VOICE_RECOGNITION_CDN`（模型所在地址，不带结尾的 `/`），
> 否则完整版镜像会构建失败。

## 方式二：下载预构建文件

在 [Releases](https://github.com/zhou9110/vrime/releases) 页面的 `latest` 版本中提供了 `vrime-dist.zip`，
解压后即是可直接部署的静态文件。

> **注意**：该压缩包不会随每个版本自动更新（上一次更新时间请以 Releases 页面为准），可能比 vrime.org 上的版本旧。
> 如果需要最新版本，请使用方式三从源码构建。

## 方式三：从源码构建

仓库已经包含预编译好的 `rime.wasm` / `rime.js` / `rime.data` / `worker.js` 以及各输入方案，
所以**不需要** emsdk、cmake、boost 等 C++ 工具链，只需要 Node.js 和 pnpm。

```sh
# 1. 克隆仓库（不要使用 --recurse-submodules）
git clone https://github.com/zhou9110/vrime.git
cd vrime

# 2. 安装依赖
npm i -g pnpm
pnpm i

# 3. 构建
pnpm run build-app
```

构建完成后，产物位于 `dist/` 目录，把整个目录部署到静态服务器即可。

本地预览构建结果：

```sh
pnpm run preview
```

然后访问 <http://localhost:4173>。

> **提示**：构建时会把当前 git commit 写入页面作为版本信息。如果不在 git 仓库内构建（例如下载了源码压缩包），
> 版本信息会显示为 `unknown`，也可以通过环境变量 `COMMIT_SHA` 手动指定。

> **关于 `pnpm run build`**：这是维护者发布时使用的完整流程（含类型检查、清理输入方案、重新编译 worker）。
> 自行部署使用 `pnpm run build-app` 即可。

## 部署到托管平台

Netlify、Vercel、Cloudflare Pages、GitHub Pages 等平台都可以使用，配置如下：

| 配置项 | 值 |
| --- | --- |
| Node.js 版本 | 20 或更高 |
| 安装命令 | `npm i -g pnpm && pnpm i` |
| 构建命令 | `pnpm run build-app` |
| 输出目录 | `dist` |

## 服务器要求

* **必须使用 HTTPS**：PWA 安装、Service Worker 和麦克风（语音输入）都要求安全上下文。`localhost` 例外，方便本地调试。
* **`.wasm` 文件的 MIME 类型**应为 `application/wasm`。主流服务器和托管平台默认已经配置；
  如果自行配置 Apache 等服务器，请检查这一项。
* **建议开启 gzip / brotli 压缩**。`rime.wasm`、`rime.data` 和各输入方案文件体积较大，压缩能明显加快首次加载。
  首次加载完成后会被缓存，之后可以离线使用。
* **无需配置 history 回退**：应用只有一个页面，不依赖服务器端路由。
* **可以部署在子路径**，例如 `https://example.com/vrime/`（访问时请带结尾的 `/`）。

## 语音输入（可选）

语音输入使用 [Sherpa-ONNX](https://github.com/k2-fsa/sherpa-onnx) 的 WebAssembly 模型。
这两个体积较大（合计约 210MB）的模型文件**不在仓库中**：

* `sherpa-onnx-wasm-main-asr.wasm`
* `sherpa-onnx-wasm-main-asr.data`

**Docker 完整版**镜像已经内置了它们，不需要做任何事。
其他部署方式如果没有这两个文件，只有语音输入按钮不可用（下载时会提示出错），其余输入功能不受影响。
需要启用语音输入时，有两种做法：

1. 把这两个文件放进 `public/` 目录（或构建后放到 `dist/` 根目录），与网站同源部署；
2. 把它们放在另一个地址（例如对象存储 / CDN），构建时通过环境变量指定**以 `/` 结尾**的地址：

   ```sh
   VOICE_RECOGNITION_CDN=https://your-host.example.com/asr/ pnpm run build-app
   ```

   该地址需要允许跨域访问（CORS）。

如果你已经有一个托管这两个文件的地址，可以用 `pnpm run speech-model` 把它们下载到 `public/`
（此脚本读取的 `VOICE_RECOGNITION_CDN` **不带**结尾的 `/`）。

> **缓存的已知问题**：应用会尝试把模型缓存到浏览器的 IndexedDB 里，但在我们的测试中，
> 约 200MB 的 `sherpa-onnx-wasm-main-asr.data` 写入缓存时出现了 `AbortError`（仅小文件 `.wasm` 缓存成功），
> 也就是说每次打开语音面板都可能重新下载约 200MB。使用本机或局域网内置的模型时，这通常不是问题；
> 如果通过较慢的网络访问，请留意流量。

## 更新部署

Docker：拉取新镜像并重新创建容器（见方式一）。其他方式：重新拉取代码并构建、覆盖 `dist/` 即可。应用是 PWA 并启用了自动更新，
用户再次打开页面后会在后台拉取新版本，并在下次加载时生效。

## 进阶

* 修改或新增输入方案、重新编译 WASM：参见 [customize.md](./customize.md) 与 [README](../README.md) 中的开发流程。
* 把大文件（引擎、字体）放到 CDN：构建时设置 `LIBRESERVICE_CDN`（以及 `RIME_CDN`）环境变量。
  一般自行部署**不需要**设置，默认所有资源都随站点一起部署。
* 许可证：本项目基于 AGPL-3.0-or-later 发布。如果你修改后对外提供服务，需要按许可证要求公开修改后的源码，
  详见 [LICENSE](../LICENSE)。
