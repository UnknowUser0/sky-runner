// Package store berisi semua query state sky-runner (tenant, job, antrean, VM, host).
package store

// Status VM. Lihat docs/architecture.md §5.2.
const (
	VMProvisioning = "provisioning"
	VMBooting      = "booting"
	VMReady        = "ready"
	VMRunning      = "running"
	VMSuspending   = "suspending" // hanya sandbox: controller meminta tidur, VM-nya masih ada
	VMSleeping     = "sleeping"   // hanya sandbox: VM mati, disknya tersimpan di host
	VMStopping     = "stopping"
	VMDestroyed    = "destroyed"
	VMFailed       = "failed"
)

// vmTransitions adalah tabel transisi yang sah. destroyed adalah state akhir.
var vmTransitions = map[string][]string{
	VMProvisioning: {VMBooting, VMFailed, VMStopping, VMDestroyed, VMSleeping},
	VMBooting:      {VMReady, VMFailed, VMStopping, VMDestroyed, VMSleeping},
	VMReady:        {VMRunning, VMFailed, VMStopping, VMDestroyed},
	VMRunning:      {VMFailed, VMStopping, VMDestroyed, VMSleeping},
	VMSuspending:   {VMSleeping, VMFailed, VMStopping, VMDestroyed},
	VMStopping:     {VMDestroyed, VMFailed},
	VMFailed:       {VMDestroyed},
}

// CanTransition mengecek apakah VM boleh pindah dari `from` ke `to`.
func CanTransition(from, to string) bool {
	for _, s := range vmTransitions[from] {
		if s == to {
			return true
		}
	}
	return false
}

// AgentMayReport: status yang boleh dilaporkan agent. running dan stopping hanya
// diputuskan controller (dari webhook GitHub dan reconciler).
func AgentMayReport(status string) bool {
	switch status {
	case VMBooting, VMReady, VMFailed, VMDestroyed, VMSleeping:
		return true
	}
	return false
}
