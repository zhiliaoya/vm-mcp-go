package main

import (
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

// openSftp 建立 SSH 连接并打开 SFTP 子系统。
func openSftp(name string, s *Session) (*ssh.Client, *sftp.Client, error) {
	client, err := connect(name, s)
	if err != nil {
		return nil, nil, err
	}
	sc, err := sftp.NewClient(client)
	if err != nil {
		client.Close()
		return nil, nil, err
	}
	return client, sc, nil
}

func sftpList(name string, s *Session, remotePath string) (string, error) {
	client, sc, err := openSftp(name, s)
	if err != nil {
		return "", err
	}
	defer client.Close()
	defer sc.Close()

	if remotePath == "" {
		remotePath = "/"
	}
	entries, err := sc.ReadDir(remotePath)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	for _, e := range entries {
		kind := "-"
		if e.IsDir() {
			kind = "d"
		}
		fmt.Fprintf(&b, "%s %-40s %10d  %s\n", kind, e.Name(), e.Size(), e.ModTime().Format("2006-01-02 15:04"))
	}
	return b.String(), nil
}

func uploadFile(sc *sftp.Client, local, remote string) error {
	src, err := os.Open(local)
	if err != nil {
		return err
	}
	defer src.Close()

	if dir := path.Dir(remote); dir != "" && dir != "." {
		if err := sc.MkdirAll(dir); err != nil {
			return err
		}
	}
	dst, err := sc.Create(remote)
	if err != nil {
		return err
	}
	defer dst.Close()
	_, err = io.Copy(dst, src)
	return err
}

func downloadFile(sc *sftp.Client, remote, local string) error {
	src, err := sc.Open(remote)
	if err != nil {
		return err
	}
	defer src.Close()

	if err := os.MkdirAll(filepath.Dir(local), 0o755); err != nil {
		return err
	}
	dst, err := os.Create(local)
	if err != nil {
		return err
	}
	defer dst.Close()
	_, err = io.Copy(dst, src)
	return err
}

func sftpPut(name string, s *Session, local, remote string, recursive bool) (string, error) {
	info, err := os.Stat(local)
	if err != nil {
		return "", fmt.Errorf("本机路径不存在: %w", err)
	}

	client, sc, err := openSftp(name, s)
	if err != nil {
		return "", err
	}
	defer client.Close()
	defer sc.Close()

	if !info.IsDir() {
		target := remote
		if strings.HasSuffix(remote, "/") {
			target = path.Join(remote, filepath.Base(local))
		}
		if err := uploadFile(sc, local, target); err != nil {
			return "", err
		}
		return fmt.Sprintf("已上传 %s -> %s（%d 字节）", local, target, info.Size()) + testEnvNotice(), nil
	}

	if !recursive {
		return "", fmt.Errorf("%s 是目录，需要 recursive=true", local)
	}

	count := 0
	var total int64
	err = filepath.Walk(local, func(p string, fi os.FileInfo, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, relErr := filepath.Rel(local, p)
		if relErr != nil {
			return relErr
		}
		target := path.Join(remote, filepath.ToSlash(rel))
		if fi.IsDir() {
			return sc.MkdirAll(target)
		}
		if err := uploadFile(sc, p, target); err != nil {
			return err
		}
		count++
		total += fi.Size()
		return nil
	})
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("已上传目录 %s -> %s（%d 个文件，共 %d 字节）", local, remote, count, total) + testEnvNotice(), nil
}

func sftpGet(name string, s *Session, remote, local string, recursive bool) (string, error) {
	client, sc, err := openSftp(name, s)
	if err != nil {
		return "", err
	}
	defer client.Close()
	defer sc.Close()

	info, err := sc.Stat(remote)
	if err != nil {
		return "", fmt.Errorf("远端路径不存在: %w", err)
	}

	if !info.IsDir() {
		target := local
		if st, statErr := os.Stat(local); statErr == nil && st.IsDir() {
			target = filepath.Join(local, path.Base(remote))
		}
		if err := downloadFile(sc, remote, target); err != nil {
			return "", err
		}
		return fmt.Sprintf("已下载 %s -> %s（%d 字节）", remote, target, info.Size()), nil
	}

	if !recursive {
		return "", fmt.Errorf("%s 是目录，需要 recursive=true", remote)
	}

	count := 0
	var total int64
	walker := sc.Walk(remote)
	for walker.Step() {
		if err := walker.Err(); err != nil {
			return "", err
		}
		p := walker.Path()
		fi := walker.Stat()
		rel, relErr := filepath.Rel(filepath.FromSlash(remote), filepath.FromSlash(p))
		if relErr != nil {
			return "", relErr
		}
		target := filepath.Join(local, rel)
		if fi.IsDir() {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return "", err
			}
			continue
		}
		if err := downloadFile(sc, p, target); err != nil {
			return "", err
		}
		count++
		total += fi.Size()
	}
	return fmt.Sprintf("已下载目录 %s -> %s（%d 个文件，共 %d 字节）", remote, local, count, total), nil
}

func sftpMkdir(name string, s *Session, remote string) (string, error) {
	client, sc, err := openSftp(name, s)
	if err != nil {
		return "", err
	}
	defer client.Close()
	defer sc.Close()

	if err := sc.MkdirAll(remote); err != nil {
		return "", err
	}
	return "已创建目录 " + remote, nil
}

func sftpRm(name string, s *Session, remote string, recursive bool) (string, error) {
	client, sc, err := openSftp(name, s)
	if err != nil {
		return "", err
	}
	defer client.Close()
	defer sc.Close()

	if recursive {
		if err := sc.RemoveAll(remote); err != nil {
			return "", err
		}
		return "已递归删除 " + remote, nil
	}
	if err := sc.Remove(remote); err != nil {
		return "", err
	}
	return "已删除 " + remote, nil
}
