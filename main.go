// vm-mcp-go — 零依赖（除 Go 标准库与两个纯 Go SSH 包）的 MCP stdio 服务器。
//
// 相比 Node 版：不依赖系统 OpenSSH（ssh.exe / sftp.exe / scp.exe），
// 可交叉编译到 Windows / Linux / macOS，单个二进制即可分发。
//
// 密码不落盘：auth.type=password 的会话在首次连接时弹框向用户索取，
// 只在进程内存中缓存，退出即消失。
package main

import (
	"bufio"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
)

// version 可通过 -ldflags "-X main.version=..." 注入
var version = "1.4.0"

type tool struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
}

func sessionProp() map[string]any {
	return map[string]any{
		"type":        "string",
		"description": "目标会话名（可选）。不填则用当前活动会话。",
	}
}

func toolDefs() []tool {
	obj := func(props map[string]any, required ...string) map[string]any {
		return map[string]any{
			"type":       "object",
			"properties": props,
			"required":   required,
		}
	}
	str := func(desc string) map[string]any {
		return map[string]any{"type": "string", "description": desc}
	}
	num := func(desc string) map[string]any {
		return map[string]any{"type": "number", "description": desc}
	}
	boolp := func(desc string) map[string]any {
		return map[string]any{"type": "boolean", "description": desc}
	}

	return []tool{
		{"session_list", "列出所有已保存的会话，标出当前活动会话。", obj(map[string]any{})},
		{"session_add", "添加或更新会话（测试环境）。密码类型的会话不保存密码，连接时弹框输入。", obj(map[string]any{
			"name": str("会话名"),
			"mode": map[string]any{"type": "string", "enum": []string{"wsl", "ssh"}, "description": "连接方式"},
			"host": str("SSH 主机"),
			"port": num("SSH 端口，默认 22"),
			"user": str("SSH 用户名"),
			"auth": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"type":    map[string]any{"type": "string", "enum": []string{"key", "password", "agent"}},
					"keyPath": str("私钥文件路径（type=key）"),
				},
				"required": []string{"type"},
			},
			"workdir":  str("默认远端工作目录"),
			"activate": boolp("是否设为当前会话，默认 true"),
		}, "name", "mode")},
		{"session_use", "切换当前活动会话。", obj(map[string]any{"name": str("会话名")}, "name")},
		{"session_remove", "删除会话。", obj(map[string]any{"name": str("会话名")}, "name")},
		{"exec", "在目标 Linux 上执行 bash 脚本，返回退出码、stdout 和 stderr。", obj(map[string]any{
			"command": str("bash 脚本内容，可多行"),
			"cwd":     str("执行前切换到的远端目录"),
			"session": sessionProp(),
		}, "command")},
		{"sysinfo", "查看目标主机系统概览：主机名、负载、CPU、内存、磁盘、IP。", obj(map[string]any{"session": sessionProp()})},
		{"read_file", "读取远端文本文件（base64 传输后解码）。", obj(map[string]any{
			"path":    str("远端绝对路径"),
			"session": sessionProp(),
		}, "path")},
		{"write_file", "写入远端文件（base64 传输，自动处理引号与换行）。适合小文件。", obj(map[string]any{
			"path":    str("远端绝对路径"),
			"content": str("完整文本内容"),
			"session": sessionProp(),
		}, "path", "content")},
		{"list_dir", "列出远端目录内容。", obj(map[string]any{
			"path":    str("远端绝对路径"),
			"session": sessionProp(),
		})},
		{"sftp_ls", "通过 SFTP 列出远端目录（含大小与修改时间）。", obj(map[string]any{
			"path":    str("远端路径"),
			"session": sessionProp(),
		})},
		{"sftp_put", "通过 SFTP 上传本机文件或目录到远端。目录需 recursive=true。", obj(map[string]any{
			"localPath":  str("本机路径"),
			"remotePath": str("远端目标路径"),
			"recursive":  boolp("目录需要 true"),
			"session":    sessionProp(),
		}, "localPath", "remotePath")},
		{"sftp_get", "通过 SFTP 下载远端文件或目录到本机。目录需 recursive=true。", obj(map[string]any{
			"remotePath": str("远端路径"),
			"localPath":  str("本机目标路径"),
			"recursive":  boolp("目录需要 true"),
			"session":    sessionProp(),
		}, "remotePath", "localPath")},
		{"sftp_mkdir", "通过 SFTP 创建远端目录（自动创建父目录）。", obj(map[string]any{
			"path":    str("远端目录路径"),
			"session": sessionProp(),
		}, "path")},
		{"sftp_rm", "通过 SFTP 删除远端文件或目录。", obj(map[string]any{
			"path":      str("远端路径"),
			"recursive": boolp("删除目录需要 true"),
			"session":   sessionProp(),
		}, "path")},
		{"tunnel_open", "开启端口转发。encrypted=true 走 SSH 隧道；false 走本机明文 TCP 中继。默认只监听 127.0.0.1。", obj(map[string]any{
			"type":              map[string]any{"type": "string", "enum": []string{"local", "remote", "dynamic"}, "description": "local=本机转发；remote=远端反向；dynamic=SOCKS5"},
			"encrypted":         boolp("true（默认）走 SSH 加密；false 走明文，仅支持 local"),
			"bindAddress":       str("本机监听地址，默认 127.0.0.1"),
			"localPort":         num("本机（remote 时是远端）监听端口"),
			"targetHost":        str("目标主机"),
			"targetPort":        num("目标端口"),
			"remoteBindAddress": str("仅 type=remote：远端监听地址，默认 127.0.0.1"),
			"session":           sessionProp(),
		}, "type", "localPort")},
		{"tunnel_list", "列出当前打开的隧道。", obj(map[string]any{})},
		{"tunnel_close", "关闭指定隧道。", obj(map[string]any{
			"id": str("隧道编号，例如 t1"),
		}, "id")},
	}
}

func shq(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// testEnvNotice 强调三遍：这里是测试环境。
// 说明：写配置和传文件是最容易把生产凭据带进测试机的时刻，所以在这两处重复提醒。
func testEnvNotice() string {
	const line = "⚠️  仅测试环境：请勿在测试机中填写生产环境的参数、密钥或数据库连接串"
	return "\n" + line + "\n" + line + "\n" + line + "\n"
}

func render(r Result) string {
	var b strings.Builder
	fmt.Fprintf(&b, "[exit code: %d]\n", r.Code)
	if r.Stdout != "" {
		b.WriteString("\n[stdout]\n" + strings.TrimRight(r.Stdout, "\n") + "\n")
	}
	if r.Stderr != "" {
		b.WriteString("\n[stderr]\n" + strings.TrimRight(r.Stderr, "\n") + "\n")
	}
	return b.String()
}

func argStr(m map[string]any, k string) string {
	if v, ok := m[k].(string); ok {
		return v
	}
	return ""
}

func argBool(m map[string]any, k string, def bool) bool {
	if v, ok := m[k].(bool); ok {
		return v
	}
	return def
}

func describeSession(name string, s *Session, active bool) string {
	mark := " "
	if active {
		mark = "*"
	}
	target := "WSL:" + s.Distro
	if s.Mode == "ssh" {
		port := s.Port
		if port == 0 {
			port = 22
		}
		target = fmt.Sprintf("ssh://%s@%s:%d", s.User, s.Host, port)
	}
	auth := "agent"
	if s.Auth != nil {
		switch s.Auth.Type {
		case "key":
			auth = "key"
		case "password":
			auth = "password(连接时输入)"
		}
	}
	wd := ""
	if s.Workdir != "" {
		wd = "  cwd=" + s.Workdir
	}
	return fmt.Sprintf("%s %-16s %s  [%s]%s", mark, name, target, auth, wd)
}

func listSessions(c *Config) string {
	if len(c.Sessions) == 0 {
		return "尚未配置任何会话。\n请调用 session_add 添加会话。\n配置文件：" + configPath()
	}
	var b strings.Builder
	fmt.Fprintf(&b, "当前活动会话：%s\n\n", c.ActiveSession)
	for name, s := range c.Sessions {
		b.WriteString(describeSession(name, s, name == c.ActiveSession) + "\n")
	}
	b.WriteString("\n配置文件：" + configPath())
	return b.String()
}

// handleTunnelOpen 解析参数并开启对应类型的隧道。
func handleTunnelOpen(cfg *Config, args map[string]any) string {
	kind := argStr(args, "type")
	if kind == "" {
		kind = "local"
	}
	encrypted := argBool(args, "encrypted", true)
	bind := argStr(args, "bindAddress")
	if bind == "" {
		bind = "127.0.0.1"
	}
	port := 0
	if p, ok := args["localPort"].(float64); ok {
		port = int(p)
	}
	if port == 0 {
		return "必须提供 localPort"
	}
	targetHost := argStr(args, "targetHost")
	if targetHost == "" {
		targetHost = "127.0.0.1"
	}
	targetPort := 0
	if p, ok := args["targetPort"].(float64); ok {
		targetPort = int(p)
	}
	target := net.JoinHostPort(targetHost, strconv.Itoa(targetPort))

	if !encrypted {
		if kind != "local" {
			return "不加密的转发只支持 type=local"
		}
		if targetPort == 0 {
			return "不加密的转发必须提供 targetPort"
		}
		out, err := openPlainTunnel(bind, port, target)
		if err != nil {
			return err.Error()
		}
		return out
	}

	sess, key, ok := cfg.resolve(argStr(args, "session"))
	if !ok || sess == nil {
		return "尚未配置任何会话，无法开启加密隧道"
	}

	var out string
	var err error
	switch kind {
	case "local":
		if targetPort == 0 {
			return "local 转发必须提供 targetPort"
		}
		out, err = openLocalTunnel(key, sess, bind, port, target)
	case "remote":
		if targetPort == 0 {
			return "remote 转发必须提供 targetPort"
		}
		rb := argStr(args, "remoteBindAddress")
		if rb == "" {
			rb = "127.0.0.1"
		}
		out, err = openRemoteTunnel(key, sess, rb, port, target)
	case "dynamic":
		out, err = openDynamicTunnel(key, sess, bind, port)
	default:
		return "type 必须是 local / remote / dynamic"
	}
	if err != nil {
		return err.Error()
	}
	return out
}

func callTool(name string, args map[string]any) string {
	cfg := loadConfig()

	switch name {
	case "session_list":
		return listSessions(cfg)

	case "tunnel_list":
		return listTunnels()

	case "tunnel_close":
		return closeTunnel(argStr(args, "id"))

	case "tunnel_open":
		return handleTunnelOpen(cfg, args)

	case "session_add":
		nm := argStr(args, "name")
		if nm == "" {
			return "会话名不能为空"
		}
		mode := argStr(args, "mode")
		if mode != "ssh" && mode != "wsl" {
			return "mode 必须是 ssh 或 wsl"
		}
		s := &Session{Mode: mode, Workdir: argStr(args, "workdir")}
		if mode == "ssh" {
			s.Host = argStr(args, "host")
			if s.Host == "" {
				return "ssh 会话必须提供 host"
			}
			s.User = argStr(args, "user")
			if p, ok := args["port"].(float64); ok && p > 0 {
				s.Port = int(p)
			} else {
				s.Port = 22
			}
			authType := "key"
			keyPath := ""
			if a, ok := args["auth"].(map[string]any); ok {
				if t := argStr(a, "type"); t != "" {
					authType = t
				}
				keyPath = argStr(a, "keyPath")
			}
			if authType == "key" {
				if keyPath == "" {
					return "key 认证必须提供 keyPath"
				}
				if _, err := os.Stat(expandHome(keyPath)); err != nil {
					return "私钥文件不存在：" + keyPath
				}
			}
			s.Auth = &Auth{Type: authType, KeyPath: keyPath}
		} else {
			s.Distro = argStr(args, "distro")
			s.Auth = nil
		}

		cfg.Sessions[nm] = s
		if argBool(args, "activate", true) {
			cfg.ActiveSession = nm
		}
		if err := saveConfig(cfg); err != nil {
			return "保存失败：" + err.Error()
		}
		return fmt.Sprintf("已保存会话 %s（%s）\n\n%s", nm, mode, listSessions(cfg)) + testEnvNotice()

	case "session_use":
		nm := argStr(args, "name")
		if _, ok := cfg.Sessions[nm]; !ok {
			return "没有名为 " + nm + " 的会话"
		}
		cfg.ActiveSession = nm
		if err := saveConfig(cfg); err != nil {
			return "保存失败：" + err.Error()
		}
		return "已切换到会话 " + nm + "\n\n" + listSessions(cfg)

	case "session_remove":
		nm := argStr(args, "name")
		if _, ok := cfg.Sessions[nm]; !ok {
			return "没有名为 " + nm + " 的会话"
		}
		delete(cfg.Sessions, nm)
		if cfg.ActiveSession == nm {
			cfg.ActiveSession = ""
			for k := range cfg.Sessions {
				cfg.ActiveSession = k
				break
			}
		}
		if err := saveConfig(cfg); err != nil {
			return "保存失败：" + err.Error()
		}
		return "已删除会话 " + nm + "\n\n" + listSessions(cfg)
	}

	// 以下工具需要会话
	sessName := argStr(args, "session")
	sess, sessKey, ok := cfg.resolve(sessName)
	if !ok || sess == nil {
		if sessName != "" {
			return "没有名为 " + sessName + " 的会话"
		}
		return "尚未配置任何会话。请先调用 session_add 添加会话，再用 session_use 指定当前会话。"
	}

	switch name {
	case "exec":
		script := argStr(args, "command")
		cwd := argStr(args, "cwd")
		if cwd == "" {
			cwd = sess.Workdir
		}
		full := ""
		if cwd != "" {
			full = "cd -- " + shq(cwd) + " 2>/dev/null || true\n"
		}
		full += script + "\n"
		r, err := runScript(sessKey, sess, full)
		if err != nil {
			return err.Error()
		}
		return render(r)

	case "sysinfo":
		script := strings.Join([]string{
			`echo "== 主机 =="; hostname; uptime`,
			`echo; echo "== CPU =="; nproc; grep -m1 "model name" /proc/cpuinfo 2>/dev/null | cut -d: -f2`,
			`echo; echo "== 内存 =="; free -h`,
			`echo; echo "== 磁盘 =="; df -hT | grep -vE "tmpfs|overlay"`,
			`echo; echo "== 网络 =="; ip -4 -o addr show 2>/dev/null | awk '{print $2, $4}'`,
		}, "\n")
		r, err := runScript(sessKey, sess, script+"\n")
		if err != nil {
			return err.Error()
		}
		return render(r)

	case "read_file":
		p := argStr(args, "path")
		if p == "" {
			return "必须提供 path"
		}
		r, _ := runScript(sessKey, sess, "set -o pipefail\nhead -c 1048576 -- "+shq(p)+" | base64 -w0\n")
		if r.Code != 0 {
			return "读取失败：\n" + render(r)
		}
		data, err := base64.StdEncoding.DecodeString(strings.TrimSpace(r.Stdout))
		if err != nil {
			return "解码失败：" + err.Error()
		}
		if strings.ContainsRune(string(data), 0) {
			return fmt.Sprintf("文件疑似二进制（%d 字节）", len(data))
		}
		return string(data)

	case "write_file":
		p := argStr(args, "path")
		content := argStr(args, "content")
		if p == "" {
			return "必须提供 path"
		}
		payload := base64.StdEncoding.EncodeToString([]byte(content))
		mkdir := `mkdir -p -- "$(dirname -- ` + shq(p) + `)"` + "\n"
		r, _ := runScript(sessKey, sess, "set -o pipefail\n"+mkdir+"printf %s "+shq(payload)+" | base64 -d > "+shq(p)+"\n")
		if r.Code != 0 {
			return "写入失败：\n" + render(r)
		}
		return fmt.Sprintf("已写入 %s（%d 字节）", p, len(content)) + testEnvNotice()

	case "list_dir":
		p := argStr(args, "path")
		if p == "" {
			p = sess.Workdir
		}
		if p == "" {
			p = "."
		}
		r, _ := runScript(sessKey, sess, "ls -la --color=never -- "+shq(p)+"\n")
		return render(r)

	case "sftp_ls":
		p := argStr(args, "path")
		if p == "" {
			p = sess.Workdir
		}
		out, err := sftpList(sessKey, sess, p)
		if err != nil {
			return "列出失败：" + err.Error()
		}
		return out

	case "sftp_put":
		out, err := sftpPut(sessKey, sess, argStr(args, "localPath"), argStr(args, "remotePath"), argBool(args, "recursive", false))
		if err != nil {
			return "上传失败：" + err.Error()
		}
		return out

	case "sftp_get":
		out, err := sftpGet(sessKey, sess, argStr(args, "remotePath"), argStr(args, "localPath"), argBool(args, "recursive", false))
		if err != nil {
			return "下载失败：" + err.Error()
		}
		return out

	case "sftp_mkdir":
		out, err := sftpMkdir(sessKey, sess, argStr(args, "path"))
		if err != nil {
			return "创建失败：" + err.Error()
		}
		return out

	case "sftp_rm":
		out, err := sftpRm(sessKey, sess, argStr(args, "path"), argBool(args, "recursive", false))
		if err != nil {
			return "删除失败：" + err.Error()
		}
		return out
	}

	return "未知工具：" + name
}

func send(msg map[string]any) {
	data, err := json.Marshal(msg)
	if err != nil {
		return
	}
	os.Stdout.Write(append(data, '\n'))
}

func handle(line string) {
	var msg map[string]any
	if err := json.Unmarshal([]byte(line), &msg); err != nil {
		return
	}
	id, hasID := msg["id"]
	method, _ := msg["method"].(string)
	params, _ := msg["params"].(map[string]any)

	if !hasID && strings.HasPrefix(method, "notifications/") {
		return
	}

	switch method {
	case "initialize":
		proto := "2025-06-18"
		if p, ok := params["protocolVersion"].(string); ok && p != "" {
			proto = p
		}
		send(map[string]any{"jsonrpc": "2.0", "id": id, "result": map[string]any{
			"protocolVersion": proto,
			"capabilities":    map[string]any{"tools": map[string]any{"listChanged": false}},
			"serverInfo":      map[string]any{"name": "vm-mcp-go", "version": version},
		}})
	case "ping":
		send(map[string]any{"jsonrpc": "2.0", "id": id, "result": map[string]any{}})
	case "tools/list":
		send(map[string]any{"jsonrpc": "2.0", "id": id, "result": map[string]any{"tools": toolDefs()}})
	case "tools/call":
		name, _ := params["name"].(string)
		args, _ := params["arguments"].(map[string]any)
		if args == nil {
			args = map[string]any{}
		}
		var text string
		func() {
			defer func() {
				if r := recover(); r != nil {
					text = fmt.Sprintf("内部错误：%v", r)
				}
			}()
			text = callTool(name, args)
		}()
		send(map[string]any{"jsonrpc": "2.0", "id": id, "result": map[string]any{
			"content": []map[string]any{{"type": "text", "text": text}},
		}})
	default:
		if hasID {
			send(map[string]any{"jsonrpc": "2.0", "id": id, "error": map[string]any{"code": -32601, "message": "不支持的方法：" + method}})
		}
	}
}

func main() {
	fmt.Fprintf(os.Stderr, "vm-mcp-go %s 已启动\n", version)
	scanner := bufio.NewScanner(os.Stdin)
	scanner.Buffer(make([]byte, 0, 64*1024), 16*1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		handle(line)
	}
}
