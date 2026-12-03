//go:build windows

package main

import (
	_ "embed"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

//go:embed scripts/password.ps1
var passwordScript string

// promptPassword 弹出 Windows 原生密码框，owner 设为 DeepSeek Harness 主窗口。
func promptPassword(title string) (string, error) {
	dir, err := os.MkdirTemp("", "vm-mcp-pw")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(dir)

	script := filepath.Join(dir, "password.ps1")
	if err := os.WriteFile(script, []byte(passwordScript), 0o600); err != nil {
		return "", err
	}

	cmd := exec.Command("powershell.exe", "-NoProfile", "-ExecutionPolicy", "Bypass", "-File", script, "-Title", title)
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return strings.TrimRight(string(out), "\r\n"), nil
}
