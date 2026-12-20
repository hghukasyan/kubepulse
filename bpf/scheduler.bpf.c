// SPDX-License-Identifier: GPL-2.0
//go:build ignore

/*
 * Optional KubePulse scheduler latency telemetry.
 *
 * Kernel tracepoints (Linux include/trace/events/sched.h):
 *   sched_wakeup / sched_wakeup_new: TP_PROTO(struct task_struct *p)
 *   sched_switch: TP_PROTO(bool preempt, prev, next, unsigned int prev_state)
 *   sched_process_exit: TP_PROTO(struct task_struct *p, bool group_dead)
 *
 * Runnable-to-running delay:
 *   - wakeup-to-running after sched_wakeup
 *   - new-task delay after sched_wakeup_new
 *   - involuntary wait after sched_switch with preempt=true
 *   - voluntary runnable wait after a non-preempt switch where the previous
 *     task remains TASK_RUNNING (for example sched_yield)
 *
 * Kernel __schedule() comment: preemption ignores task state; preempted tasks
 * are always RUNNING. Raw tp_btf prev_state is the state observed at schedule
 * entry. A pending signal can reset the live task state to TASK_RUNNING after
 * that sample, so live __state/state is consulted when present.
 *
 * Sleeping tasks (preempt=false and live state != TASK_RUNNING) are ignored.
 * Task identity is TID plus start_boottime/start_time so PID reuse cannot
 * inherit a previous thread's runnable timestamp.
 *
 * tp_btf delivers raw prev_state. The cooked TRACE_EVENT prev_state field
 * that prints "R+" for preemption is not used.
 */

#include "vmlinux_types.h"
#include "bpf_compat.h"
#include <bpf/bpf_helpers.h>
#include <bpf/bpf_core_read.h>

#define MAX_TASKS 32768
#define MAX_CGROUPS 4096
#define HIST_SLOTS 32

#define WAIT_WAKEUP 1
#define WAIT_NEW 2
#define WAIT_PREEMPT 3
#define WAIT_YIELD 4

#define TASK_RUNNING 0

struct wait_state {
	__u64 ts_ns;
	__u64 lifetime_ns;
	__u32 kind;
	__u32 tgid;
};

struct hist {
	__u64 slots[HIST_SLOTS];
	__u64 events;
	__u64 total_ns;
	__u64 max_ns;
	__u64 wakeup_events;
	__u64 preempt_events;
	__u64 new_events;
	__u64 yield_events;
};

struct stats {
	__u64 wakeup;
	__u64 wakeup_new;
	__u64 switch_in;
	__u64 switch_preempt;
	__u64 switch_yield;
	__u64 exit;
	__u64 unmatched;
	__u64 dropped;
	__u64 missing;
	__u64 duplicate_wakeup;
	__u64 insert_fail;
	__u64 map_full;
	__u64 ignored_sleep;
	__u64 pid_reuse;
	__u64 identity_mismatch;
};

struct {
	__uint(type, BPF_MAP_TYPE_LRU_HASH);
	__uint(max_entries, MAX_TASKS);
	__type(key, __u32);
	__type(value, struct wait_state);
} task_wait SEC(".maps");

struct {
	__uint(type, BPF_MAP_TYPE_PERCPU_HASH);
	__uint(max_entries, MAX_CGROUPS);
	__type(key, __u64);
	__type(value, struct hist);
} cgroup_hist SEC(".maps");

struct {
	__uint(type, BPF_MAP_TYPE_PERCPU_ARRAY);
	__uint(max_entries, 1);
	__type(key, __u32);
	__type(value, struct stats);
} global_stats SEC(".maps");

static __always_inline struct stats *stats_ptr(void)
{
	__u32 zero = 0;
	return bpf_map_lookup_elem(&global_stats, &zero);
}

static __always_inline __u64 task_lifetime_ns(struct task_struct *task)
{
	__u64 lifetime = 0;

	if (!task)
		return 0;
	if (bpf_core_field_exists(task->start_boottime))
		lifetime = BPF_CORE_READ(task, start_boottime);
	if (lifetime == 0 && bpf_core_field_exists(task->start_time))
		lifetime = BPF_CORE_READ(task, start_time);
	return lifetime;
}

static __always_inline __u64 task_cgroup_id(struct task_struct *task)
{
	struct css_set *cgroups;
	struct cgroup *cgrp;
	struct kernfs_node *kn;

	if (!task)
		return 0;
	cgroups = BPF_CORE_READ(task, cgroups);
	if (!cgroups)
		return 0;
	cgrp = BPF_CORE_READ(cgroups, dfl_cgrp);
	if (!cgrp)
		return 0;
	kn = BPF_CORE_READ(cgrp, kn);
	if (!kn)
		return 0;
	return BPF_CORE_READ(kn, id);
}

static __always_inline int hist_slot(__u64 ns)
{
	int slot = 0;

	if (ns <= 1)
		return 0;
	if (ns >= 2ULL)
		slot = 1;
	if (ns >= 4ULL)
		slot = 2;
	if (ns >= 8ULL)
		slot = 3;
	if (ns >= 16ULL)
		slot = 4;
	if (ns >= 32ULL)
		slot = 5;
	if (ns >= 64ULL)
		slot = 6;
	if (ns >= 128ULL)
		slot = 7;
	if (ns >= 256ULL)
		slot = 8;
	if (ns >= 512ULL)
		slot = 9;
	if (ns >= 1024ULL)
		slot = 10;
	if (ns >= 2048ULL)
		slot = 11;
	if (ns >= 4096ULL)
		slot = 12;
	if (ns >= 8192ULL)
		slot = 13;
	if (ns >= 16384ULL)
		slot = 14;
	if (ns >= 32768ULL)
		slot = 15;
	if (ns >= 65536ULL)
		slot = 16;
	if (ns >= 131072ULL)
		slot = 17;
	if (ns >= 262144ULL)
		slot = 18;
	if (ns >= 524288ULL)
		slot = 19;
	if (ns >= 1048576ULL)
		slot = 20;
	if (ns >= 2097152ULL)
		slot = 21;
	if (ns >= 4194304ULL)
		slot = 22;
	if (ns >= 8388608ULL)
		slot = 23;
	if (ns >= 16777216ULL)
		slot = 24;
	if (ns >= 33554432ULL)
		slot = 25;
	if (ns >= 67108864ULL)
		slot = 26;
	if (ns >= 134217728ULL)
		slot = 27;
	if (ns >= 268435456ULL)
		slot = 28;
	if (ns >= 536870912ULL)
		slot = 29;
	if (ns >= 1073741824ULL)
		slot = 30;
	if (ns >= 2147483648ULL)
		slot = 31;
	return slot;
}

static __always_inline __u32 task_live_state(struct task_struct *task, __u32 prev_state)
{
	if (!task)
		return prev_state;
	if (bpf_core_field_exists(task->__state))
		return BPF_CORE_READ(task, __state);
	if (bpf_core_field_exists(task->state))
		return BPF_CORE_READ(task, state);
	return prev_state;
}

static __always_inline int prev_still_runnable(__u64 preempt, __u32 prev_state, struct task_struct *prev)
{
	__u32 live;

	/*
	 * Kernel comment: "Preemption ignores task state, therefore preempted
	 * tasks are always RUNNING". Involuntary switches are identified by
	 * the raw preempt argument, not by the cooked TRACE_EVENT state.
	 */
	if (preempt)
		return 1;
	live = task_live_state(prev, prev_state);
	return live == TASK_RUNNING;
}

static __always_inline void record_runnable(struct task_struct *task, __u32 kind)
{
	__u32 tid;
	__u32 tgid;
	__u64 lifetime;
	struct wait_state *cur;
	struct wait_state next = {};
	struct stats *st;

	if (!task)
		return;
	tid = (__u32)BPF_CORE_READ(task, pid);
	if (tid == 0)
		return;
	tgid = (__u32)BPF_CORE_READ(task, tgid);
	lifetime = task_lifetime_ns(task);
	st = stats_ptr();
	cur = bpf_map_lookup_elem(&task_wait, &tid);
	if (cur) {
		if (cur->lifetime_ns != 0 && lifetime != 0 && cur->lifetime_ns != lifetime) {
			if (st)
				__sync_fetch_and_add(&st->pid_reuse, 1);
			bpf_map_delete_elem(&task_wait, &tid);
		} else {
			if (st)
				__sync_fetch_and_add(&st->duplicate_wakeup, 1);
			return;
		}
	}
	next.ts_ns = bpf_ktime_get_ns();
	next.lifetime_ns = lifetime;
	next.kind = kind;
	next.tgid = tgid;
	if (bpf_map_update_elem(&task_wait, &tid, &next, BPF_ANY) != 0) {
		if (st) {
			__sync_fetch_and_add(&st->dropped, 1);
			__sync_fetch_and_add(&st->insert_fail, 1);
		}
	}
}

static __always_inline void account_latency(struct task_struct *task, struct wait_state *wait)
{
	__u64 cgid;
	__u64 now;
	__u64 delta;
	struct hist *h;
	struct hist zero = {};
	struct stats *st;
	int slot;

	cgid = task_cgroup_id(task);
	now = bpf_ktime_get_ns();
	if (now < wait->ts_ns)
		delta = 0;
	else
		delta = now - wait->ts_ns;

	st = stats_ptr();
	if (cgid == 0) {
		if (st)
			__sync_fetch_and_add(&st->unmatched, 1);
		return;
	}

	h = bpf_map_lookup_elem(&cgroup_hist, &cgid);
	if (!h) {
		if (bpf_map_update_elem(&cgroup_hist, &cgid, &zero, BPF_NOEXIST) != 0) {
			h = bpf_map_lookup_elem(&cgroup_hist, &cgid);
			if (!h) {
				if (st) {
					__sync_fetch_and_add(&st->dropped, 1);
					__sync_fetch_and_add(&st->map_full, 1);
					__sync_fetch_and_add(&st->insert_fail, 1);
				}
				return;
			}
		} else {
			h = bpf_map_lookup_elem(&cgroup_hist, &cgid);
			if (!h) {
				if (st)
					__sync_fetch_and_add(&st->dropped, 1);
				return;
			}
		}
	}

	slot = hist_slot(delta);
	__sync_fetch_and_add(&h->slots[slot], 1);
	__sync_fetch_and_add(&h->events, 1);
	__sync_fetch_and_add(&h->total_ns, delta);
	if (delta > h->max_ns)
		h->max_ns = delta;
	if (wait->kind == WAIT_PREEMPT)
		__sync_fetch_and_add(&h->preempt_events, 1);
	else if (wait->kind == WAIT_NEW)
		__sync_fetch_and_add(&h->new_events, 1);
	else if (wait->kind == WAIT_YIELD)
		__sync_fetch_and_add(&h->yield_events, 1);
	else
		__sync_fetch_and_add(&h->wakeup_events, 1);
}

SEC("tp_btf/sched_wakeup")
int handle_wakeup(__u64 *ctx)
{
	struct task_struct *task = (struct task_struct *)ctx[0];
	struct stats *st;

	if (!task)
		return 0;
	st = stats_ptr();
	if (st)
		__sync_fetch_and_add(&st->wakeup, 1);
	record_runnable(task, WAIT_WAKEUP);
	return 0;
}

SEC("tp_btf/sched_wakeup_new")
int handle_wakeup_new(__u64 *ctx)
{
	struct task_struct *task = (struct task_struct *)ctx[0];
	struct stats *st;

	if (!task)
		return 0;
	st = stats_ptr();
	if (st)
		__sync_fetch_and_add(&st->wakeup_new, 1);
	record_runnable(task, WAIT_NEW);
	return 0;
}

SEC("tp_btf/sched_switch")
int handle_switch(__u64 *ctx)
{
	__u64 preempt = ctx[0];
	struct task_struct *prev = (struct task_struct *)ctx[1];
	struct task_struct *next = (struct task_struct *)ctx[2];
	__u32 prev_state = (__u32)ctx[3];
	__u32 next_tid;
	__u64 next_lifetime;
	struct wait_state *wait;
	struct stats *st;

	st = stats_ptr();
	if (prev) {
		if (prev_still_runnable(preempt, prev_state, prev)) {
			if (preempt) {
				if (st)
					__sync_fetch_and_add(&st->switch_preempt, 1);
				record_runnable(prev, WAIT_PREEMPT);
			} else {
				if (st)
					__sync_fetch_and_add(&st->switch_yield, 1);
				record_runnable(prev, WAIT_YIELD);
			}
		} else if (st) {
			__sync_fetch_and_add(&st->ignored_sleep, 1);
		}
	}

	if (!next)
		return 0;
	next_tid = (__u32)BPF_CORE_READ(next, pid);
	if (next_tid == 0)
		return 0;
	if (st)
		__sync_fetch_and_add(&st->switch_in, 1);

	wait = bpf_map_lookup_elem(&task_wait, &next_tid);
	if (!wait) {
		if (st)
			__sync_fetch_and_add(&st->missing, 1);
		return 0;
	}
	next_lifetime = task_lifetime_ns(next);
	if (wait->lifetime_ns != 0 && next_lifetime != 0 && wait->lifetime_ns != next_lifetime) {
		if (st) {
			__sync_fetch_and_add(&st->pid_reuse, 1);
			__sync_fetch_and_add(&st->identity_mismatch, 1);
			__sync_fetch_and_add(&st->missing, 1);
		}
		bpf_map_delete_elem(&task_wait, &next_tid);
		return 0;
	}
	if (wait->tgid != 0) {
		__u32 next_tgid = (__u32)BPF_CORE_READ(next, tgid);
		if (next_tgid != 0 && wait->tgid != next_tgid) {
			if (st) {
				__sync_fetch_and_add(&st->identity_mismatch, 1);
				__sync_fetch_and_add(&st->missing, 1);
			}
			bpf_map_delete_elem(&task_wait, &next_tid);
			return 0;
		}
	}
	account_latency(next, wait);
	bpf_map_delete_elem(&task_wait, &next_tid);
	return 0;
}

SEC("tp_btf/sched_process_exit")
int handle_exit(__u64 *ctx)
{
	struct task_struct *task = (struct task_struct *)ctx[0];
	__u32 tid;
	struct stats *st;

	if (!task)
		return 0;
	tid = (__u32)BPF_CORE_READ(task, pid);
	st = stats_ptr();
	if (st)
		__sync_fetch_and_add(&st->exit, 1);
	if (tid != 0)
		bpf_map_delete_elem(&task_wait, &tid);
	return 0;
}

char LICENSE[] SEC("license") = "GPL";
