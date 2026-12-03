#!/usr/bin/env node
// vm-mcp-go 启动器
//
// 作用：让 `npx -y github:zhiliaoya/vm-mcp-go` 能直接起动服务端。
// 首次运行时从 GitHub Releases 下载对应平台的静态二进制，之后走本地缓存。
//
// 服务端本身仍然是零依赖的 Go 二进制，这里只是为了分发方便加的一层壳。

'use strict'

const { spawn } = require('node:child_process')
const fs = require('node:fs')
const os = require('node:os')
const path = require('node:path')
const https = require('node:https')

const VERSION = '1.4.0'
const REPO = 'zhiliaoya/vm-mcp-go'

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
const url = `https://github.com/${REPO}/releases/download/v${VERSION}/${binaryName}`

function download(target, sourceUrl = url, redirectsLeft = 5) {
  return new Promise((resolve, reject) => {
    const request = https.get(sourceUrl, (response) => {
      const { statusCode, headers } = response

      if (statusCode >= 300 && statusCode < 400 && headers.location) {
        response.resume()
        if (redirectsLeft <= 0) {
          reject(new Error('重定向次数过多'))
          return
        }
        const next = new URL(headers.location, sourceUrl).toString()
        return download(target, next, redirectsLeft - 1).then(resolve, reject)
      }

      if (statusCode !== 200) {
        response.resume()
        reject(new Error(`下载失败 HTTP ${statusCode}`))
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
    request.setTimeout(120000, () => {
      request.destroy(new Error('下载超时'))
    })
  })
}

async function ensureBinary() {
  if (fs.existsSync(cachedPath)) return cachedPath

  fs.mkdirSync(cacheDir, { recursive: true })
  process.stderr.write(`vm-mcp-go: 首次运行，正在下载 ${binaryName} ...\n`)

  try {
    // 下载地址里带 version，重定向会跳到对象存储，这里保持同一个目标文件
    await download(cachedPath)
  } catch (error) {
    fail(`下载二进制失败：${error.message}\n可以从 ${url} 手动下载后放到 ${cachedPath}`)
  }

  if (!isWindows) fs.chmodSync(cachedPath, 0o755)
  process.stderr.write('vm-mcp-go: 下载完成\n')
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
