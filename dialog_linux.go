//go:build linux

package main

import (
	"errors"
	"os/exec"
	"strings"
)

// promptPassword 在 Linux 上用 zenity / kdialog 弹密码框。
func promptPassword(title string) (string, error) {
	if _, err := exec.LookPath("zenity"); err == nil {
		out, err := exec.Command("zenity", "--password", "--title", title).Output()
		if err != nil {
			return "", err
		}
		return strings.TrimRight(string(out), "\r\n"), nil
	}
	if _, err := exec.LookPath("kdialog"); err == nil {
		out, err := exec.Command("kdialog", "--password", title, "--title", title).Output()
		if err != nil {
			return "", err
		}
		return strings.TrimRight(string(out), "\r\n"), nil
	}
	return "", errors.New("未找到 zenity 或 kdialog，无法弹出密码框；请改用密钥认证")
}
