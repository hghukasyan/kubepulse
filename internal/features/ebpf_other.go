//go:build !linux

package features

func detectEBPF() (bool, string) {
	return false, "eBPF requires Linux"
}
