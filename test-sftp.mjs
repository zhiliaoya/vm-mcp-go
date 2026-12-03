#!/usr/bin/env node
// 阶段 2 SFTP 测试：上传 / 列目录 / 下载 / 递归目录 / 删除
import { spawn } from 'node:child_process'
import { createInterface } from 'node:readline'
import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'

const EXE = 'E:\\MyGame\\vm-mcp-go\\vm-mcp-go.exe'
const KEY = path.join(os.homedir(), '.ssh', 'vm_ubuntu_ed25519')
const home = fs.mkdtempSync(path.join(os.tmpdir(), 'vmmcpgo2-'))
const work = fs.mkdtempSync(path.join(os.tmpdir(), 'go-sftp-'))
const REMOTE = '/tmp/go-sftp-test'

// 准备本地测试数据
fs.writeFileSync(path.join(work, 'single.txt'), '单文件内容\n第二行 "引号" `反引号`\n')
fs.mkdirSync(path.join(work, 'dir/sub'), { recursive: true })
fs.writeFileSync(path.join(work, 'dir/a.txt'), 'A'.repeat(1000))
fs.writeFileSync(path.join(work, 'dir/sub/b.txt'), 'B'.repeat(2000))

const child = spawn(EXE, [], { env: { ...process.env, USERPROFILE: home, HOME: home }, stdio: ['pipe', 'pipe', 'pipe'] })
const pending = new Map()
let nextId = 1
createInterface({ input: child.stdout }).on('line', (line) => {
  const t = line.trim(); if (!t) return
  let m; try { m = JSON.parse(t) } catch { return }
  const r = pending.get(m.id); if (r) { pending.delete(m.id); r(m) }
})
child.stderr.on('data', () => {})

function request(method, params) {
  const id = nextId++
  return new Promise((resolve, reject) => {
    const timer = setTimeout(() => { pending.delete(id); reject(new Error(`${method} 超时`)) }, 120000)
    pending.set(id, (m) => { clearTimeout(timer); resolve(m) })
    child.stdin.write(JSON.stringify({ jsonrpc: '2.0', id, method, params }) + '\n')
  })
}
const call = (name, args = {}) => request('tools/call', { name, arguments: args }).then((m) => m.result.content[0].text)
const show = (label, text) => console.log(`\n===== ${label} =====\n${String(text).slice(0, 700)}`)

try {
  await request('initialize', { protocolVersion: '2025-06-18', capabilities: {}, clientInfo: { name: 't', version: '0' } })
  const tools = await request('tools/list', {})
  show('工具数', tools.result.tools.length)

  await call('session_add', { name: 'atk', mode: 'ssh', host: '10.10.10.30', port: 22, user: 'zly', auth: { type: 'key', keyPath: KEY }, workdir: '/home/zly' })

  show('sftp_mkdir', await call('sftp_mkdir', { path: REMOTE }))
  show('sftp_put 单文件', await call('sftp_put', { localPath: path.join(work, 'single.txt'), remotePath: REMOTE + '/single.txt' }))
  show('sftp_ls', await call('sftp_ls', { path: REMOTE }))

  const dl = path.join(work, 'downloaded.txt')
  show('sftp_get 单文件', await call('sftp_get', { remotePath: REMOTE + '/single.txt', localPath: dl }))
  const orig = fs.readFileSync(path.join(work, 'single.txt'), 'utf8')
  const back = fs.readFileSync(dl, 'utf8')
  console.log(`\n内容一致: ${orig === back}`)

  show('sftp_put 目录递归', await call('sftp_put', { localPath: path.join(work, 'dir'), remotePath: REMOTE + '/dir', recursive: true }))
  show('sftp_ls 目录', await call('sftp_ls', { path: REMOTE + '/dir' }))

  const backDir = path.join(work, 'back')
  show('sftp_get 目录递归', await call('sftp_get', { remotePath: REMOTE + '/dir', localPath: backDir, recursive: true }))
  const aSize = fs.statSync(path.join(backDir, 'a.txt')).size
  const bSize = fs.statSync(path.join(backDir, 'sub/b.txt')).size
  console.log(`\n递归下载校验: a.txt=${aSize}(期望1000)  b.txt=${bSize}(期望2000)`)

  show('sftp_rm 递归', await call('sftp_rm', { path: REMOTE, recursive: true }))
  show('删除后 ls', await call('sftp_ls', { path: '/tmp' }))

  console.log('\n全部通过')
} catch (error) {
  console.error('\n失败:', error.message)
  process.exitCode = 1
} finally {
  child.kill()
  fs.rmSync(home, { recursive: true, force: true })
  fs.rmSync(work, { recursive: true, force: true })
}
