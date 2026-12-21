package pricing

import (
	"fmt"
	"strings"

	"github.com/kubepulse/kubepulse/pkg/model"
)

// ResolveOptions controls matching nodes to catalog offers.
type ResolveOptions struct {
	Identify   IdentifyOptions
	Discount   *DiscountModel
	// PreferGross uses gross (VAT-inclusive) prices when both are available.
	PreferGross bool
	Synthetic   bool
}

// ResolvePrices matches cluster nodes to catalog offers and manual overrides.
// Never invents an exact instance price from insufficient metadata.
func ResolvePrices(nodes []model.NodeInventory, catalog Catalog, manual *File, opts ResolveOptions) CostEstimate {
	est := CostEstimate{
		Currency:             catalog.Currency,
		ExcludedFromEstimate: DefaultExcludedFees(),
		ActualRealizedSavings: 0,
		Synthetic:            opts.Synthetic,
		PricingSource:        SourceProviderCatalog,
	}
	if manual != nil && catalog.Currency == "" {
		est.Currency = manual.Currency
	}
	if est.Currency == "" {
		est.Currency = "USD"
	}
	if opts.Discount != nil {
		est.DiscountApplied = opts.Discount
	}
	if manual != nil && len(catalog.Offers) == 0 {
		est.PricingSource = SourceManualFile
	}

	index := indexOffers(catalog.Offers)
	est.TotalNodes = len(nodes)
	var sourceHint PricingSource

	for _, n := range nodes {
		np := resolveNode(n, index, manual, opts)
		est.NodePrices = append(est.NodePrices, np)
		if np.Covered {
			est.PricedNodes++
			est.CurrentHourly = est.CurrentHourly.Add(np.Hourly)
			est.CurrentMonthly = est.CurrentMonthly.Add(np.Monthly)
			if sourceHint == "" {
				sourceHint = np.Source
			}
		}
		est.BillingNotes = appendUnique(est.BillingNotes, np.Notes...)
	}
	if est.TotalNodes > 0 {
		est.PricingCoverage = float64(est.PricedNodes) / float64(est.TotalNodes)
	}
	if sourceHint != "" {
		est.PricingSource = sourceHint
	}
	if opts.Discount != nil {
		est.CurrentHourly = opts.Discount.ApplyHourly(est.CurrentHourly)
		est.CurrentMonthly = opts.Discount.ApplyMonthly(est.CurrentMonthly)
		est.BillingNotes = appendUnique(est.BillingNotes, "user-defined discount applied to catalog estimates")
	}
	est.ProposedHourly = est.CurrentHourly
	est.ProposedMonthly = est.CurrentMonthly
	est.BillingNotes = appendUnique(est.BillingNotes,
		"catalog prices are public list estimates, not the customer's actual cloud bill",
	)
	return est
}

// ApplyRemovals recomputes proposed cost after removing priced nodes.
// Prepaid / non-removable billing stays in the proposed cost because the
// catalog charge does not stop when the node is drained in simulation.
func ApplyRemovals(est CostEstimate, removable []string) CostEstimate {
	remove := map[string]struct{}{}
	for _, n := range removable {
		remove[n] = struct{}{}
	}
	est.ProposedHourly = 0
	est.ProposedMonthly = 0
	var potential Money
	for _, np := range est.NodePrices {
		keep := true
		if _, ok := remove[np.Node]; ok {
			saves := np.Covered && np.Removable && np.Billing != BillingPrepaid
			if saves {
				potential = potential.Add(np.Hourly)
				keep = false
			} else if np.Billing == BillingPrepaid {
				est.BillingNotes = appendUnique(est.BillingNotes, "prepaid node "+np.Node+" does not yield immediate savings when removed")
			} else if np.Covered && !np.Removable {
				est.BillingNotes = appendUnique(est.BillingNotes, "node "+np.Node+" is marked non-removable for billing; proposed cost retains it")
			}
		}
		if keep && np.Covered {
			est.ProposedHourly = est.ProposedHourly.Add(np.Hourly)
			est.ProposedMonthly = est.ProposedMonthly.Add(np.Monthly)
		}
	}
	if est.DiscountApplied != nil {
		est.ProposedHourly = est.DiscountApplied.ApplyHourly(est.ProposedHourly)
		est.ProposedMonthly = est.DiscountApplied.ApplyMonthly(est.ProposedMonthly)
	}
	est.PotentialHourlySavings = potential
	if est.DiscountApplied != nil {
		est.PotentialHourlySavings = est.DiscountApplied.ApplyHourly(potential)
	}
	est.PotentialMonthlySave = est.PotentialHourlySavings.MulInt(HoursPerMonth)
	// Actual realized remains zero until infrastructure is mutated outside simulation.
	est.ActualRealizedSavings = 0
	return est
}

func resolveNode(n model.NodeInventory, index offerIndex, manual *File, opts ResolveOptions) NodePrice {
	id := IdentifyNode(n, opts.Identify)
	np := NodePrice{
		Node:         n.Name,
		Identity:     id,
		ExcludedFees: DefaultExcludedFees(),
		Removable:    true,
	}

	// 1. Explicit per-node manual plan overrides win.
	if manual != nil {
		if plan, ok := manual.NodePlans[n.Name]; ok {
			return fromManualPlan(np, plan, manual.Currency, SourceManualOverride, ConfidenceOverride)
		}
	}

	// 2. Catalog match by provider + instance type (+ region when possible).
	if id.Sufficient {
		if offer, conf, note := index.lookup(id); offer != nil {
			np.Offer = offer
			np.Hourly = offer.HourlyEffective()
			np.Monthly = offer.MonthlyEffective()
			np.Currency = offer.Currency
			np.Billing = offer.Billing
			np.Confidence = conf
			np.Source = offer.Source
			np.Covered = true
			if offer.Removable != nil {
				np.Removable = *offer.Removable
			}
			if note != "" {
				np.Notes = append(np.Notes, note)
			}
			if id.Override {
				np.Confidence = ConfidenceOverride
				np.Source = SourceManualOverride
			}
			return np
		}
		np.Notes = append(np.Notes, fmt.Sprintf("no catalog offer for %s/%s in region %q", id.Provider, id.InstanceType, id.Region))
	} else {
		np.Notes = append(np.Notes, id.Reasons...)
		np.Confidence = ConfidenceNone
	}

	// 3. Manual instance-type plans.
	if manual != nil && id.InstanceType != "" {
		if plan, ok := manual.InstanceTypes[id.InstanceType]; ok {
			return fromManualPlan(np, plan, manual.Currency, SourceManualFile, ConfidenceMedium)
		}
	}

	// 4. Resource-based fallback rates (low confidence; not an exact instance price).
	if manual != nil {
		rate := manual.Default
		if r, ok := manual.Nodes[n.Name]; ok {
			rate = &r
		}
		if rate != nil {
			cpu, mem := int64(0), int64(0)
			if n.Allocatable.CPUMillis != nil {
				cpu = *n.Allocatable.CPUMillis
			}
			if n.Allocatable.MemoryBytes != nil {
				mem = *n.Allocatable.MemoryBytes
			}
			h := MoneyFromFloat(Hourly(*rate, cpu, mem))
			np.Hourly = h
			np.Monthly = h.MulInt(HoursPerMonth)
			np.Currency = manual.Currency
			if np.Currency == "" {
				np.Currency = "USD"
			}
			np.Billing = BillingHourly
			np.Confidence = ConfidenceLow
			np.Source = SourceManualFile
			np.Covered = true
			np.Notes = append(np.Notes, "resource-based rate used; not an exact instance catalog price")
			return np
		}
	}

	np.Confidence = ConfidenceNone
	np.Covered = false
	if len(np.Notes) == 0 {
		np.Notes = append(np.Notes, "insufficient metadata to price node; no silent inference")
	}
	return np
}

func fromManualPlan(np NodePrice, plan NodePlan, currency string, src PricingSource, conf Confidence) NodePrice {
	np.Source = src
	np.Confidence = conf
	np.Currency = currency
	if np.Currency == "" {
		np.Currency = "USD"
	}
	billing := BillingModel(plan.Billing)
	if billing == "" {
		billing = BillingHourly
	}
	np.Billing = billing
	if plan.Removable != nil {
		np.Removable = *plan.Removable
	} else {
		np.Removable = billing != BillingPrepaid
	}
	if plan.Hourly != nil {
		np.Hourly = MoneyFromFloat(*plan.Hourly)
	}
	if plan.Monthly != nil {
		np.Monthly = MoneyFromFloat(*plan.Monthly)
	}
	if np.Hourly == 0 && np.Monthly > 0 {
		np.Hourly = np.Monthly.DivInt(HoursPerMonth)
	}
	if np.Monthly == 0 && np.Hourly > 0 {
		np.Monthly = np.Hourly.MulInt(HoursPerMonth)
	}
	np.Covered = np.Hourly > 0 || np.Monthly > 0
	if billing == BillingPrepaid {
		np.Notes = append(np.Notes, "prepaid capacity; deleting does not immediately save money")
		np.Removable = false
	}
	if billing == BillingMonthly || billing == BillingDedicated {
		np.Notes = append(np.Notes, string(billing)+" billing; savings apply only if the plan can actually be cancelled")
	}
	if billing == BillingSpot {
		np.Notes = append(np.Notes, "spot capacity; estimated savings are interruptible")
	}
	return np
}

type offerIndex struct {
	// key: provider|instance|region
	exact map[string]Offer
	// key: provider|instance
	byType map[string][]Offer
}

func indexOffers(offers []Offer) offerIndex {
	idx := offerIndex{
		exact:  map[string]Offer{},
		byType: map[string][]Offer{},
	}
	for _, o := range offers {
		p := strings.ToLower(o.Provider)
		t := strings.ToLower(o.InstanceType)
		r := strings.ToLower(o.Region)
		idx.exact[p+"|"+t+"|"+r] = o
		idx.byType[p+"|"+t] = append(idx.byType[p+"|"+t], o)
	}
	return idx
}

func (idx offerIndex) lookup(id NodeIdentity) (*Offer, Confidence, string) {
	p := strings.ToLower(id.Provider)
	t := strings.ToLower(id.InstanceType)
	r := strings.ToLower(id.Region)
	if r != "" {
		if o, ok := idx.exact[p+"|"+t+"|"+r]; ok {
			cp := o
			return &cp, ConfidenceExact, ""
		}
	}
	cands := idx.byType[p+"|"+t]
	if len(cands) == 0 {
		return nil, ConfidenceNone, ""
	}
	if r == "" {
		if len(cands) == 1 {
			cp := cands[0]
			return &cp, ConfidenceHigh, "region unspecified; single regional price used"
		}
		// Multiple regions with possibly different prices — refuse silent pick.
		return nil, ConfidenceNone, "instance type found in multiple regions; region required for exact price"
	}
	// Region provided but no exact match: do not silently pick another region.
	return nil, ConfidenceNone, fmt.Sprintf("no price for region %q; refusing to substitute another region", id.Region)
}

func appendUnique(dst []string, vals ...string) []string {
	seen := map[string]struct{}{}
	for _, s := range dst {
		seen[s] = struct{}{}
	}
	for _, s := range vals {
		if s == "" {
			continue
		}
		if _, ok := seen[s]; ok {
			continue
		}
		seen[s] = struct{}{}
		dst = append(dst, s)
	}
	return dst
}

// ValidateCatalog checks schema invariants.
func ValidateCatalog(cat Catalog) []string {
	var problems []string
	if cat.SchemaVersion != 0 && cat.SchemaVersion != CatalogSchemaVersion {
		problems = append(problems, fmt.Sprintf("unexpected schemaVersion %d", cat.SchemaVersion))
	}
	seen := map[string]struct{}{}
	for i, o := range cat.Offers {
		if o.Provider == "" {
			problems = append(problems, fmt.Sprintf("offer[%d]: provider required", i))
		}
		if o.InstanceType == "" {
			problems = append(problems, fmt.Sprintf("offer[%d]: instanceType required", i))
		}
		if o.Currency == "" {
			problems = append(problems, fmt.Sprintf("offer[%d]: currency required", i))
		}
		if o.Hourly <= 0 && o.Monthly <= 0 {
			problems = append(problems, fmt.Sprintf("offer[%d]: hourly or monthly price required", i))
		}
		key := strings.ToLower(o.Provider + "|" + o.InstanceType + "|" + o.Region)
		if _, ok := seen[key]; ok {
			problems = append(problems, "duplicate offer "+key)
		}
		seen[key] = struct{}{}
	}
	return problems
}
