# vm-mcp-go

一个**零运行时依赖**的 MCP stdio 服务器，把远程 Linux 暴露成一组工具。

用纯 Go 实现 SSH / SFTP / 端口转发，**不依赖系统的 `ssh.exe` / `sftp.exe` / `scp.exe`**，可以交叉编译到 Windows、Linux、macOS，单个二进制即可分发。

## 特性

- 单文件静态二进制（约 5 MB），不需要 Node、Python 或系统 OpenSSH
- 三种认证：密钥、密码、ssh-agent
- **密码不落盘**：`auth.type=password` 的会话在首次连接时弹原生密码框，只在进程内存缓存，退出即消失
- 主机密钥 TOFU：首次见到自动记录到 `known_hosts`，之后严格校验，密钥变更会拒绝连接
- 17 个工具：会话管理、命令执行、文件读写、SFTP、端口转发

## 快速开始

### 1. 下载二进制

按平台选择 `release/` 里的文件：

| 平台 | 文件 |
|---|---|
| Windows x64 | `vm-mcp-go-windows-amd64.exe` |
| Linux x64 | `vm-mcp-go-linux-amd64` |
| Linux arm64 | `vm-mcp-go-linux-arm64` |
| macOS Intel | `vm-mcp-go-darwin-amd64` |
| macOS Apple Silicon | `vm-mcp-go-darwin-arm64` |

Unix 上需要 `chmod +x`。

### 2. 注册为 MCP 连接器

在 DeepSeek Harness 里添加一个 **stdio** 类型的自定义 MCP 连接：

- `command`: 二进制的绝对路径
- `args`: 留空
- `env`: 留空

服务端名建议用 `vm`，工具会以 `mcp__vm__*` 出现。

### 3. 配置会话

首次使用时调 `session_add`，例如：

```json
{
  "name": "vm-ubuntu",
  "mode": "ssh",
  "host": "10.10.10.10",
  "port": 22,
  "user": "zly",
  "auth": { "type": "key", "keyPath": "C:\\Users\\you\\.ssh\\vm_ed25519" },
  "workdir": "/home/zly"
}
```

密码方式则写 `"auth": { "type": "password" }`——**不含密码本身**，首次连接时弹框输入。

## 配置文件

位置：`~/.dsh/vm-mcp/config.json`（Windows 为 `C:\Users\<你>\.dsh\vm-mcp\config.json`），权限 `0600`。

```json
{
  "version": 3,
  "activeSession": "vm-ubuntu",
  "sessions": {
    "vm-ubuntu": {
      "mode": "ssh",
      "host": "10.10.10.10",
      "port": 22,
      "user": "zly",
      "auth": { "type": "key", "keyPath": "C:\\Users\\you\\.ssh\\vm_ed25519" },
      "workdir": "/srv/app"
    }
  }
}
```

主机密钥记录在同目录的 `known_hosts`，格式与 OpenSSH 兼容。

## 工具

### 会话

| 工具 | 说明 |
|---|---|
| `session_list` | 列出会话，标出活动会话 |
| `session_add` | 添加或更新会话 |
| `session_use` | 切换活动会话 |
| `session_remove` | 删除会话 |

### 执行与文件

| 工具 | 说明 |
|---|---|
| `exec` | 执行 bash 脚本，返回退出码 / stdout / stderr |
| `sysinfo` | 主机名、负载、CPU、内存、磁盘、IP |
| `read_file` | 读远端文本文件（上限 1 MB） |
| `write_file` | 写远端文件（适合小文件） |
| `list_dir` | 列目录（`ls -la`） |

### SFTP

| 工具 | 说明 |
|---|---|
| `sftp_ls` | 列目录，含大小与时间 |
| `sftp_put` | 上传文件或目录（目录需 `recursive: true`） |
| `sftp_get` | 下载文件或目录（目录需 `recursive: true`） |
| `sftp_mkdir` | 创建目录（自动建父目录） |
| `sftp_rm` | 删除文件或目录 |

### 端口转发

| 工具 | 说明 |
|---|---|
| `tunnel_open` | 开启隧道：`local` / `remote` / `dynamic`(SOCKS5) |
| `tunnel_list` | 列出隧道 |
| `tunnel_close` | 关闭隧道 |

`encrypted: true`（默认）走 SSH 加密通道；`encrypted: false` 走本机明文 TCP 中继（仅支持 `local`）。

## 示例

```text
# 执行
exec { command: "cd /srv/app && docker compose ps" }

# 部署
sftp_put { localPath: "E:\\proj", remotePath: "/srv/app", recursive: true }
exec     { command: "cd /srv/app && docker compose up -d" }

# 端口映射到本机
tunnel_open { type: "local", localPort: 8080, targetHost: "127.0.0.1", targetPort: 80 }
# 然后浏览器访问 http://127.0.0.1:8080

# SOCKS5 代理
tunnel_open { type: "dynamic", localPort: 1080 }
```

多会话时可以按调用指定，不用切换活动会话：

```text
exec { session: "vm-attacker", command: "nmap -sT -Pn -p 22 10.10.10.10" }
```

## 平台差异

| 平台 | 密码框实现 |
|---|---|
| Windows | PowerShell + WinForms，owner 设为 DeepSeek Harness 主窗口（居中、置顶） |
| Linux | `zenity --password`，没有则 `kdialog` |
| macOS | `osascript` 隐藏输入框 |

密钥和 ssh-agent 认证在所有平台行为一致。

## 安全说明

- 配置文件权限 `0600`；密码从不写入磁盘
- 主机密钥 TOFU：首次自动信任并记录，之后密钥变更直接拒绝
- 明文隧道默认只监听 `127.0.0.1`，要暴露到局域网需显式传 `bindAddress: "0.0.0.0"`
- 扫描/攻击类工具不在本项目中，请只在自有环境使用

## 从源码构建

需要 Go 1.21+。

```bash
# 全部平台
./build.sh 1.3.0          # Linux / macOS
.\build.ps1 -Version 1.3.0  # Windows

# 单个平台
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 \
  go build -trimpath -ldflags "-s -w -X main.version=1.3.0" -o vm-mcp-go-linux-amd64 .
```

依赖只有两个纯 Go 包：

- `golang.org/x/crypto/ssh`（含 `knownhosts`、`agent`）
- `github.com/pkg/sftp`

## 已知限制

- `wsl` 模式未实现（仅支持 `ssh`）
- 带口令的私钥暂不支持
- 每次 `exec` 新建连接，未做连接复用（局域网下约 50ms）
- 隧道随 MCP 进程生命周期，连接器重连即断开
- `remote` 反向转发需要服务端 sshd 配置 `GatewayPorts`
