# 变更记录

## v1.4.0

明确定位为本地测试环境，并强化安全提醒。
- README 增加「定位：本地测试环境」小节
- `session_add` / `write_file` / `sftp_put` 三处重复输出「仅测试环境，请勿填写生产凭据」提醒
- 版本号 1.3.0 -> 1.4.0


## v1.3.0 — 发布版

阶段 4：打包与文档。
- 新增 build.ps1 / build.sh 跨平台构建脚本
- 新增 README.md（安装、配置、工具、示例、平台差异、安全说明）
- 新增 config.example.json
- 版本号改为 ldflags 注入：-X main.version=x.y.z
- 新增 windows/arm64 构建目标（共 6 个平台）

## v1.2.0 — 阶段 3

端口转发。
- tunnel_open / tunnel_list / tunnel_close
- local / remote / dynamic(SOCKS5) 三种模式
- encrypted 开关：SSH 加密 / 本机明文中继

## v1.1.0 — 阶段 2

SFTP。
- sftp_ls / sftp_put / sftp_get / sftp_mkdir / sftp_rm
- 目录递归上传下载，流式传输

## v1.0.0 — 阶段 1

基础框架。
- MCP stdio 协议（initialize / tools/list / tools/call / ping）
- session_list / add / use / remove
- exec / sysinfo / read_file / write_file / list_dir
- SSH 密钥/密码/agent 认证，密码不落盘
- known_hosts TOFU
- 三平台原生密码框
