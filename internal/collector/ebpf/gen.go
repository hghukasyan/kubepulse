//go:build ignore

package ebpf

// Generate architecture-specific CO-RE objects. Requires clang/llvm.
//
//go:generate go run github.com/cilium/ebpf/cmd/bpf2go -go-package ebpf -cc clang -cflags "-O2 -g -Wall -Werror -I../../../bpf -I../../../bpf/headers" -target amd64,arm64 scheduler ../../../bpf/scheduler.bpf.c
