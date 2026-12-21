package pricing

import (
	"fmt"
	"sort"
	"strings"
)

// EquivalentSpec describes a server shape for offline cross-provider comparison.
type EquivalentSpec struct {
	CPUCores     int
	MemoryMiB    int
	Architecture string
	CPUClass     string // optional hint: shared|dedicated|cpu-optimized
}

// ComparisonRow is one provider's closest matching offer.
type ComparisonRow struct {
	Provider     string       `json:"provider"`
	InstanceType string       `json:"instanceType"`
	Region       string       `json:"region,omitempty"`
	CPUCores     int          `json:"cpuCores"`
	MemoryMiB    int          `json:"memoryMiB"`
	Architecture string       `json:"architecture,omitempty"`
	Hourly       Money        `json:"hourlyMicros"`
	Monthly      Money        `json:"monthlyMicros"`
	Currency     string       `json:"currency"`
	Billing      BillingModel `json:"billing"`
	MatchQuality string       `json:"matchQuality"` // exact|capacity|architecture-diff|none
	Notes        []string     `json:"notes,omitempty"`
}

// ComparisonReport is an informational offline comparison. It never migrates workloads.
type ComparisonReport struct {
	Spec          EquivalentSpec  `json:"spec"`
	Rows          []ComparisonRow `json:"rows"`
	Notes         []string        `json:"notes"`
	MixedCurrency bool            `json:"mixedCurrency"`
}

// CompareEquivalents finds capacity-similar offers across providers in a catalog.
// Currencies are never mixed into a single ranking without an explicit Conversion.
func CompareEquivalents(catalog Catalog, spec EquivalentSpec, convert *Conversion) ComparisonReport {
	rep := ComparisonReport{
		Spec: spec,
		Notes: []string{
			"informational comparison only; no workloads are migrated and no servers are created",
			"match quality accounts for CPU, memory, architecture, and billing differences",
			"public catalog prices are not the customer's actual bill",
		},
	}
	if spec.CPUCores <= 0 || spec.MemoryMiB <= 0 {
		rep.Notes = append(rep.Notes, "CPU and memory are required for equivalence matching")
		return rep
	}

	byProvider := map[string][]Offer{}
	currencies := map[string]struct{}{}
	for _, o := range catalog.Offers {
		byProvider[strings.ToLower(o.Provider)] = append(byProvider[strings.ToLower(o.Provider)], o)
		currencies[strings.ToUpper(o.Currency)] = struct{}{}
	}
	if len(currencies) > 1 {
		rep.MixedCurrency = true
		rep.Notes = append(rep.Notes, "multiple currencies present; rows keep native currency unless conversion is supplied")
	}

	providers := make([]string, 0, len(byProvider))
	for p := range byProvider {
		providers = append(providers, p)
	}
	sort.Strings(providers)

	for _, p := range providers {
		row := bestMatch(byProvider[p], spec, convert)
		row.Provider = p
		rep.Rows = append(rep.Rows, row)
	}

	sort.SliceStable(rep.Rows, func(i, j int) bool {
		if rep.Rows[i].MatchQuality == "none" && rep.Rows[j].MatchQuality != "none" {
			return false
		}
		if rep.Rows[j].MatchQuality == "none" && rep.Rows[i].MatchQuality != "none" {
			return true
		}
		// Prefer same-currency lower monthly when comparable.
		if !rep.MixedCurrency || (convert != nil && convert.To != "") {
			if rep.Rows[i].Monthly != rep.Rows[j].Monthly {
				return rep.Rows[i].Monthly < rep.Rows[j].Monthly
			}
		}
		return rep.Rows[i].Provider < rep.Rows[j].Provider
	})
	return rep
}

func bestMatch(offers []Offer, spec EquivalentSpec, convert *Conversion) ComparisonRow {
	best := ComparisonRow{MatchQuality: "none", Notes: []string{"no capacity-equivalent offer"}}
	bestScore := -1
	for _, o := range offers {
		if o.CPUCores < spec.CPUCores || o.MemoryMiB < spec.MemoryMiB {
			continue
		}
		score := 1000
		notes := []string{}
		quality := "capacity"
		if o.CPUCores == spec.CPUCores && o.MemoryMiB == spec.MemoryMiB {
			score += 500
			quality = "exact"
		} else {
			// Prefer closer sizes (less overprovision).
			score -= (o.CPUCores - spec.CPUCores) * 10
			score -= (o.MemoryMiB - spec.MemoryMiB) / 128
			notes = append(notes, fmt.Sprintf("capacity meets or exceeds %d vCPU / %d MiB", spec.CPUCores, spec.MemoryMiB))
		}
		arch := normalizeArch(o.Architecture)
		want := normalizeArch(spec.Architecture)
		if want != "" && arch != "" && arch != want {
			score -= 200
			quality = "architecture-diff"
			notes = append(notes, fmt.Sprintf("architecture %s differs from requested %s", arch, want))
		}
		if spec.CPUClass != "" && o.CPUClass != "" && !strings.EqualFold(spec.CPUClass, o.CPUClass) {
			score -= 50
			notes = append(notes, "CPU class differs: "+o.CPUClass)
		}
		if o.Billing == BillingSpot {
			score -= 80
			notes = append(notes, "spot billing; not directly comparable to on-demand")
		}
		hourly := o.HourlyEffective()
		monthly := o.MonthlyEffective()
		currency := o.Currency
		if convert != nil && convert.From != "" && !SameCurrency(currency, convert.To) {
			if SameCurrency(currency, convert.From) {
				if h, err := convert.Apply(hourly); err == nil {
					hourly = h
				}
				if m, err := convert.Apply(monthly); err == nil {
					monthly = m
				}
				currency = convert.To
				notes = append(notes, "currency converted with user-supplied rate")
			} else {
				notes = append(notes, "offer currency does not match conversion from="+convert.From)
			}
		}
		if score > bestScore {
			bestScore = score
			best = ComparisonRow{
				InstanceType: o.InstanceType,
				Region:       o.Region,
				CPUCores:     o.CPUCores,
				MemoryMiB:    o.MemoryMiB,
				Architecture: arch,
				Hourly:       hourly,
				Monthly:      monthly,
				Currency:     currency,
				Billing:      o.Billing,
				MatchQuality: quality,
				Notes:        notes,
			}
		}
	}
	return best
}
