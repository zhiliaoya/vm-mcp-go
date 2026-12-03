package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"
	"golang.org/x/crypto/ssh/knownhosts"
)

// Result 一次远端执行的观测结果。
type Result struct {
	Code   int
	Stdout string
	Stderr string
}

// 密码只在内存里缓存，进程退出即消失，绝不落盘。
var (
	passCache   = map[string]string{}
	passCacheMu sync.Mutex
)

func expandHome(p string) string {
	if strings.HasPrefix(p, "~") {
		home, err := os.UserHomeDir()
		if err == nil {
			return filepath.Join(home, strings.TrimPrefix(strings.TrimPrefix(p, "~"), string(os.PathSeparator)))
		}
	}
	return p
}

// hostKeyCallback 第一次见到主机时记录（TOFU），之后严格校验。
func hostKeyCallback() (ssh.HostKeyCallback, error) {
	path := knownHostsPath()
	if err := os.MkdirAll(configDir(), 0o700); err != nil {
		return nil, err
	}
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		if err := os.WriteFile(path, nil, 0o600); err != nil {
			return nil, err
		}
	}
	base, err := knownhosts.New(path)
	if err != nil {
		return nil, err
	}
	return func(hostname string, remote net.Addr, key ssh.PublicKey) error {
		if err := base(hostname, remote, key); err == nil {
			return nil
		} else {
			var keyErr *knownhosts.KeyError
			if !errors.As(err, &keyErr) || len(keyErr.Want) != 0 {
				return err // 密钥变了，拒绝
			}
		}
		f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY|os.O_CREATE, 0o600)
		if err != nil {
			return err
		}
		defer f.Close()
		_, err = f.WriteString(knownhosts.Line([]string{hostname}, key) + "\n")
		return err
	}, nil
}

func keySigner(path string) (ssh.Signer, error) {
	data, err := os.ReadFile(expandHome(path))
	if err != nil {
		return nil, fmt.Errorf("读取私钥失败 %s: %w", path, err)
	}
	signer, err := ssh.ParsePrivateKey(data)
	if err != nil {
		return nil, fmt.Errorf("解析私钥失败（带口令的密钥暂不支持）: %w", err)
	}
	return signer, nil
}

// agentAuth 尝试使用 ssh-agent（Linux/macOS 常见）。
func agentAuth() []ssh.AuthMethod {
	sock := os.Getenv("SSH_AUTH_SOCK")
	if sock == "" {
		return nil
	}
	conn, err := net.Dial("unix", sock)
	if err != nil {
		return nil
	}
	ag := agent.NewClient(conn)
	return []ssh.AuthMethod{ssh.PublicKeysCallback(ag.Signers)}
}

func getPassword(name string, s *Session) (string, error) {
	passCacheMu.Lock()
	defer passCacheMu.Unlock()
	if pw, ok := passCache[name]; ok {
		return pw, nil
	}
	title := fmt.Sprintf("连接到 %s@%s 的密码", s.User, s.Host)
	pw, err := promptPassword(title)
	if err != nil {
		return "", err
	}
	if pw == "" {
		return "", errors.New("未提供密码，已取消")
	}
	passCache[name] = pw
	return pw, nil
}

// connect 建立一条 SSH 连接。
func connect(name string, s *Session) (*ssh.Client, error) {
	if s.Mode == "wsl" {
		return nil, errors.New("Go 版暂不支持 wsl 模式，请用 ssh 会话")
	}
	if s.Host == "" {
		return nil, errors.New("会话缺少 host")
	}
	port := s.Port
	if port == 0 {
		port = 22
	}

	hk, err := hostKeyCallback()
	if err != nil {
		return nil, err
	}
	cfg := &ssh.ClientConfig{
		User:            s.User,
		HostKeyCallback: hk,
		Timeout:         15 * time.Second,
	}

	authType := "agent"
	if s.Auth != nil && s.Auth.Type != "" {
		authType = s.Auth.Type
	}
	switch authType {
	case "key":
		signer, err := keySigner(s.Auth.KeyPath)
		if err != nil {
			return nil, err
		}
		cfg.Auth = []ssh.AuthMethod{ssh.PublicKeys(signer)}
	case "password":
		pw, err := getPassword(name, s)
		if err != nil {
			return nil, err
		}
		cfg.Auth = []ssh.AuthMethod{
			ssh.Password(pw),
			ssh.KeyboardInteractive(func(_, _ string, questions []string, _ []bool) ([]string, error) {
				answers := make([]string, len(questions))
				for i := range answers {
					answers[i] = pw
				}
				return answers, nil
			}),
		}
	default:
		methods := agentAuth()
		if len(methods) == 0 {
			return nil, errors.New("认证方式为 agent，但 SSH_AUTH_SOCK 不可用")
		}
		cfg.Auth = methods
	}

	addr := fmt.Sprintf("%s:%d", s.Host, port)
	return ssh.Dial("tcp", addr, cfg)
}

// runScript 把脚本通过 stdin 交给远端 bash 执行。
func runScript(name string, s *Session, script string) (Result, error) {
	client, err := connect(name, s)
	if err != nil {
		return Result{Code: -1, Stderr: err.Error()}, nil
	}
	defer client.Close()

	sess, err := client.NewSession()
	if err != nil {
		return Result{Code: -1, Stderr: err.Error()}, nil
	}
	defer sess.Close()

	var stdout, stderr bytes.Buffer
	sess.Stdout = &stdout
	sess.Stderr = &stderr
	sess.Stdin = io.NopCloser(strings.NewReader(script))

	runErr := sess.Run("bash -s")
	code := 0
	if runErr != nil {
		var exitErr *ssh.ExitError
		if errors.As(runErr, &exitErr) {
			code = exitErr.ExitStatus()
		} else {
			return Result{Code: -1, Stdout: stdout.String(), Stderr: stderr.String() + "\n" + runErr.Error()}, nil
		}
	}
	return Result{Code: code, Stdout: stdout.String(), Stderr: stderr.String()}, nil
}
