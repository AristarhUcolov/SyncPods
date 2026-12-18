// Package instance keeps SyncPods single-instance: a second launch finds the
// running instance through a small file in the config directory and asks it
// to show its window instead.
package instance

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

// Info describes a running instance.
type Info struct {
	Port  int    `json:"port"`
	Token string `json:"token"`
	PID   int    `json:"pid"`
}

func file(dir string) string { return filepath.Join(dir, "instance.json") }

// Write records the running instance.
func Write(dir string, info Info) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	b, _ := json.Marshal(info)
	return os.WriteFile(file(dir), b, 0o600)
}

// Remove deletes the instance file if it still belongs to this process.
func Remove(dir string) {
	if info, err := read(dir); err == nil && info.PID == os.Getpid() {
		os.Remove(file(dir))
	}
}

func read(dir string) (Info, error) {
	var info Info
	b, err := os.ReadFile(file(dir))
	if err != nil {
		return info, err
	}
	err = json.Unmarshal(b, &info)
	return info, err
}

var client = &http.Client{Timeout: 1500 * time.Millisecond}

func request(info Info, method, path string) error {
	req, err := http.NewRequest(method, fmt.Sprintf("http://127.0.0.1:%d%s", info.Port, path), nil)
	if err != nil {
		return err
	}
	req.Header.Set("X-SyncPods-Token", info.Token)
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("instance answered %s", resp.Status)
	}
	return nil
}

// Running returns the running instance, if any.
func Running(dir string) (Info, bool) {
	info, err := read(dir)
	if err != nil || info.Port == 0 || info.PID == os.Getpid() {
		return info, false
	}
	return info, request(info, http.MethodGet, "/api/ping") == nil
}

// Show asks a running instance to show its main window.
func Show(info Info) error {
	return request(info, http.MethodPost, "/api/show")
}
