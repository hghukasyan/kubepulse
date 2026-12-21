package main

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/kubepulse/kubepulse/internal/config"
	"github.com/kubepulse/kubepulse/internal/demo"
	"github.com/kubepulse/kubepulse/internal/optimization"
	"github.com/kubepulse/kubepulse/internal/pricing"
	"github.com/kubepulse/kubepulse/internal/quantity"
	"github.com/kubepulse/kubepulse/pkg/model"
)

func cmdOptimize(cfg *config.Config) *cobra.Command {
	opts := optimization.DefaultOptions()
	var dryRun bool
	c := &cobra.Command{
		Use:   "optimize",
		Short: "Simulate cluster consolidation and cost impact",
		RunE: func(cmd *cobra.Command, args []string) error {
			if !dryRun {
				return fmt.Errorf("refusing to mutate infrastructure; pass --dry-run")
			}
			return runOptimize(cmd, cfg, opts, nil, "optimize")
		},
	}
	addOptimizeFlags(c, &opts, &dryRun)
	return c
}

func cmdConsolidate(cfg *config.Config) *cobra.Command {
	opts := optimization.DefaultOptions()
	var dryRun bool
	c := &cobra.Command{
		Use:   "consolidate",
		Short: "Simulate which nodes could be consolidated",
		RunE: func(cmd *cobra.Command, args []string) error {
			if !dryRun {
				return fmt.Errorf("refusing to mutate infrastructure; pass --dry-run")
			}
			return runOptimize(cmd, cfg, opts, nil, "consolidate")
		},
	}
	addOptimizeFlags(c, &opts, &dryRun)
	return c
}

func cmdSimulate(cfg *config.Config) *cobra.Command {
	opts := optimization.DefaultOptions()
	var dryRun bool
	c := &cobra.Command{
		Use:   "simulate",
		Short: "Run a read-only scheduling simulation",
	}
	remove := &cobra.Command{
		Use:   "remove-node <name>...",
		Short: "Simulate removing one or more nodes",
		Args:  cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if !dryRun {
				return fmt.Errorf("refusing to mutate infrastructure; pass --dry-run")
			}
			return runOptimize(cmd, cfg, opts, args, "simulate")
		},
	}
	addOptimizeFlags(remove, &opts, &dryRun)
	c.AddCommand(remove)
	return c
}

func cmdCost(cfg *config.Config) *cobra.Command {
	opts := optimization.DefaultOptions()
	var dryRun bool
	c := &cobra.Command{
		Use:   "cost",
		Short: "Estimate reclaimable capacity and financial impact",
		RunE: func(cmd *cobra.Command, args []string) error {
			if !dryRun {
				dryRun = true
			}
			return runOptimize(cmd, cfg, opts, nil, "cost")
		},
	}
	addOptimizeFlags(c, &opts, &dryRun)
	return c
}

func cmdFragmentation(cfg *config.Config) *cobra.Command {
	opts := optimization.DefaultOptions()
	var dryRun bool
	c := &cobra.Command{
		Use:   "fragmentation",
		Short: "Report node utilization and stranded capacity",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runOptimize(cmd, cfg, opts, nil, "fragmentation")
		},
	}
	addOptimizeFlags(c, &opts, &dryRun)
	return c
}

func addOptimizeFlags(c *cobra.Command, opts *optimization.Options, dryRun *bool) {
	c.Flags().BoolVar(dryRun, "dry-run", false, "required for mutation-shaped commands; simulation never writes to the cluster")
	c.Flags().Float64Var(&opts.Headroom, "headroom", opts.Headroom, "fraction of node allocatable reserved as headroom")
	c.Flags().StringVar(&opts.Solver, "solver", opts.Solver, "placement solver: ffd|bfd|cost")
	c.Flags().Float64Var(&opts.UnderutilizedBelow, "underutilized-below", opts.UnderutilizedBelow, "requested/allocatable threshold for underutilized nodes")
}

func runOptimize(cmd *cobra.Command, cfg *config.Config, opts optimization.Options, remove []string, mode string) error {
	snap, err := loadOptimizeSnapshot(cmd, cfg)
	if err != nil {
		return err
	}
	prices, err := pricing.Load(cfg.PricingFile)
	if err != nil {
		return err
	}
	opts.Namespace = cfg.Namespace
	opts.LabelSelector = cfg.LabelSelector
	var plan optimization.Plan
	if len(remove) > 0 {
		plan = optimization.SimulateRemove(snap, prices, opts, remove)
	} else {
		plan = optimization.Analyze(snap, prices, opts)
	}
	p := printer(cfg)
	p.Demo = snap.Demo
	if cfg.Output == "json" {
		return p.JSON(plan)
	}
	if snap.Demo {
		_, _ = fmt.Fprintln(p.W, "DEMO MODE: synthetic fixtures, not live cluster measurements")
	}
	_, _ = fmt.Fprintln(p.W, "read-only simulation; no workloads or nodes are mutated")
	_, _ = fmt.Fprintf(p.W, "solver=%s headroom=%.0f%% confidence=%s schedulingComplete=%v\n", plan.Solver, plan.Headroom*100, plan.Confidence, plan.SchedulingComplete)
	if !plan.SchedulingComplete {
		_, _ = fmt.Fprintln(p.W, "consolidation withheld: scheduling inventory is incomplete")
	}
	if mode != "cost" && len(plan.UnderutilizedNodes) > 0 {
		_, _ = fmt.Fprintf(p.W, "underutilized nodes: %s\n", joinOrNone(plan.UnderutilizedNodes))
	}
	if mode != "fragmentation" {
		if len(plan.RemovableNodes) == 0 {
			_, _ = fmt.Fprintln(p.W, "potentially removable nodes: none")
		} else {
			_, _ = fmt.Fprintf(p.W, "potentially removable nodes: %s\n", joinOrNone(plan.RemovableNodes))
		}
		for _, c := range plan.Candidates {
			_, _ = fmt.Fprintf(p.W, "  %s can drain; reclaim CPU %s memory %s\n",
				c.Node, quantity.FormatCPU(c.ReclaimCPU), quantity.FormatMemory(c.ReclaimMemory))
			for _, r := range c.Reasons {
				_, _ = fmt.Fprintf(p.W, "    %s\n", r)
			}
			for _, pl := range c.Placements {
				_, _ = fmt.Fprintf(p.W, "    move %s from %s to %s\n", pl.Pod, pl.From, pl.To)
			}
		}
		for _, c := range plan.Blocked {
			_, _ = fmt.Fprintf(p.W, "blocked %s:\n", c.Node)
			if len(c.Reasons) == 0 {
				_, _ = fmt.Fprintln(p.W, "    consolidation blocked without a recorded placement")
			}
			for _, r := range c.Reasons {
				_, _ = fmt.Fprintf(p.W, "    %s\n", r)
			}
		}
	}
	if mode == "fragmentation" || mode == "optimize" || mode == "consolidate" {
		for _, n := range plan.Fragmentation {
			_, _ = fmt.Fprintf(p.W, "node %s requested CPU %.0f%% memory %.0f%% stranded CPU %s memory %s\n",
				n.Name, n.CPUUtilization*100, n.MemoryUtilization*100, quantity.FormatCPU(n.StrandedCPUMillis), quantity.FormatMemory(n.StrandedMemoryBytes))
		}
	}
	_, _ = fmt.Fprintf(p.W, "reservation reduction: CPU %s memory %s\n", quantity.FormatCPU(plan.Cost.ReservationReductionCPUMillis), quantity.FormatMemory(plan.Cost.ReservationReductionMemory))
	_, _ = fmt.Fprintf(p.W, "reclaimable after headroom: CPU %s memory %s\n", quantity.FormatCPU(plan.Cost.ReclaimableCPUMillis), quantity.FormatMemory(plan.Cost.ReclaimableMemoryBytes))
	_, _ = fmt.Fprintf(p.W, "potentially removable infrastructure: CPU %s memory %s\n", quantity.FormatCPU(plan.Cost.RemovableCPUMillis), quantity.FormatMemory(plan.Cost.RemovableMemoryBytes))
	_, _ = fmt.Fprintf(p.W, "realized hourly savings: $%.4f\n", plan.Cost.RealizedHourlySavings)
	if plan.Cost.EstimatedHourlySavings != nil {
		_, _ = fmt.Fprintf(p.W, "estimated hourly savings: $%.4f (not realized)\n", *plan.Cost.EstimatedHourlySavings)
	} else if mode == "cost" {
		_, _ = fmt.Fprintln(p.W, "estimated hourly savings: omitted until --pricing is provided")
	}
	if plan.Cost.EstimatedMonthlySavings != nil {
		_, _ = fmt.Fprintf(p.W, "estimated monthly savings: $%.4f (not realized)\n", *plan.Cost.EstimatedMonthlySavings)
	}
	for _, n := range plan.Notes {
		if n == "read-only simulation; no workloads or nodes are mutated" {
			continue
		}
		_, _ = fmt.Fprintln(p.W, "note:", n)
	}
	for _, n := range plan.Cost.Notes {
		_, _ = fmt.Fprintln(p.W, "cost:", n)
	}
	if mode == "cost" {
		_, _ = fmt.Fprintln(p.W, "next: review blocked nodes before treating removable capacity as savings")
	} else {
		_, _ = fmt.Fprintln(p.W, "next: kubepulse cost --pricing pricing.json")
	}
	return nil
}

func joinOrNone(values []string) string {
	if len(values) == 0 {
		return "none"
	}
	out := values[0]
	for _, v := range values[1:] {
		out += ", " + v
	}
	return out
}

func loadOptimizeSnapshot(cmd *cobra.Command, cfg *config.Config) (*model.Snapshot, error) {
	if cfg.Demo {
		return demo.OptimizeSnapshot()
	}
	c := *cfg
	c.Duration = 0
	// Consolidation needs every scheduled pod to compute remaining capacity.
	c.Namespace = ""
	c.LabelSelector = ""
	if c.TelemetryMode == "" || c.TelemetryMode == model.TelemetryAuto {
		c.TelemetryMode = model.TelemetryInventory
	}
	res, err := runSession(cmd, &c)
	if err != nil {
		return nil, err
	}
	return &res.Snapshot, nil
}
