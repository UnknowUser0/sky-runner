// Package hoststats: bentuk data `sky-agent stats`, dipakai bersama controller dan agent
// tanpa menarik dependency database ke binary agent.
package hoststats

import "time"

// HostStats adalah ringkasan satu host untuk `sky-agent stats`.
type HostStats struct {
	Name         string     `json:"name"`
	Status       string     `json:"status"`
	AgentVersion string     `json:"agent_version"`
	RegisteredAt time.Time  `json:"registered_at"`
	LastBeat     *time.Time `json:"last_heartbeat"`
	Capacity     Res        `json:"capacity"`
	Used         Res        `json:"used"`
	Active       []HostVM   `json:"active"`
	Last24h      HostTotals `json:"last_24h"`
	Total        HostTotals `json:"total"`
}

// HostVM adalah VM yang sedang hidup di host ini.
type HostVM struct {
	ID        string    `json:"id"`
	Label     string    `json:"label"`
	Status    string    `json:"status"`
	VCPU      int       `json:"vcpu"`
	Repo      string    `json:"repo"`
	JobID     int64     `json:"job_id"`
	CreatedAt time.Time `json:"created_at"`
}

// HostTotals: akumulasi VM yang pernah dibuat di host ini dalam satu jendela waktu.
type HostTotals struct {
	VMs     int     `json:"vms"`
	Jobs    int     `json:"jobs"`
	Failed  int     `json:"failed"`
	Minutes float64 `json:"minutes"`
	AvgBoot float64 `json:"avg_boot_sec"`
}

// Res: vCPU, memori, dan disk.
type Res struct {
	VCPU      int `json:"vcpu"`
	MemoryMiB int `json:"memory_mib"`
	DiskGiB   int `json:"disk_gib"`
}
