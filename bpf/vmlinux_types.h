/* SPDX-License-Identifier: Apache-2.0 */
#ifndef KUBEPULSE_VMLINUX_TYPES_H
#define KUBEPULSE_VMLINUX_TYPES_H

/*
 * Minimal CO-RE type definitions for scheduler attribution.
 * Field offsets are relocated against the running kernel BTF at load time.
 * This avoids shipping an architecture-specific vmlinux.h.
 */

typedef unsigned char __u8;
typedef unsigned short __u16;
typedef unsigned int __u32;
typedef unsigned long long __u64;
typedef signed char __s8;
typedef short __s16;
typedef int __s32;
typedef long long __s64;

typedef __u8 u8;
typedef __u16 u16;
typedef __u32 u32;
typedef __u64 u64;
typedef __s32 s32;
typedef __s64 s64;

#ifndef __pid_t_defined
typedef int pid_t;
#endif

enum {
	false = 0,
	true = 1,
};

struct kernfs_node {
	__u64 id;
} __attribute__((preserve_access_index));

struct cgroup {
	struct kernfs_node *kn;
} __attribute__((preserve_access_index));

struct css_set {
	struct cgroup *dfl_cgrp;
} __attribute__((preserve_access_index));

struct task_struct {
	int pid;
	int tgid;
	unsigned int flags;
	unsigned int __state;
	unsigned int state;
	__u64 start_boottime;
	__u64 start_time;
	struct css_set *cgroups;
} __attribute__((preserve_access_index));

#endif
