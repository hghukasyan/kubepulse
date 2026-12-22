package main

import (
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"github.com/kubepulse/kubepulse/internal/config"
	"github.com/kubepulse/kubepulse/internal/demo"
	"github.com/kubepulse/kubepulse/internal/plan"
	"github.com/kubepulse/kubepulse/internal/pricing"
	"github.com/kubepulse/kubepulse/internal/recommendation"
	"github.com/kubepulse/kubepulse/internal/scan"
	"github.com/kubepulse/kubepulse/pkg/model"
)

func cmdPlan(cfg *config.Config) *cobra.Command {
	var dryRun bool
	var strategy string
	var policyPath string
	var exportDir string
	var cacheDir string
	var format string

	c := &cobra.Command{
		Use:   "plan",
		Short: "Generate a read-only multi-scenario optimization plan",
		Long:  "Evaluates baseline, consolidation, rightsizing, replacement, and combined scenarios from one immutable snapshot.\nNever applies patches, drains nodes, or provisions cloud resources.",
		RunE: func(cmd *cobra.Command, args []string) error {
			if !dryRun {
				return fmt.Errorf("refusing to mutate infrastructure; pass --dry-run")
			}
			return runPlan(cmd, cfg, strategy, policyPath, exportDir, cacheDir, format)
		},
	}
	c.Flags().BoolVar(&dryRun, "dry-run", false, "required; planning never writes to the cluster")
	c.Flags().StringVar(&strategy, "strategy", string(plan.StrategyBalanced), "conservative|balanced|cost-focused")
	c.Flags().StringVar(&policyPath, "policy", "", "optional policy YAML overlay")
	c.Flags().StringVar(&exportDir, "export", "", "write plan.json, plan.md, and patches to a directory")
	c.Flags().StringVar(&cacheDir, "cache-dir", "", "pricing cache directory")
	c.Flags().StringVar(&format, "format", "", "override output: table|json|markdown")

	validate := &cobra.Command{
		Use:   "validate",
		Short: "Validate an exported plan for expiry and inventory drift",
		RunE: func(cmd *cobra.Command, args []string) error {
			file, _ := cmd.Flags().GetString("file")
			if file == "" {
				return fmt.Errorf("--file is required")
			}
			p, err := plan.LoadPlanJSON(file)
			if err != nil {
				return err
			}
			var snap *model.Snapshot
			if cfg.Demo {
				snap, err = demo.OptimizeSnapshot()
				if err != nil {
					return err
				}
			} else if cfg.SnapshotFile != "" {
				res, err := loadPlanSession(cmd, cfg)
				if err != nil {
					return err
				}
				snap = &res.Snapshot
			}
			rep := plan.Validate(p, snap)
			out := printer(cfg)
			if cfg.Output == "json" {
				return out.JSON(rep)
			}
			status := "OK"
			if !rep.OK {
				status = "FAIL"
			}
			_, _ = fmt.Fprintf(out.W, "plan validate: %s\n", status)
			for _, f := range rep.Findings {
				_, _ = fmt.Fprintln(out.W, "-", f)
			}
			if !rep.OK {
				return fmt.Errorf("plan validation failed")
			}
			return nil
		},
	}
	validate.Flags().String("file", "", "path to exported plan.json")
	_ = validate.MarkFlagRequired("file")
	c.AddCommand(validate)
	return c
}

func runPlan(cmd *cobra.Command, cfg *config.Config, strategy, policyPath, exportDir, cacheDir, format string) error {
	strat := plan.StrategyName(strings.ToLower(strategy))
	switch strat {
	case plan.StrategyConservative, plan.StrategyBalanced, plan.StrategyCostFocused:
	default:
		return fmt.Errorf("unknown strategy %q", strategy)
	}
	pol, err := plan.LoadPolicyYAML(policyPath, strat)
	if err != nil {
		return err
	}

	snap, recs, err := loadPlanInputs(cmd, cfg)
	if err != nil {
		return err
	}
	prices, err := pricing.Load(cfg.PricingFile)
	if err != nil {
		return err
	}
	var catalog *pricing.Catalog
	if cat, ok := loadPricingCatalog(cacheDir, cfg); ok {
		catalog = &cat
	}

	result := plan.Generate(plan.Input{
		Snapshot:        snap,
		Recommendations: recs,
		Prices:          prices,
		Catalog:         catalog,
		Resolve:         pricing.ResolveOptions{Synthetic: snap.Demo},
		Strategy:        strat,
		Policy:          pol,
	})

	if exportDir != "" {
		if err := plan.Export(exportDir, result); err != nil {
			return err
		}
		_, _ = fmt.Fprintf(cmd.OutOrStdout(), "exported plan artifacts to %s\n", exportDir)
	}

	outFmt := cfg.Output
	if format != "" {
		outFmt = format
	}
	p := printer(cfg)
	p.Demo = result.Demo
	switch outFmt {
	case "json":
		return p.JSON(result)
	case "markdown", "md":
		_, _ = fmt.Fprint(p.W, plan.RenderMarkdown(result))
		return nil
	default:
		return printPlanTable(p.W, result)
	}
}

func printPlanTable(w io.Writer, result plan.OptimizationPlan) error {
	if result.Demo {
		_, _ = fmt.Fprintln(w, "DEMO MODE: synthetic fixtures, not live cluster measurements")
	}
	_, _ = fmt.Fprintln(w, "read-only optimization plan; no workloads or infrastructure are mutated")
	_, _ = fmt.Fprintf(w, "strategy=%s digest=%s expires=%s\n", result.Strategy, result.Baseline.SnapshotDigest, result.ExpiresAt.Format("2006-01-02T15:04Z"))
	_, _ = fmt.Fprintf(w, "scenarios evaluated: %d  candidates: %d  replacements tried: %d  duration: %dms\n",
		result.Stats.ScenariosEvaluated, result.Stats.CandidatesConsidered, result.Stats.ReplacementsTried, result.Stats.DurationMillis)

	if result.Selected != nil {
		s := result.Selected
		cur := s.Currency
		if cur == "" {
			cur = "USD"
		}
		_, _ = fmt.Fprintf(w, "\nSelected scenario:         %s\n", s.Kind)
		_, _ = fmt.Fprintf(w, "Current compute cost:       %s/month\n", s.CurrentMonthly.Format(cur))
		_, _ = fmt.Fprintf(w, "Proposed compute cost:      %s/month\n", s.ProposedMonthly.Format(cur))
		_, _ = fmt.Fprintf(w, "Potential savings:          %s/month (%s/year)\n", s.PotentialMonthlySave.Format(cur), s.PotentialAnnualSave.Format(cur))
		_, _ = fmt.Fprintf(w, "Actual realized savings:    %s\n", pricing.Money(0).Format(cur))
		_, _ = fmt.Fprintf(w, "Pricing coverage:           %.0f%%\n", s.PricingCoverage*100)
		_, _ = fmt.Fprintf(w, "Pricing source:             %s\n", s.PricingSource)
		_, _ = fmt.Fprintf(w, "Removable nodes:            %d\n", len(s.RemovableNodes))
		_, _ = fmt.Fprintf(w, "Replaceable nodes:          %d\n", len(s.ReplaceableNodes))
		_, _ = fmt.Fprintf(w, "Cluster modifications:      %s\n", result.ClusterModifications)
		_, _ = fmt.Fprintf(w, "Savings attribution:        consolidation=%s/mo replacement=%s/mo rightsizing=%s/mo\n",
			s.SavingsAttribution.FromConsolidation.MulInt(pricing.HoursPerMonth).Format(cur),
			s.SavingsAttribution.FromReplacement.MulInt(pricing.HoursPerMonth).Format(cur),
			s.SavingsAttribution.FromRightsizing.MulInt(pricing.HoursPerMonth).Format(cur))
	} else {
		_, _ = fmt.Fprintln(w, "\nNo feasible non-baseline plan under policy constraints")
	}

	_, _ = fmt.Fprintln(w, "\nScenario summary:")
	for _, s := range result.Scenarios {
		mark := " "
		if s.Selected {
			mark = "*"
		}
		cur := s.Currency
		if cur == "" {
			cur = "USD"
		}
		_, _ = fmt.Fprintf(w, " %s %-28s feasible=%-5v save/mo=%-10s disruptions=%d nodes=%d\n",
			mark, s.Kind, s.Feasible, s.PotentialMonthlySave.Format(cur), s.DisruptionEstimate, s.RemainingNodeCount)
	}
	if len(result.WorkloadPatches) > 0 {
		accepted := 0
		for _, p := range result.WorkloadPatches {
			if !p.Withheld {
				accepted++
			}
		}
		_, _ = fmt.Fprintf(w, "\nWorkload patches: %d accepted / %d total (controller-level; not applied)\n", accepted, len(result.WorkloadPatches))
	}
	_, _ = fmt.Fprintln(w, "\nImplementation steps:")
	for _, st := range result.Steps {
		_, _ = fmt.Fprintf(w, "  %d. [%s] %s\n", st.Order, st.Action, st.Description)
	}
	for _, n := range result.Notes {
		_, _ = fmt.Fprintln(w, "note:", n)
	}
	for _, r := range result.Risks {
		_, _ = fmt.Fprintln(w, "risk:", r)
	}
	for _, r := range result.Blocked {
		_, _ = fmt.Fprintln(w, "blocked:", r)
	}
	_, _ = fmt.Fprintln(w, "next: kubepulse plan --export ./optimization-plan --dry-run")
	return nil
}

func loadPlanInputs(cmd *cobra.Command, cfg *config.Config) (*model.Snapshot, []model.Recommendation, error) {
	if cfg.Demo {
		opt, err := demo.OptimizeSnapshot()
		if err != nil {
			return nil, nil, err
		}
		recs := []model.Recommendation{}
		if doc, err := demo.Snapshot(); err == nil {
			for _, wl := range doc.Workloads {
				for _, c := range wl.Containers {
					recs = append(recs, recommendation.Recommend(recommendation.Input{
						Workload: wl.Ref,
						Spec:     c,
					}, recommendation.DefaultOptions()))
				}
			}
		}
		if cfg.PricingFile == "" {
			cfg.PricingFile = "examples/pricing.json"
		}
		return opt, recs, nil
	}
	res, err := loadPlanSession(cmd, cfg)
	if err != nil {
		return nil, nil, err
	}
	return &res.Snapshot, res.Recommendations, nil
}

func loadPlanSession(cmd *cobra.Command, cfg *config.Config) (*scan.Result, error) {
	c := *cfg
	c.Duration = 0
	c.Namespace = ""
	c.LabelSelector = ""
	if c.TelemetryMode == "" || c.TelemetryMode == model.TelemetryAuto {
		c.TelemetryMode = model.TelemetryInventory
	}
	return runSession(cmd, &c)
}
