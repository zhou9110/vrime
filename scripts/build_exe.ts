import { spawnSync } from 'child_process'
import { readFileSync, mkdirSync, existsSync } from 'fs'
import { platform, arch } from 'os'
import { exit } from 'process'

// Builds the single-file desktop launcher (desktop/main.go) that embeds dist/.
//
//   pnpm run exe                       build for this machine
//   pnpm run exe -- --all              build for every supported platform
//   pnpm run exe -- --target linux/arm64
//   pnpm run exe -- --skip-build       reuse the existing dist/

interface Target {
  goos: string
  goarch: string
  name: string
}

const targets: Target[] = [
  { goos: 'darwin', goarch: 'arm64', name: 'vrime-macos-arm64' },
  { goos: 'darwin', goarch: 'amd64', name: 'vrime-macos-x64' },
  { goos: 'windows', goarch: 'amd64', name: 'vrime-windows-x64.exe' },
  { goos: 'linux', goarch: 'amd64', name: 'vrime-linux-x64' },
  { goos: 'linux', goarch: 'arm64', name: 'vrime-linux-arm64' }
]

const asrFiles = ['sherpa-onnx-wasm-main-asr.wasm', 'sherpa-onnx-wasm-main-asr.data']

const args = process.argv.slice(2)
const skipBuild = args.includes('--skip-build')
const targetIndex = args.indexOf('--target')
const requested = targetIndex >= 0 ? args[targetIndex + 1] : undefined

function hostTarget (): Target {
  const goos = { darwin: 'darwin', win32: 'windows', linux: 'linux' }[platform() as string]
  const goarch = { arm64: 'arm64', x64: 'amd64' }[arch() as string]
  const found = targets.find(t => t.goos === goos && t.goarch === goarch)
  if (!found) {
    console.error(`Unsupported host ${platform()}/${arch()}, use --target.`)
    exit(1)
  }
  return found
}

let selected: Target[]
if (args.includes('--all')) {
  selected = targets
} else if (requested) {
  const [goos, goarch] = requested.split('/')
  const found = targets.find(t => t.goos === goos && t.goarch === goarch)
  if (!found) {
    console.error(`Unknown target ${requested}. Supported: ${targets.map(t => `${t.goos}/${t.goarch}`).join(', ')}`)
    exit(1)
  }
  selected = [found]
} else {
  selected = [hostTarget()]
}

function run (command: string, commandArgs: string[], cwd: string, env: NodeJS.ProcessEnv = {}) {
  console.log(`$ ${command} ${commandArgs.join(' ')}`)
  const result = spawnSync(command, commandArgs, {
    cwd,
    stdio: 'inherit',
    // pnpm is a .cmd shim on Windows; go.exe must not go through a shell (argument quoting)
    shell: platform() === 'win32' && command === 'pnpm',
    env: { ...process.env, ...env }
  })
  if (result.status !== 0) {
    console.error(`Command failed: ${command}`)
    exit(1)
  }
}

const { version } = JSON.parse(readFileSync('package.json', 'utf-8'))

// The speech models (~210MB) are embedded so voice input works offline.
// They come from `pnpm run speech-model`, which needs VOICE_RECOGNITION_CDN
// (host without trailing slash). They must be in public/ before the web build.
if (!skipBuild && !asrFiles.every(f => existsSync(`public/${f}`))) {
  if (process.env.VOICE_RECOGNITION_CDN) {
    run('pnpm', ['run', 'speech-model'], '.')
  } else {
    console.warn('\nWARNING: speech models not found in public/ and VOICE_RECOGNITION_CDN is not set.')
    console.warn('Voice input will not work in this build. Run `pnpm run speech-model` first.\n')
  }
}
if (!skipBuild) {
  // Build without the CDN variable: the web app must load the models from its
  // own origin (the embedded copies), not from the CDN.
  run('pnpm', ['run', 'build-app'], '.', { VOICE_RECOGNITION_CDN: '' })
}
if (!existsSync('dist/index.html')) {
  console.error('dist/ not found, run without --skip-build first.')
  exit(1)
}
if (!asrFiles.every(f => existsSync(`dist/${f}`))) {
  console.warn('\nWARNING: speech models are not in dist/, voice input will not work in this build.\n')
}

mkdirSync('release', { recursive: true })
run('go', ['run', './tools/pack', '../dist', 'assets.zip'], 'desktop')
for (const { goos, goarch, name } of selected) {
  run('go', [
    'build', '-trimpath',
    '-ldflags', `-s -w -X main.version=${version}`,
    '-o', `../release/${name}`, '.'
  ], 'desktop', { GOOS: goos, GOARCH: goarch, CGO_ENABLED: '0' })
}
console.log(`Done. Binaries are in release/ (${selected.map(t => t.name).join(', ')})`)
