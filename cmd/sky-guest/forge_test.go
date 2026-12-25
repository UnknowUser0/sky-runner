//go:build linux

package main

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

func TestForgeRunner(t *testing.T) {
	if isForge("eyJhIjoiYiJ9") {
		t.Fatal("config GitHub (base64) dikira Gitea/GitLab")
	}
	gitea := `{"kind":"gitea","url":"https://git.contoh.com","token":"rahasia","id":7,"uuid":"u-1","name":"sr-a","label":"sky-runner-small"}`
	args, env, files, err := forgeRunner(gitea)
	if err != nil || !isForge(gitea) || args[0] != "/usr/local/bin/gitea-runner" || len(env) != 0 {
		t.Fatalf("gitea: %v %v %v", args, env, err)
	}
	b, _ := json.Marshal(files[giteaState])
	for _, want := range []string{`"address":"https://git.contoh.com"`, `"uuid":"u-1"`, `"token":"rahasia"`, `"sky-runner-small:host"`, `"ephemeral":true`} {
		if !strings.Contains(string(b), want) {
			t.Errorf("registrasi gitea tanpa %s: %s", want, b)
		}
	}
	args, env, _, err = forgeRunner(`{"kind":"gitlab","url":"https://gitlab.com","token":"glrt-x","name":"sr-a"}`)
	if err != nil || !slices.Contains(args, "run-single") || !slices.Contains(env, "CI_SERVER_TOKEN=glrt-x") || strings.Contains(strings.Join(args, " "), "glrt-x") {
		t.Fatalf("gitlab: token harus lewat environment: %v %v %v", args, env, err)
	}
	for _, bad := range []string{`{`, `{}`, `{"kind":"lain","url":"x","token":"y"}`} {
		if _, _, _, err := forgeRunner(bad); err == nil {
			t.Errorf("%s harus ditolak", bad)
		}
	}
}
