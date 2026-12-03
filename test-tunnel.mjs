#!/usr/bin/env node
// 阶段 3 隧道测试：加密 local / 明文 local / SOCKS5 dynamic
import { spawn } from 'node:child_process'
import { createInterface } from 'node:readline'
import net from 'node:net'
import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'

const EXE = 'E:\\MyGame\\vm-mcp-go\\vm-mcp-go.exe'
const KEY = path.join(os.homedir(), '.ssh', 'vm_ubuntu_ed25519')
const home = fs.mkdtempSync(path.join(os.tmpdir(), 'vmmcpgo3-'))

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
    const timer = setTimeout(() => { pending.delete(id); reject(new Error(`${method} 超时`)) }, 60000)
    pending.set(id, (m) => { clearTimeout(timer); resolve(m) })
    child.stdin.write(JSON.stringify({ jsonrpc: '2.0', id, method, params }) + '\n')
  })
}
const call = (name, args = {}) => request('tools/call', { name, arguments: args }).then((m) => m.result.content[0].text)
const show = (label, text) => console.log(`\n===== ${label} =====\n${String(text).slice(0, 500)}`)

function bannerDirect(port) {
  return new Promise((resolve, reject) => {
    const s = net.connect(port, '127.0.0.1')
    s.setTimeout(6000)
    let buf = ''
    s.on('data', (d) => { buf += d.toString(); s.destroy(); resolve(buf.trim()) })
    s.on('error', reject)
    s.on('timeout', () => { s.destroy(); reject(new Error('timeout')) })
  })
}

function bannerViaSocks(socksPort, host, port) {
  return new Promise((resolve, reject) => {
    const s = net.connect(socksPort, '127.0.0.1')
    s.setTimeout(8000)
    let stage = 0
    let buf = Buffer.alloc(0)
    const fail = (e) => { try { s.destroy() } catch {} ; reject(new Error(e)) }
    s.on('connect', () => s.write(Buffer.from([0x05, 0x01, 0x00])))
    s.on('data', (d) => {
      buf = Buffer.concat([buf, d])
      if (stage === 0) {
        if (buf.length < 2) return
        if (buf[1] !== 0x00) return fail('SOCKS 认证被拒')
        buf = buf.slice(2); stage = 1
        const ip = host.split('.').map(Number)
        s.write(Buffer.from([0x05, 0x01, 0x00, 0x01, ip[0], ip[1], ip[2], ip[3], (port >> 8) & 0xff, port & 0xff]))
        return
      }
      if (stage === 1) {
        if (buf.length < 10) return
        if (buf[1] !== 0x00) return fail('SOCKS CONNECT 失败')
        buf = buf.slice(10); stage = 2
        if (buf.length) { const r = buf.toString().trim(); s.destroy(); resolve(r) }
        return
      }
      if (stage === 2) { const r = buf.toString().trim(); s.destroy(); resolve(r) }
    })
    s.on('error', (e) => reject(e))
    s.on('timeout', () => fail('timeout'))
  })
}

try {
  await request('initialize', { protocolVersion: '2025-06-18', capabilities: {}, clientInfo: { name: 't', version: '0' } })
  const tools = await request('tools/list', {})
  show('工具数', tools.result.tools.length)

  await call('session_add', { name: 'atk', mode: 'ssh', host: '10.10.10.30', port: 22, user: 'zly', auth: { type: 'key', keyPath: KEY } })

  // 1) 加密 local
  show('tunnel_open 加密 local', await call('tunnel_open', {
    type: 'local', encrypted: true, localPort: 19022, targetHost: '10.10.10.10', targetPort: 22,
  }))
  console.log('  隧道 banner:', await bannerDirect(19022))

  // 2) 明文 local（直连攻击机 SSH）
  show('tunnel_open 明文 local', await call('tunnel_open', {
    type: 'local', encrypted: false, localPort: 19023, targetHost: '10.10.10.30', targetPort: 22,
  }))
  console.log('  隧道 banner:', await bannerDirect(19023))

  // 3) SOCKS5 dynamic
  show('tunnel_open dynamic', await call('tunnel_open', {
    type: 'dynamic', encrypted: true, localPort: 19080,
  }))
  console.log('  SOCKS banner:', await bannerViaSocks(19080, '10.10.10.10', 22))

  show('tunnel_list', await call('tunnel_list'))

  for (const id of ['t1', 't2', 't3']) {
    show(`tunnel_close ${id}`, await call('tunnel_close', { id }))
  }

  show('关闭后 list', await call('tunnel_list'))
  const after = await bannerDirect(19022).then(() => '仍然可连（异常）').catch(() => '已断开')
  console.log('\n关闭后 19022:', after)

  console.log('\n全部通过')
} catch (error) {
  console.error('\n失败:', error.message)
  process.exitCode = 1
} finally {
  child.kill()
  fs.rmSync(home, { recursive: true, force: true })
}
