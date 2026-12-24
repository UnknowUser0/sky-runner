package store

import "testing"

func TestCanTransition(t *testing.T) {
	ok := [][2]string{
		{VMProvisioning, VMBooting}, {VMBooting, VMReady}, {VMReady, VMRunning},
		{VMRunning, VMStopping}, {VMStopping, VMDestroyed}, {VMFailed, VMDestroyed},
		{VMRunning, VMSleeping}, {VMSuspending, VMSleeping}, {VMSuspending, VMStopping},
		{VMRunning, VMDestroyed}, // guest poweroff sebelum webhook completed tiba
	}
	bad := [][2]string{
		{VMDestroyed, VMBooting}, {VMDestroyed, VMDestroyed}, {VMReady, VMBooting},
		{VMRunning, VMReady}, {VMStopping, VMRunning}, {VMFailed, VMRunning},
		{VMProvisioning, VMRunning}, {"unknown", VMBooting}, {VMStopping, VMSleeping},
	}
	for _, p := range ok {
		if !CanTransition(p[0], p[1]) {
			t.Errorf("%s -> %s seharusnya sah", p[0], p[1])
		}
	}
	for _, p := range bad {
		if CanTransition(p[0], p[1]) {
			t.Errorf("%s -> %s seharusnya ditolak", p[0], p[1])
		}
	}
	if AgentMayReport(VMRunning) || AgentMayReport(VMStopping) || !AgentMayReport(VMDestroyed) {
		t.Error("AgentMayReport salah")
	}
}
