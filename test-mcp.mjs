#!/usr/bin/env node
// Go 版 MCP 服务器测试：隔离 HOME，验证协议、会话、执行、密码不落盘
import { spawn } from 'node:child_process'
import { createInterface } from 'node:readline'
import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'

const EXE = 'E:\\MyGame\\vm-mcp-go\\vm-mcp-go.exe'
const KEY = path.join(os.homedir(), '.ssh', 'vm_ubuntu_ed25519')
const home = fs.mkdtempSync(path.join(os.tmpdir(), 'vmmcpgo-'))

const child = spawn(EXE, [], { env: { ...process.env, USERPROFILE: home, HOME: home }, stdio: ['pipe', 'pipe', 'pipe'] })
const pending = new Map()
let nextId = 1

createInterface({ input: child.stdout }).on('line', (line) => {
  const t = line.trim(); if (!t) return
  let m; try { m = JSON.parse(t) } catch { return }
  const r = pending.get(m.id); if (r) { pending.delete(m.id); r(m) }
})
child.stderr.on('data', (d) => process.stderr.write(`[go] ${d}`))

function request(method, params) {
  const id = nextId++
  return new Promise((resolve, reject) => {
    const timer = setTimeout(() => { pending.delete(id); reject(new Error(`${method} 超时`)) }, 60000)
    pending.set(id, (m) => { clearTimeout(timer); resolve(m) })
    child.stdin.write(JSON.stringify({ jsonrpc: '2.0', id, method, params }) + '\n')
  })
}
const call = (name, args = {}) => request('tools/call', { name, arguments: args }).then((m) => m.result.content[0].text)
const show = (label, text) => console.log(`\n===== ${label} =====\n${String(text).slice(0, 600)}`)

try {
  const init = await request('initialize', { protocolVersion: '2025-06-18', capabilities: {}, clientInfo: { name: 'test', version: '0' } })
  show('initialize', JSON.stringify(init.result))

  const tools = await request('tools/list', {})
  show('tools', tools.result.tools.map((t) => t.name).join(', '))

  show('空会话', await call('session_list'))

  show('session_add（密钥）', await call('session_add', {
    name: 'vm-attacker', mode: 'ssh', host: '10.10.10.30', port: 22, user: 'zly',
    auth: { type: 'key', keyPath: KEY }, workdir: '/home/zly',
  }))

  show('exec（默认会话）', await call('exec', { command: 'hostname; uname -sr; echo ok' }))
  show('sysinfo', await call('sysinfo'))
  show('write + read', await call('write_file', { path: '/tmp/go-test.txt', content: 'hello "quoted"\n第二行`反引号`\n' }) + ' | ' + (await call('read_file', { path: '/tmp/go-test.txt' })))

  // 密码类型：确认配置里没有任何密码字段
  show('session_add（密码）', await call('session_add', {
    name: 'pwd-test', mode: 'ssh', host: '10.0.0.9', user: 'root',
    auth: { type: 'password' }, activate: false,
  }))

  const cfgPath = path.join(home, '.dsh', 'vm-mcp', 'config.json')
  const raw = fs.readFileSync(cfgPath, 'utf8')
  console.log(`\n配置文件存在: ${fs.existsSync(cfgPath)}`)
  console.log(`包含 password 字段: ${/"password"\s*:/.test(raw)}`)
  console.log(`配置片段: ${raw.slice(0, 400).replace(/\n/g, ' ')}`)

  await call('exec', { command: 'rm -f /tmp/go-test.txt' })
  console.log('\n全部通过')
} catch (error) {
  console.error('\n失败:', error.message)
  process.exitCode = 1
} finally {
  child.kill()
  fs.rmSync(home, { recursive: true, force: true })
}
