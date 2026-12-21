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
	_, _ = fmt.Fprintf(p.W, "mode=%s dry-run=%v solver=%s headroom=%.2f confidence=%s schedulingComplete=%v\n", mode, plan.DryRun, plan.Solver, plan.Headroom, plan.Confidence, plan.SchedulingComplete)
	if mode != "cost" {
		_, _ = fmt.Fprintf(p.W, "underutilized: %v\n", plan.UnderutilizedNodes)
	}
	if mode != "fragmentation" {
		_, _ = fmt.Fprintf(p.W, "potentially removable: %v\n", plan.RemovableNodes)
		for _, c := range plan.Candidates {
			_, _ = fmt.Fprintf(p.W, "candidate %s removable=%v confidence=%s reclaimCPU=%s reclaimMem=%s\n",
				c.Node, c.Removable, c.Confidence, quantity.FormatCPU(c.ReclaimCPU), quantity.FormatMemory(c.ReclaimMemory))
			for _, r := range c.Reasons {
				_, _ = fmt.Fprintf(p.W, "  reason: %s\n", r)
			}
			for _, pl := range c.Placements {
				_, _ = fmt.Fprintf(p.W, "  place %s %s -> %s (%s)\n", pl.Pod, pl.From, pl.To, pl.Reason)
			}
		}
		for _, c := range plan.Blocked {
			_, _ = fmt.Fprintf(p.W, "blocked %s confidence=%s\n", c.Node, c.Confidence)
			for _, r := range c.Reasons {
				_, _ = fmt.Fprintf(p.W, "  reason: %s\n", r)
			}
		}
	}
	if mode != "cost" {
		for _, n := range plan.Fragmentation {
			_, _ = fmt.Fprintf(p.W, "node %s cpu=%.0f%% mem=%.0f%% strandedCPU=%s strandedMem=%s underutilized=%v\n",
				n.Name, n.CPUUtilization*100, n.MemoryUtilization*100, quantity.FormatCPU(n.StrandedCPUMillis), quantity.FormatMemory(n.StrandedMemoryBytes), n.Underutilized)
		}
	}
	_, _ = fmt.Fprintf(p.W, "reservation reduction CPU %s memory %s\n", quantity.FormatCPU(plan.Cost.ReservationReductionCPUMillis), quantity.FormatMemory(plan.Cost.ReservationReductionMemory))
	_, _ = fmt.Fprintf(p.W, "reclaimable CPU %s memory %s\n", quantity.FormatCPU(plan.Cost.ReclaimableCPUMillis), quantity.FormatMemory(plan.Cost.ReclaimableMemoryBytes))
	_, _ = fmt.Fprintf(p.W, "potentially removable infrastructure CPU %s memory %s\n", quantity.FormatCPU(plan.Cost.RemovableCPUMillis), quantity.FormatMemory(plan.Cost.RemovableMemoryBytes))
	_, _ = fmt.Fprintf(p.W, "realized hourly savings: $%.4f\n", plan.Cost.RealizedHourlySavings)
	if plan.Cost.EstimatedHourlySavings != nil {
		_, _ = fmt.Fprintf(p.W, "estimated hourly savings: $%.4f (not realized)\n", *plan.Cost.EstimatedHourlySavings)
	}
	if plan.Cost.EstimatedMonthlySavings != nil {
		_, _ = fmt.Fprintf(p.W, "estimated monthly savings: $%.4f (not realized)\n", *plan.Cost.EstimatedMonthlySavings)
	}
	for _, n := range plan.Notes {
		_, _ = fmt.Fprintln(p.W, "note:", n)
	}
	for _, n := range plan.Cost.Notes {
		_, _ = fmt.Fprintln(p.W, "cost:", n)
	}
	return nil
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
