# 自行部署 (Self-hosting)

[English](./self-host.en.md)

VRIME 是一个**纯静态**网站：所有计算（包括 RIME 输入法引擎）都通过 WebAssembly 在浏览器里完成，
不需要后端服务，也不需要数据库。你只需要把构建产物放到任意静态文件服务器上即可。

## 方式一：Docker（推荐）

不需要安装 Node.js、pnpm 等开发环境，镜像里已经包含完整的网站（nginx 托管，支持 amd64 / arm64）。

TL;DR:

1. 先[安装 Docker](https://docs.docker.com/get-docker/)。
2. 在命令行执行：

   ```sh
   docker run -d --name vrime --restart unless-stopped \
     -p 8000:80 -p 8443:443 \
     -v vrime-certs:/etc/vrime/certs \
     ghcr.io/zhou9110/vrime:latest
   ```

3. 访问 <http://localhost:8000>。

* `-p 8000:80 -p 8443:443`：HTTP 和 HTTPS 端口，左边是电脑上的端口，可以换成别的。
* `-v vrime-certs:...`：保存 HTTPS 证书，重建容器后不变。
* `--restart unless-stopped`：电脑重启后自动运行。

镜像有两个版本：

| 标签 | 内容 | 拉取大小 |
| --- | --- | --- |
| `latest`、`2.4.0` | **完整版**：内置语音识别模型，语音输入开箱即用、可离线 | 约 270MB |
| `latest-slim`、`2.4.0-slim` | **精简版**：不含语音模型，语音输入不可用，其余功能相同 | 约 95MB |

**升级**：`docker pull` 新镜像，`docker rm -f vrime` 后重新执行上面的 `docker run`。
只要访问地址和端口不变，浏览器里的设置和用户词库就不受影响。

<details>
<summary><b>进阶：HTTPS（其他设备通过局域网访问时）</b></summary>

镜像同时提供 HTTP（80）和 HTTPS（443，自签名证书）。在这台电脑上用 `localhost` 访问不需要 HTTPS；
手机、头显等**其他设备**通过局域网访问时，浏览器要求 HTTPS 才允许使用麦克风、安装应用和离线缓存。

其他设备访问 `https://<电脑地址>:8443`，浏览器会提示证书不受信任（自签名，证书里只有 `localhost`），
点击“高级 → 仍然访问”即可使用，但无法安装应用和离线使用。

* 想让其他设备完全受信任：在前面放 Caddy、Traefik 等，由它提供受信任的证书；或者改用方式四的单文件程序（安装一次它的根证书即可）。
* `-e VRIME_HTTPS=off`：关闭容器里的 HTTPS（例如已经有自己的反向代理时）。

</details>

<details>
<summary><b>进阶：自己构建镜像</b></summary>

```sh
docker build -t vrime:slim .   # 精简版
docker build --build-arg ASR_MODEL_URL=https://your-host.example.com/asr -t vrime:full .   # 完整版：构建时下载语音模型（地址不带结尾的 /）
```

[Dockerfile.full](../Dockerfile.full) 会从零编译整个 WASM 引擎，非常慢，只有修改 RIME 引擎时才需要。

</details>

## 方式二：下载预构建文件

[Releases](https://github.com/zhou9110/vrime/releases) 页面提供 `vrime-dist.zip`，解压后即是可直接部署的静态文件。
注意：它不会随每个版本自动更新，可能比 vrime.org 上的旧；需要最新版请从源码构建。

## 方式三：从源码构建

仓库已经包含预编译的 WASM 和输入方案，只需要 Node.js 和 pnpm，不需要 C++ 工具链。

```sh
git clone https://github.com/zhou9110/vrime.git   # 不要使用 --recurse-submodules
cd vrime
npm i -g pnpm
pnpm i
pnpm run build-app   # 产物在 dist/，部署到静态服务器即可
```

`pnpm run preview` 可以在本地预览（<http://localhost:4173>）。
`pnpm run build` 是维护者的完整发布流程，自行部署用 `build-app` 即可。

## 方式四：单文件可执行程序（在自己电脑上使用）

一个文件就是完整的网站（含语音识别模型）：运行后在本机启动服务并打开浏览器，同一局域网里的其他设备（手机、头显）也能访问。
目前没有预编译的下载，需要自己构建（需要 Node.js、pnpm 和 [Go](https://go.dev/dl/) 1.22+）：

```sh
# 语音模型不在仓库里，先下载到 public/（只需一次，地址不带结尾的 /）
VOICE_RECOGNITION_CDN=https://your-host.example.com/asr pnpm run speech-model

pnpm run exe             # 构建当前系统的版本，输出到 release/
pnpm run exe -- --all    # 构建 macOS / Windows / Linux 的全部版本
```

没有模型时也能构建，只是没有语音输入。每个程序约 290MB。

运行后命令行会显示本机地址、局域网地址和二维码：其他设备输入局域网地址（例如 `192.168.1.23:788`）或扫码即可。

* 默认端口 788（HTTP）和 789（HTTPS），不可用时退回 8080 和 8443。其他设备访问 HTTP 地址时会自动跳转到 HTTPS。
* 其他设备首次访问会提示证书不受信任（证书由程序自己生成），点击“高级 → 仍然访问”即可使用。
  在 Meta Quest 上这样访问时，打字和复制粘贴已验证可用，语音输入尚未实测。
* 程序没有签名：从网上下载的副本会被 macOS Gatekeeper / Windows SmartScreen 拦截，需要手动放行；自己构建的没有这个问题。
* 第一次运行时，系统防火墙可能询问是否允许接收连接，需要允许。

<details>
<summary><b>进阶：选项与证书</b></summary>

* 命令行选项：`-port` / `-https-port` 指定端口，`-no-https` 关闭 HTTPS，`-local` 只允许本机访问，
  `-no-open` 不自动打开浏览器，`-no-qr` 不显示二维码。
* Linux 上 788 / 789 需要权限，否则会退回 8080 / 8443；可以执行 `sudo setcap 'cap_net_bind_service=+ep' ./vrime-linux-x64`（这条命令没有在 Linux 上实测）。
* 想让设备完全信任（可以安装应用、离线使用）：在设备上打开 `http://<电脑地址>:788/vrime-ca.crt` 安装并信任根证书。
  根证书只能为内网地址、`localhost` 和 `*.local` 签发。Meta Quest 无法安装证书，只能点击放行。
* 浏览器按地址（包括端口）分别保存设置和用户词库，换了端口会被当成另一个网站。

</details>

## 部署到托管平台

Netlify、Vercel、Cloudflare Pages、GitHub Pages 等平台都可以使用，配置如下：

| 配置项 | 值 |
| --- | --- |
| Node.js 版本 | 20 或更高 |
| 安装命令 | `npm i -g pnpm && pnpm i` |
| 构建命令 | `pnpm run build-app` |
| 输出目录 | `dist` |

## 服务器要求

* **需要 HTTPS**（`localhost` 除外）：PWA 安装、Service Worker 和麦克风都要求安全上下文。
* `.wasm` 文件的 MIME 类型应为 `application/wasm`，主流服务器默认已经配置。
* 建议开启 gzip / brotli 压缩：引擎和输入方案文件较大，压缩能明显加快首次加载。
* 无需配置 history 回退；可以部署在子路径，例如 `https://example.com/vrime/`（访问时带结尾的 `/`）。

## 语音输入（可选）

语音输入使用 [Sherpa-ONNX](https://github.com/k2-fsa/sherpa-onnx) 的 WebAssembly 模型。
这两个文件（合计约 210MB）**不在仓库中**：`sherpa-onnx-wasm-main-asr.wasm` 和 `sherpa-onnx-wasm-main-asr.data`。
Docker 完整版已内置；其他方式没有它们时，只有语音输入不可用，其余功能不受影响。需要时：

1. 把两个文件放进 `public/`（或构建后放到 `dist/` 根目录），与网站同源部署；
2. 或放在其他地址（对象存储 / CDN，需允许 CORS），构建时指定**以 `/` 结尾**的地址：

   ```sh
   VOICE_RECOGNITION_CDN=https://your-host.example.com/asr/ pnpm run build-app
   ```

`pnpm run speech-model` 可以从已有的地址把它们下载到 `public/`（此时 `VOICE_RECOGNITION_CDN` **不带**结尾的 `/`）。

> **已知问题**：约 200MB 的 `.data` 文件写入浏览器缓存会失败（`AbortError`），每次打开语音面板可能都要重新下载，
> 通过较慢的网络访问时请留意流量。

## 进阶

* 修改输入方案、重新编译 WASM：参见 [customize.md](./customize.md) 和 [README](../README.md)。
* `LIBRESERVICE_CDN`、`RIME_CDN`：把引擎、字体放到 CDN，自行部署一般不需要。
* 许可证：AGPL-3.0-or-later。修改后对外提供服务需要公开修改后的源码，详见 [LICENSE](../LICENSE)。
