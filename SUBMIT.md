# 提交到官方 MCP 生态

两条路，规则不同，建议都做。

| 路径 | 是什么 | 你能做什么 |
|---|---|---|
| **官方 MCP Registry** | `registry.modelcontextprotocol.io`，公开的服务器元数据索引 | ✅ 自己就能发布 |
| **modelcontextprotocol/servers** | 官方参考服务器仓库 | ⚠️ 只接受维护者 PR，外部只能**提 issue** |

---

## 一、发布到官方 MCP Registry

### 0. 前置条件

- GitHub 账号（命名空间会是 `io.github.<你的用户名>`）
- Docker（本地构建镜像用）
- `mcp-publisher` CLI（发布工具）

### 1. 把占位符全部替换成你的信息

```bash
# 用你的 GitHub 用户名替换（三处文件）
grep -rl "zhiliaoya" . | xargs sed -i 's/zhiliaoya/你的用户名/g'
grep -rl "zhiliaoya" . | xargs sed -i 's/zhiliaoya/你的名字/g'
```

涉及文件：`server.json`、`Dockerfile`、`LICENSE`、`README.md`、`.github/workflows/release.yml`

### 2. 建仓库并推送

```bash
git init
git add .
git commit -m "feat: vm-mcp-go 1.3.0 —— 零依赖 SSH/SFTP/端口转发 MCP 服务器"
git branch -M main
git remote add origin https://github.com/你的用户名/vm-mcp-go.git
git push -u origin main
```

### 3. 构建并推送容器镜像

注册表要求**先有包**，再提交元数据。

```bash
# 登录 GHCR（需要 GitHub PAT，权限勾 write:packages）
echo $GITHUB_TOKEN | docker login ghcr.io -u 你的用户名 --password-stdin

# 构建并推送
docker build -t ghcr.io/你的用户名/vm-mcp-go:1.3.0 .
docker push ghcr.io/你的用户名/vm-mcp-go:1.3.0
```

> 镜像仓库要在 GitHub 里设为 **Public**，否则注册表验证不到。
> `Dockerfile` 里的 `io.modelcontextprotocol.server.name` 标签必须和 `server.json` 的 `name` **完全一致**，这是归属验证的唯一依据。

### 4. 安装 mcp-publisher

```bash
# Linux / macOS
curl -fsSL https://github.com/modelcontextprotocol/registry/releases/latest/download/mcp-publisher_linux_amd64.tar.gz \
  | tar xz mcp-publisher
sudo mv mcp-publisher /usr/local/bin/

# Windows：资产是 .tar.gz 不是 .zip
gh release download --repo modelcontextprotocol/registry \
  --pattern "mcp-publisher_windows_amd64.tar.gz" --output mcp-publisher.tar.gz
tar -xzf mcp-publisher.tar.gz
```

> 也可以直接用仓库里的 GitHub Actions：打一个 `v1.3.0` 标签，CI 会自动跑完
> 构建 → 推镜像 → 发布注册表。

### 5. 登录并发布

```bash
mcp-publisher login github     # 打开浏览器走 OAuth
mcp-publisher validate         # 校验 server.json
mcp-publisher publish          # 提交
```

### 6. 验证

```bash
# 查询注册表
curl "https://registry.modelcontextprotocol.io/v0/servers?search=vm-mcp-go"
```

能查到 `io.github.你的用户名/vm-mcp-go` 就成功了。

### 常见失败原因

| 报错 | 原因 |
|---|---|
| `namespace mismatch` | `server.json` 的 name 前缀不是 `io.github.<你的用户名>` |
| `package not found` | 镜像没推成功，或仓库不是 Public |
| `annotation mismatch` | Dockerfile 里的 label 和 `server.json` 的 name 不一致 |
| `version mismatch` | 镜像 tag、`server.json` 的 version 要一致 |
| `expected length <= 100 ... body.description` | `description` 超过 100 字符，注册表 schema 限制（`long_description` 不受限） |
| `mcp-publisher` 的 Windows 资产下载 404 | 资产名是 `.tar.gz` 而非 `.zip` |
| `publish` 返回 401 `Invalid or expired Registry JWT token` | JWT 有效期很短，重新跑一次 `mcp-publisher login github` 再 publish |

---

## 二、给 modelcontextprotocol/servers 提 issue

该仓库的 `CONTRIBUTING.md` 写得很明确：**PR 只能由维护者开，外部贡献走 issue**。

### 提 issue 前先自查

- 有公开可访问的仓库
- 有 README 说明安装和使用
- 有 LICENSE
- 能通过 `mcp-publisher validate`

### issue 模板

```markdown
### Server name
vm-mcp-go

### Repository
https://github.com/你的用户名/vm-mcp-go

### Description
A zero-dependency MCP server for operating remote Linux hosts over SSH.

Unlike existing SSH-based MCP servers, it is a single static Go binary that
does not require the system OpenSSH client, so it runs identically on Windows,
Linux and macOS. Passwords are prompted at connect time and never written to
disk; host keys use TOFU verification against a known_hosts file.

### Capabilities
- Session management (multiple targets, switch or per-call selection)
- Command execution, system info, file read/write
- SFTP with recursive upload/download
- Port forwarding: local / remote / SOCKS5, encrypted or plain relay

### Registry entry
`io.github.你的用户名/vm-mcp-go` (published to the official MCP Registry)

### Why it might be useful to the community
Many MCP users work against remote Linux servers. Existing solutions either
depend on `ssh.exe`/`sshpass` (Windows-hostile) or require a runtime
(Node/Python). A static binary removes both constraints.
```

---

## 三、贡献前的一点点自查

- [ ] `go vet ./...` 无警告
- [ ] 三个测试脚本能跑通（`tests/`）
- [ ] 没有硬编码的 IP、密钥、主机名
- [ ] `config.example.json` 里没有真实凭据
- [ ] README 的示例能照着跑通
- [ ] LICENSE 里的年份和署名正确

---

## 备注

MCP Registry 目前是 **preview** 状态，官方明确说明可能发生 breaking change 或数据重置。发布后如果遇到 schema 变更，重新跑一遍 `mcp-publisher validate` 即可。
