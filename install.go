// Package skyrunner hanya menyimpan file pemasang host agent yang ikut di
// binary controller, supaya agent bisa dipasang dengan satu perintah
// (curl https://<control-plane>/install/agent.sh | sudo bash ...) tanpa clone repo,
// dan versinya selalu sama dengan controller.
package skyrunner

import (
	"embed"
	"strings"
)

//go:embed scripts/install-agent.sh scripts/preflight.sh scripts/sky-sbx.sh scripts/sky-sbx.ps1 deploy/sky-agent.service deploy/agent.env.example
var InstallFiles embed.FS

//go:embed cmd/sky-agent/VERSION
var agentVersion string

//go:embed image/VERSION
var imageVersion string

// Versi agent dan base image yang dibawa controller ini. Keduanya punya nomor sendiri
// dan hanya naik saat isinya berubah.
var (
	AgentVersion = strings.TrimSpace(agentVersion)
	ImageVersion = strings.TrimSpace(imageVersion) // sama dengan tag rilis GitHub-nya
)

// InstallNames memetakan nama di URL /install/{name} ke path di InstallFiles.
var InstallNames = map[string]string{
	"agent.sh":          "scripts/install-agent.sh",
	"preflight.sh":      "scripts/preflight.sh",
	"sky-agent.service": "deploy/sky-agent.service",
	"agent.env.example": "deploy/agent.env.example",
}
