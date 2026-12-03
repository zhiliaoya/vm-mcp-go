//go:build darwin

package main

import (
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

// promptPassword 在 macOS 上用系统自带的 osascript 弹密码框。
func promptPassword(title string) (string, error) {
	script := fmt.Sprintf(
		`display dialog %q default answer "" with hidden answer buttons {"取消","确定"} default button "确定"`,
		title,
	)
	out, err := exec.Command("osascript", "-e", script, "-e", "text returned of result").Output()
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			return "", nil // 用户取消
		}
		return "", err
	}
	return strings.TrimRight(string(out), "\r\n"), nil
}
