#!/usr/bin/env node
// vm-mcp-go 启动器
//
// 作用：让 `npx -y github:zhiliaoya/vm-mcp-go#v1.4.1` 能直接起动服务端。
// 首次运行时从 GitHub Releases 下载对应平台的静态二进制，并用同一 Release 里的
// SHA256SUMS 校验完整性，之后走本地缓存。
//
// 服务端本身仍然是零依赖的 Go 二进制，这里只是为了分发方便加的一层壳。

'use strict'

const { spawn } = require('node:child_process')
const crypto = require('node:crypto')
const fs = require('node:fs')
const os = require('node:os')
const path = require('node:path')
const https = require('node:https')

const VERSION = '1.4.1'
const REPO = 'zhiliaoya/vm-mcp-go'
const RELEASE_BASE = `https://github.com/${REPO}/releases/download/v${VERSION}`

const PLATFORM = { win32: 'windows', linux: 'linux', darwin: 'darwin' }[process.platform]
const ARCH = { x64: 'amd64', arm64: 'arm64' }[process.arch]

function fail(message) {
  process.stderr.write(`vm-mcp-go: ${message}\n`)
  process.exit(1)
}

if (!PLATFORM) fail(`不支持的平台: ${process.platform}`)
if (!ARCH) fail(`不支持的架构: ${process.arch}`)

const isWindows = process.platform === 'win32'
const binaryName = isWindows
  ? `vm-mcp-go-${PLATFORM}-${ARCH}.exe`
  : `vm-mcp-go-${PLATFORM}-${ARCH}`

const cacheDir = path.join(os.homedir(), '.vm-mcp-go')
const cachedPath = path.join(cacheDir, `${VERSION}-${binaryName}`)

// 跟随重定向地把 URL 下载到文件
function downloadFile(target, url, redirectsLeft = 5) {
  return new Promise((resolve, reject) => {
    const request = https.get(url, (response) => {
      const { statusCode, headers } = response

      if (statusCode >= 300 && statusCode < 400 && headers.location) {
        response.resume()
        if (redirectsLeft <= 0) {
          reject(new Error('重定向次数过多'))
          return
        }
        const next = new URL(headers.location, url).toString()
        return downloadFile(target, next, redirectsLeft - 1).then(resolve, reject)
      }

      if (statusCode !== 200) {
        response.resume()
        reject(new Error(`HTTP ${statusCode}`))
        return
      }

      const tmp = `${target}.part`
      const out = fs.createWriteStream(tmp)
      response.pipe(out)
      out.on('finish', () => {
        out.close(() => {
          fs.renameSync(tmp, target)
          resolve()
        })
      })
      out.on('error', reject)
    })

    request.on('error', reject)
    request.setTimeout(120000, () => request.destroy(new Error('下载超时')))
  })
}

// 跟随重定向地把 URL 读成文本
function fetchText(url, redirectsLeft = 5) {
  return new Promise((resolve, reject) => {
    const request = https.get(url, (response) => {
      const { statusCode, headers } = response

      if (statusCode >= 300 && statusCode < 400 && headers.location) {
        response.resume()
        if (redirectsLeft <= 0) {
          reject(new Error('重定向次数过多'))
          return
        }
        const next = new URL(headers.location, url).toString()
        return fetchText(next, redirectsLeft - 1).then(resolve, reject)
      }

      if (statusCode !== 200) {
        response.resume()
        reject(new Error(`HTTP ${statusCode}`))
        return
      }

      let body = ''
      response.setEncoding('utf8')
      response.on('data', (chunk) => (body += chunk))
      response.on('end', () => resolve(body))
    })

    request.on('error', reject)
    request.setTimeout(30000, () => request.destroy(new Error('超时')))
  })
}

function sha256(file) {
  return crypto.createHash('sha256').update(fs.readFileSync(file)).digest('hex')
}

// 从同一 Release 的 SHA256SUMS 里取出该二进制的期望哈希
async function expectedHash() {
  const sums = await fetchText(`${RELEASE_BASE}/SHA256SUMS`)
  for (const line of sums.split('\n')) {
    const trimmed = line.trim()
    if (!trimmed) continue
    const [hash, name] = trimmed.split(/\s+/)
    if (name === binaryName || name === `*${binaryName}`) return hash.toLowerCase()
  }
  throw new Error(`SHA256SUMS 中没有 ${binaryName}`)
}

async function ensureBinary() {
  if (fs.existsSync(cachedPath)) return cachedPath

  fs.mkdirSync(cacheDir, { recursive: true })
  process.stderr.write(`vm-mcp-go: 首次运行，正在下载 ${binaryName} ...\n`)

  try {
    await downloadFile(cachedPath, `${RELEASE_BASE}/${binaryName}`)
  } catch (error) {
    fail(`下载二进制失败：${error.message}\n可以从 ${RELEASE_BASE}/${binaryName} 手动下载后放到 ${cachedPath}`)
  }

  let want
  try {
    want = await expectedHash()
  } catch (error) {
    fs.rmSync(cachedPath, { force: true })
    fail(`无法获取校验值：${error.message}\n请从 ${RELEASE_BASE} 手动核对该 Release 的 SHA256SUMS`)
  }

  const got = sha256(cachedPath)
  if (got !== want) {
    fs.rmSync(cachedPath, { force: true })
    fail(`校验失败：期望 ${want}，实际 ${got}\n已删除下载的文件，请重试或手动从 ${RELEASE_BASE} 下载`)
  }

  if (!isWindows) fs.chmodSync(cachedPath, 0o755)
  process.stderr.write(`vm-mcp-go: 下载完成，SHA256 校验通过\n`)
  return cachedPath
}

;(async () => {
  const binary = await ensureBinary()

  const child = spawn(binary, process.argv.slice(2), {
    stdio: 'inherit',
    windowsHide: true,
  })

  child.on('error', (error) => fail(`启动失败：${error.message}`))
  child.on('exit', (code, signal) => {
    process.exit(signal ? 1 : (code ?? 0))
  })

  for (const signal of ['SIGINT', 'SIGTERM']) {
    process.on(signal, () => child.kill(signal))
  }
})()
