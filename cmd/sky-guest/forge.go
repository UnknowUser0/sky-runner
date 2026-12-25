//go:build linux

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
)

const (
	giteaConfig = "/run/gitea-runner/config.json"
	giteaState  = "/run/gitea-runner/runner.json"
)

// forgeConfig adalah forge.RunnerConfig dari controller.
type forgeConfig struct {
	Kind  string `json:"kind"`
	URL   string `json:"url"`
	Token string `json:"token"`
	ID    int64  `json:"id"`
	UUID  string `json:"uuid"`
	Name  string `json:"name"`
	Label string `json:"label"`
}

// isForge: config Gitea dan GitLab berupa JSON polos, sedangkan milik GitHub base64.
func isForge(cfg string) bool { return strings.HasPrefix(cfg, "{") }

// forgeRunner menyusun perintah runner selain GitHub: argumen, environment tambahan, dan berkas yang dibutuhkan.
// Batas waktu job dijaga controller, jadi batas bawaan runner dilonggarkan.
func forgeRunner(cfg string) (args, env []string, files map[string]any, err error) {
	var c forgeConfig
	if json.Unmarshal([]byte(cfg), &c) != nil || c.URL == "" || c.Token == "" {
		return nil, nil, nil, errors.New("format config runner tidak dikenal") // jangan cetak cfg: berisi kredensial
	}
	switch c.Kind {
	case "gitea":
		files = map[string]any{
			giteaState: map[string]any{"id": c.ID, "uuid": c.UUID, "name": c.Name, "token": c.Token, "address": c.URL,
				"labels": []string{c.Label + ":host"}, "ephemeral": true},
			// JSON juga YAML yang valid. Volume dibebaskan karena batas isolasinya VM ini.
			giteaConfig: map[string]any{
				"runner":    map[string]any{"file": giteaState, "timeout": "72h"},
				"container": map[string]any{"valid_volumes": []string{"**"}},
			},
		}
		return []string{"/usr/local/bin/gitea-runner", "--config", giteaConfig, "daemon"}, nil, files, nil
	case "gitlab":
		// privileged hanya berlaku di dalam VM sekali pakai ini, supaya docker:dind berjalan.
		return []string{"/usr/local/bin/gitlab-runner", "run-single", "--url", c.URL, "--executor", "docker",
				"--docker-image", "debian:trixie", "--docker-privileged", "--docker-volumes", "/certs/client", "--docker-volumes", "/cache",
				"--max-builds", "1"},
			[]string{"CI_SERVER_TOKEN=" + c.Token}, nil, nil
	}
	return nil, nil, nil, fmt.Errorf("platform %q tidak dikenal", c.Kind)
}

// writeForgeFiles menulis berkas berisi kredensial yang hanya bisa dibaca user runner.
func writeForgeFiles(files map[string]any) error {
	if len(files) == 0 {
		return nil
	}
	const dir = "/run/gitea-runner"
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	for p, v := range files {
		b, err := json.Marshal(v)
		if err == nil {
			err = os.WriteFile(p, b, 0o600)
		}
		if err == nil {
			err = os.Chown(p, runnerUID, runnerGID)
		}
		if err != nil {
			return err
		}
	}
	return os.Chown(dir, runnerUID, runnerGID)
}
