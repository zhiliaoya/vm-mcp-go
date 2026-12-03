package main

import (
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"strconv"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"
)

// tunnel 一条已开启的转发。
type tunnel struct {
	id        string
	kind      string
	bind      string
	port      int
	target    string
	encrypted bool
	listener  net.Listener
	sshClient *ssh.Client
}

var (
	tunnels   = map[string]*tunnel{}
	tunnelsMu sync.Mutex
	tunnelSeq int
)

func nextTunnelID() string {
	tunnelSeq++
	return fmt.Sprintf("t%d", tunnelSeq)
}

func addTunnel(t *tunnel) {
	tunnelsMu.Lock()
	defer tunnelsMu.Unlock()
	tunnels[t.id] = t
}

func dropTunnel(id string) (*tunnel, bool) {
	tunnelsMu.Lock()
	defer tunnelsMu.Unlock()
	t, ok := tunnels[id]
	if ok {
		delete(tunnels, id)
	}
	return t, ok
}

// pipe 双向拷贝，任一端关闭即结束。
func pipe(a, b net.Conn) {
	done := make(chan struct{}, 2)
	go func() { io.Copy(a, b); done <- struct{}{} }()
	go func() { io.Copy(b, a); done <- struct{}{} }()
	<-done
	a.Close()
	b.Close()
}

// openPlainTunnel 不加密：本机直接连目标（仅限 local 类型）。
func openPlainTunnel(bind string, port int, target string) (string, error) {
	addr := net.JoinHostPort(bind, strconv.Itoa(port))
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return "", fmt.Errorf("监听 %s 失败：%w", addr, err)
	}
	t := &tunnel{id: nextTunnelID(), kind: "plain-local", bind: bind, port: port, target: target, listener: ln}
	addTunnel(t)

	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				up, err := net.Dial("tcp", target)
				if err != nil {
					c.Close()
					return
				}
				pipe(c, up)
			}(conn)
		}
	}()

	return fmt.Sprintf("已开启 %s：%s -> %s【明文 TCP 中继】\n注意：该链路不加密，仅建议用于本机或可信内网。", t.id, addr, target), nil
}

// openLocalTunnel 加密：SSH direct-tcpip 通道。
func openLocalTunnel(name string, s *Session, bind string, port int, target string) (string, error) {
	client, err := connect(name, s)
	if err != nil {
		return "", err
	}
	addr := net.JoinHostPort(bind, strconv.Itoa(port))
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		client.Close()
		return "", fmt.Errorf("监听 %s 失败：%w", addr, err)
	}
	t := &tunnel{id: nextTunnelID(), kind: "ssh-local", bind: bind, port: port, target: target, encrypted: true, listener: ln, sshClient: client}
	addTunnel(t)

	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				up, err := client.Dial("tcp", target)
				if err != nil {
					c.Close()
					return
				}
				pipe(c, up)
			}(conn)
		}
	}()

	return fmt.Sprintf("已开启 %s：%s -> %s【SSH 加密】", t.id, addr, target), nil
}

// openRemoteTunnel 远端反向转发：远端监听，流量回到本机再连 target。
func openRemoteTunnel(name string, s *Session, remoteBind string, port int, target string) (string, error) {
	client, err := connect(name, s)
	if err != nil {
		return "", err
	}
	addr := net.JoinHostPort(remoteBind, strconv.Itoa(port))
	ln, err := client.Listen("tcp", addr)
	if err != nil {
		client.Close()
		return "", fmt.Errorf("远端监听 %s 失败：%w", addr, err)
	}
	t := &tunnel{id: nextTunnelID(), kind: "ssh-remote", bind: remoteBind, port: port, target: target, encrypted: true, listener: ln, sshClient: client}
	addTunnel(t)

	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				up, err := net.Dial("tcp", target)
				if err != nil {
					c.Close()
					return
				}
				pipe(c, up)
			}(conn)
		}
	}()

	return fmt.Sprintf("已开启 %s：远端 %s -> %s【SSH 反向，加密】", t.id, addr, target), nil
}

// openDynamicTunnel 本地 SOCKS5 代理，所有连接经 SSH 转发。
func openDynamicTunnel(name string, s *Session, bind string, port int) (string, error) {
	client, err := connect(name, s)
	if err != nil {
		return "", err
	}
	addr := net.JoinHostPort(bind, strconv.Itoa(port))
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		client.Close()
		return "", fmt.Errorf("监听 %s 失败：%w", addr, err)
	}
	t := &tunnel{id: nextTunnelID(), kind: "ssh-dynamic", bind: bind, port: port, target: "SOCKS5", encrypted: true, listener: ln, sshClient: client}
	addTunnel(t)

	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go serveSocks5(conn, client)
		}
	}()

	return fmt.Sprintf("已开启 %s：%s -> SOCKS5【SSH 加密】", t.id, addr), nil
}

// serveSocks5 极简 SOCKS5：仅支持 CONNECT，无认证。
func serveSocks5(conn net.Conn, client *ssh.Client) {
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(30 * time.Second))

	head := make([]byte, 2)
	if _, err := io.ReadFull(conn, head); err != nil || head[0] != 0x05 {
		return
	}
	methods := make([]byte, int(head[1]))
	if _, err := io.ReadFull(conn, methods); err != nil {
		return
	}
	if _, err := conn.Write([]byte{0x05, 0x00}); err != nil {
		return
	}

	req := make([]byte, 4)
	if _, err := io.ReadFull(conn, req); err != nil || req[0] != 0x05 || req[1] != 0x01 {
		return
	}

	var host string
	switch req[3] {
	case 0x01:
		buf := make([]byte, 4)
		if _, err := io.ReadFull(conn, buf); err != nil {
			return
		}
		host = net.IP(buf).String()
	case 0x03:
		lenBuf := make([]byte, 1)
		if _, err := io.ReadFull(conn, lenBuf); err != nil {
			return
		}
		buf := make([]byte, int(lenBuf[0]))
		if _, err := io.ReadFull(conn, buf); err != nil {
			return
		}
		host = string(buf)
	case 0x04:
		buf := make([]byte, 16)
		if _, err := io.ReadFull(conn, buf); err != nil {
			return
		}
		host = net.IP(buf).String()
	default:
		return
	}

	portBuf := make([]byte, 2)
	if _, err := io.ReadFull(conn, portBuf); err != nil {
		return
	}
	portNum := int(binary.BigEndian.Uint16(portBuf))
	target := net.JoinHostPort(host, strconv.Itoa(portNum))

	up, err := client.Dial("tcp", target)
	if err != nil {
		conn.Write([]byte{0x05, 0x01, 0x00, 0x01, 0, 0, 0, 0, 0, 0})
		return
	}
	defer up.Close()

	conn.Write([]byte{0x05, 0x00, 0x00, 0x01, 0, 0, 0, 0, 0, 0})
	conn.SetDeadline(time.Time{})

	done := make(chan struct{}, 2)
	go func() { io.Copy(up, conn); done <- struct{}{} }()
	go func() { io.Copy(conn, up); done <- struct{}{} }()
	<-done
}

// listTunnels 返回当前所有隧道。
func listTunnels() string {
	tunnelsMu.Lock()
	defer tunnelsMu.Unlock()
	if len(tunnels) == 0 {
		return "当前没有打开的隧道。"
	}
	out := "当前隧道：\n"
	for id, t := range tunnels {
		enc := "明文"
		if t.encrypted {
			enc = "SSH 加密"
		}
		out += fmt.Sprintf("%-5s %-12s %s:%d -> %s  [%s]\n", id, t.kind, t.bind, t.port, t.target, enc)
	}
	return out
}

// closeTunnel 关闭并清理。
func closeTunnel(id string) string {
	t, ok := dropTunnel(id)
	if !ok {
		return "没有编号为 " + id + " 的隧道"
	}
	if t.listener != nil {
		t.listener.Close()
	}
	if t.sshClient != nil {
		t.sshClient.Close()
	}
	return fmt.Sprintf("已关闭隧道 %s（%s，%s:%d）", t.id, t.kind, t.bind, t.port)
}
