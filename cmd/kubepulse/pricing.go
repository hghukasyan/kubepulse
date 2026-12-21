package main

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/kubepulse/kubepulse/internal/config"
	"github.com/kubepulse/kubepulse/internal/pricing"
)

func cmdPricing(cfg *config.Config) *cobra.Command {
	c := &cobra.Command{
		Use:   "pricing",
		Short: "Manage cloud pricing catalogs (read-only)",
	}
	c.AddCommand(cmdPricingUpdate(cfg))
	c.AddCommand(cmdPricingList(cfg))
	return c
}

func cmdPricingUpdate(cfg *config.Config) *cobra.Command {
	var providers []string
	var cacheDir string
	var fixtureHetzner string
	var fixtureDO string
	c := &cobra.Command{
		Use:   "update",
		Short: "Fetch provider pricing catalogs into the local cache",
		Long:  "Fetches official provider catalogs (Hetzner Cloud, DigitalOcean) or loads fixtures.\nNever sends Kubernetes workload data. Tokens are read from the environment and never logged.",
		RunE: func(cmd *cobra.Command, args []string) error {
			cache := pricing.NewCache(pricing.CacheOptions{Dir: cacheDir})
			reg := pricing.DefaultRegistry(pricing.ProviderOptions{
				Hetzner:      pricing.HetznerOptions{FixturePath: fixtureHetzner},
				DigitalOcean: pricing.DigitalOceanOptions{FixturePath: fixtureDO},
				ManualPath:   cfg.PricingFile,
			})
			if len(providers) == 0 {
				providers = []string{"hetzner", "digitalocean"}
				if cfg.PricingFile != "" {
					providers = append(providers, "manual")
				}
			}
			ctx, cancel := context.WithTimeout(cmd.Context(), 60*time.Second)
			defer cancel()
			var updated int
			for _, name := range providers {
				name = strings.ToLower(strings.TrimSpace(name))
				if name == "all" {
					continue
				}
				p, ok := reg.Get(name)
				if !ok {
					return fmt.Errorf("unknown provider %q (supported: %s)", name, strings.Join(reg.Names(), ", "))
				}
				cat, err := p.Fetch(ctx)
				if err != nil {
					_, _ = fmt.Fprintf(os.Stderr, "pricing update %s: %v\n", name, err)
					continue
				}
				if problems := pricing.ValidateCatalog(cat); len(problems) > 0 {
					return fmt.Errorf("pricing schema validation failed for %s: %v", name, problems)
				}
				if err := cache.Save(name, cat); err != nil {
					return err
				}
				_, _ = fmt.Fprintf(cmd.OutOrStdout(), "updated %s: %d offers -> %s\n", name, len(cat.Offers), cache.Path(name))
				updated++
			}
			if updated == 0 {
				return fmt.Errorf("no providers updated; set HCLOUD_TOKEN / DIGITALOCEAN_TOKEN or pass --fixture-*")
			}
			return nil
		},
	}
	c.Flags().StringSliceVar(&providers, "provider", nil, "providers to update (hetzner,digitalocean,manual)")
	c.Flags().StringVar(&cacheDir, "cache-dir", "", "pricing cache directory (default: ~/.cache/kubepulse/pricing)")
	c.Flags().StringVar(&fixtureHetzner, "fixture-hetzner", "", "Hetzner server_types API fixture (CI / offline)")
	c.Flags().StringVar(&fixtureDO, "fixture-digitalocean", "", "DigitalOcean sizes API fixture (CI / offline)")
	return c
}

func cmdPricingList(cfg *config.Config) *cobra.Command {
	var providers []string
	var cacheDir string
	var limit int
	c := &cobra.Command{
		Use:   "list",
		Short: "List cached pricing offers",
		RunE: func(cmd *cobra.Command, args []string) error {
			cache := pricing.NewCache(pricing.CacheOptions{Dir: cacheDir})
			if len(providers) == 0 {
				providers = []string{"hetzner", "digitalocean", "manual"}
			}
			cat, metas, err := cache.LoadMerged(providers...)
			if err != nil && len(cat.Offers) == 0 {
				return fmt.Errorf("no cached catalogs; run: kubepulse pricing update (%v)", err)
			}
			p := printer(cfg)
			if cfg.Output == "json" {
				return p.JSON(map[string]any{
					"catalog": cat,
					"cache":   metas,
				})
			}
			for _, m := range metas {
				stale := ""
				if m.Stale {
					stale = " STALE"
				}
				if m.OfferCount == 0 && m.UpdatedAt.IsZero() {
					_, _ = fmt.Fprintf(p.W, "cache %s: missing\n", m.Provider)
					continue
				}
				_, _ = fmt.Fprintf(p.W, "cache %s: %d offers updated=%s age=%s%s\n",
					m.Provider, m.OfferCount, m.UpdatedAt.Format(time.RFC3339), m.Age.Round(time.Minute), stale)
			}
			_, _ = fmt.Fprintf(p.W, "%-14s %-18s %-10s %6s %8s %10s %10s %s\n",
				"PROVIDER", "INSTANCE", "REGION", "CPU", "MEM_MiB", "HOURLY", "MONTHLY", "ARCH")
			n := 0
			for _, o := range cat.Offers {
				if limit > 0 && n >= limit {
					_, _ = fmt.Fprintf(p.W, "... %d more offers (use -o json or raise --limit)\n", len(cat.Offers)-n)
					break
				}
				_, _ = fmt.Fprintf(p.W, "%-14s %-18s %-10s %6d %8d %10s %10s %s\n",
					o.Provider, o.InstanceType, o.Region, o.CPUCores, o.MemoryMiB,
					o.HourlyEffective().Format(o.Currency), o.MonthlyEffective().Format(o.Currency), o.Architecture)
				n++
			}
			for _, note := range cat.Notes {
				_, _ = fmt.Fprintln(p.W, "note:", note)
			}
			return nil
		},
	}
	c.Flags().StringSliceVar(&providers, "provider", nil, "providers to list")
	c.Flags().StringVar(&cacheDir, "cache-dir", "", "pricing cache directory")
	c.Flags().IntVar(&limit, "limit", 40, "max offers to print in table mode")
	return c
}
