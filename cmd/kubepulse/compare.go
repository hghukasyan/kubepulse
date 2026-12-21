package main

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/kubepulse/kubepulse/internal/config"
	"github.com/kubepulse/kubepulse/internal/optimization"
	"github.com/kubepulse/kubepulse/internal/pricing"
	"github.com/kubepulse/kubepulse/internal/quantity"
)

func cmdCompare(cfg *config.Config) *cobra.Command {
	var dryRun bool
	var cacheDir string
	var cpuCores int
	var memoryMiB int
	var arch string
	var providers []string
	opts := optimization.DefaultOptions()

	c := &cobra.Command{
		Use:   "compare",
		Short: "Compare consolidation plans or equivalent cloud server configs",
		Long:  "Offline informational comparison. Does not migrate workloads or create servers.\nWith --cpu/--memory, compares equivalent instance shapes across cached catalogs.\nOtherwise compares current vs proposed consolidation cost for the cluster inventory.",
		RunE: func(cmd *cobra.Command, args []string) error {
			if !dryRun {
				return fmt.Errorf("refusing to mutate infrastructure; pass --dry-run")
			}
			if cpuCores > 0 || memoryMiB > 0 {
				return runCompareProviders(cmd, cfg, cacheDir, providers, pricing.EquivalentSpec{
					CPUCores:     cpuCores,
					MemoryMiB:    memoryMiB,
					Architecture: arch,
				})
			}
			return runComparePlans(cmd, cfg, opts, cacheDir)
		},
	}
	addOptimizeFlags(c, &opts, &dryRun)
	c.Flags().StringVar(&cacheDir, "cache-dir", "", "pricing cache directory")
	c.Flags().IntVar(&cpuCores, "cpu", 0, "compare equivalent servers with at least this many vCPUs")
	c.Flags().IntVar(&memoryMiB, "memory-mib", 0, "compare equivalent servers with at least this many MiB RAM")
	c.Flags().StringVar(&arch, "arch", "", "preferred architecture (amd64|arm64)")
	c.Flags().StringSliceVar(&providers, "provider", nil, "providers to include in equivalence comparison")
	return c
}

func runCompareProviders(cmd *cobra.Command, cfg *config.Config, cacheDir string, providers []string, spec pricing.EquivalentSpec) error {
	if spec.CPUCores <= 0 || spec.MemoryMiB <= 0 {
		return fmt.Errorf("both --cpu and --memory-mib are required for cross-provider comparison")
	}
	cache := pricing.NewCache(pricing.CacheOptions{Dir: cacheDir})
	if len(providers) == 0 {
		providers = []string{"hetzner", "digitalocean", "manual"}
	}
	cat, _, err := cache.LoadMerged(providers...)
	if err != nil {
		return fmt.Errorf("load pricing cache: %w (run kubepulse pricing update)", err)
	}
	rep := pricing.CompareEquivalents(cat, spec, nil)
	p := printer(cfg)
	if cfg.Output == "json" {
		return p.JSON(rep)
	}
	_, _ = fmt.Fprintln(p.W, "cross-provider comparison (informational; no migration)")
	_, _ = fmt.Fprintf(p.W, "target: %d vCPU / %d MiB", spec.CPUCores, spec.MemoryMiB)
	if spec.Architecture != "" {
		_, _ = fmt.Fprintf(p.W, " arch=%s", spec.Architecture)
	}
	_, _ = fmt.Fprintln(p.W)
	_, _ = fmt.Fprintf(p.W, "%-14s %-18s %-10s %6s %8s %10s %10s %s\n",
		"PROVIDER", "INSTANCE", "REGION", "CPU", "MEM_MiB", "HOURLY", "MONTHLY", "MATCH")
	for _, row := range rep.Rows {
		if row.MatchQuality == "none" {
			_, _ = fmt.Fprintf(p.W, "%-14s %-18s %-10s %6s %8s %10s %10s %s\n",
				row.Provider, "-", "-", "-", "-", "-", "-", row.MatchQuality)
			continue
		}
		_, _ = fmt.Fprintf(p.W, "%-14s %-18s %-10s %6d %8d %10s %10s %s\n",
			row.Provider, row.InstanceType, row.Region, row.CPUCores, row.MemoryMiB,
			row.Hourly.Format(row.Currency), row.Monthly.Format(row.Currency), row.MatchQuality)
	}
	for _, n := range rep.Notes {
		_, _ = fmt.Fprintln(p.W, "note:", n)
	}
	return nil
}

func runComparePlans(cmd *cobra.Command, cfg *config.Config, opts optimization.Options, cacheDir string) error {
	snap, err := loadOptimizeSnapshot(cmd, cfg)
	if err != nil {
		return err
	}
	prices, err := pricing.Load(cfg.PricingFile)
	if err != nil {
		return err
	}
	opts.SnapshotNodes = snap.Nodes
	opts.Namespace = cfg.Namespace
	opts.LabelSelector = cfg.LabelSelector
	if cat, ok := loadPricingCatalog(cacheDir, cfg); ok {
		opts.Catalog = &cat
		if snap.Demo {
			opts.Resolve.Synthetic = true
		}
	}
	plan := optimization.Analyze(snap, prices, opts)
	p := printer(cfg)
	p.Demo = snap.Demo
	if cfg.Output == "json" {
		return p.JSON(plan.Cost)
	}
	if snap.Demo {
		_, _ = fmt.Fprintln(p.W, "DEMO MODE: synthetic fixtures, not live cluster measurements")
	}
	printCostSummary(p.W, plan)
	_, _ = fmt.Fprintf(p.W, "Removable nodes:            %d\n", len(plan.RemovableNodes))
	if len(plan.RemovableNodes) > 0 {
		_, _ = fmt.Fprintf(p.W, "  (%s)\n", strings.Join(plan.RemovableNodes, ", "))
	}
	_, _ = fmt.Fprintf(p.W, "reservation reduction: CPU %s memory %s\n",
		quantity.FormatCPU(plan.Cost.ReservationReductionCPUMillis),
		quantity.FormatMemory(plan.Cost.ReservationReductionMemory))
	for _, n := range plan.Cost.Notes {
		_, _ = fmt.Fprintln(p.W, "note:", n)
	}
	return nil
}

func loadPricingCatalog(cacheDir string, cfg *config.Config) (pricing.Catalog, bool) {
	cache := pricing.NewCache(pricing.CacheOptions{Dir: cacheDir})
	providers := []string{"hetzner", "digitalocean", "manual"}
	cat, _, err := cache.LoadMerged(providers...)
	if err != nil {
		return pricing.Catalog{}, false
	}
	return cat, len(cat.Offers) > 0
}
