//go:build !linux

package ebpf

func EffectiveCapabilities() string { return "" }
