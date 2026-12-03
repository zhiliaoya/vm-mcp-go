package main

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// Auth 认证方式。注意：password 类型不保存任何密钥，密码只在连接时向用户索取。
type Auth struct {
	Type    string `json:"type"`              // key | password | agent
	KeyPath string `json:"keyPath,omitempty"` // type=key 时的私钥路径
}

// Session 一个远端目标。
type Session struct {
	Mode    string `json:"mode"`             // wsl | ssh
	Distro  string `json:"distro,omitempty"` // mode=wsl
	Host    string `json:"host,omitempty"`   // mode=ssh
	Port    int    `json:"port,omitempty"`   // mode=ssh
	User    string `json:"user,omitempty"`   // mode=ssh
	Auth    *Auth  `json:"auth,omitempty"`   // mode=ssh
	Workdir string `json:"workdir,omitempty"`
}

// Config 持久化配置。
type Config struct {
	Version       int                 `json:"version"`
	ActiveSession string              `json:"activeSession"`
	Sessions      map[string]*Session `json:"sessions"`
}

func configDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		home = "."
	}
	return filepath.Join(home, ".dsh", "vm-mcp")
}

func configPath() string { return filepath.Join(configDir(), "config.json") }

func knownHostsPath() string { return filepath.Join(configDir(), "known_hosts") }

func loadConfig() *Config {
	data, err := os.ReadFile(configPath())
	if err != nil {
		return &Config{Version: 3, Sessions: map[string]*Session{}}
	}
	var c Config
	if err := json.Unmarshal(data, &c); err != nil {
		return &Config{Version: 3, Sessions: map[string]*Session{}}
	}
	if c.Sessions == nil {
		c.Sessions = map[string]*Session{}
	}
	if c.Version == 0 {
		c.Version = 3
	}
	return &c
}

func saveConfig(c *Config) error {
	if err := os.MkdirAll(configDir(), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(configPath(), data, 0o600)
}

// resolve 按名字取会话；空名字取活动会话。
func (c *Config) resolve(name string) (*Session, string, bool) {
	if name != "" {
		s, ok := c.Sessions[name]
		return s, name, ok
	}
	if c.ActiveSession == "" {
		return nil, "", false
	}
	s, ok := c.Sessions[c.ActiveSession]
	return s, c.ActiveSession, ok
}
