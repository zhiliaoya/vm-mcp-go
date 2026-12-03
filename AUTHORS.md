# 贡献者

## zhiliaoya — 项目发起人 · 需求 · 测试

- 提出项目目标：本地验证服务器、跨平台、可分享
- 确定关键设计取舍：零依赖、密码不落盘、Go 重写、不用 nginx
- 搭建并维护测试环境：Hyper-V 虚拟机、Ubuntu 26.04、SSH 密钥与免密 sudo
- 执行并反馈实测结果，发现多个关键缺陷（见下）

### 由测试反馈驱动修复的问题

| 问题 | 现象 | 根因 |
|---|---|---|
| 虚拟机内核 panic | `System is deadlocked on memory` | Hyper-V 动态内存最小 0.5 GB，guest 被压到 OOM |
| SSH 密码登录一直失败 | `Permission denied` | OpenSSH 的 askpass 要求密码带换行 |
| `exec` 报「未知工具」 | 工具名被会话名遮蔽 | Go 里 `cfg.resolve()` 的返回值覆盖了参数 `name` |

## AI 编码代理 — 代码实现

- 平台：DeepSeek Harness
- 模型：deepseek-flash
- 产出：全部 Go 源码、构建脚本、文档、测试脚本

### 边界说明

代码由代理生成，但**设计决策、验收标准和最终判断由人类负责**。代理产出的代码经过人类实测验证后才被接受，未经验证的部分在 README 的「已知限制」中明确列出。