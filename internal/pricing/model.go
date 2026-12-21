package pricing

import "time"

// BillingModel describes how a node or offer is billed.
type BillingModel string

const (
	BillingHourly    BillingModel = "hourly"
	BillingMonthly   BillingModel = "monthly"
	BillingDedicated BillingModel = "dedicated"
	BillingSpot      BillingModel = "spot"
	BillingPrepaid   BillingModel = "prepaid"
)

// Confidence is how sure we are that an offer matches a node.
type Confidence string

const (
	ConfidenceExact    Confidence = "exact"    // instance type + region matched
	ConfidenceHigh     Confidence = "high"     // instance type matched; region defaulted
	ConfidenceMedium   Confidence = "medium"   // override or partial metadata
	ConfidenceLow      Confidence = "low"      // resource-based fallback rate
	ConfidenceNone     Confidence = "none"     // insufficient metadata; no price
	ConfidenceOverride Confidence = "override" // explicit user override
)

// PricingSource identifies where a price came from.
type PricingSource string

const (
	SourceProviderCatalog PricingSource = "provider_catalog"
	SourceManualFile      PricingSource = "manual_file"
	SourceManualOverride  PricingSource = "manual_override"
	SourceCache           PricingSource = "cache"
	SourceSynthetic       PricingSource = "synthetic"
)

// Offer is a normalized cloud instance price.
type Offer struct {
	Provider       string        `json:"provider"`
	InstanceType   string        `json:"instanceType"`
	Region         string        `json:"region"`
	CPUCores       int           `json:"cpuCores"`
	MemoryMiB      int           `json:"memoryMiB"`
	Architecture   string        `json:"architecture,omitempty"`
	Hourly         Money         `json:"hourlyMicros"`
	Monthly        Money         `json:"monthlyMicros"`
	Currency       string        `json:"currency"`
	Billing        BillingModel  `json:"billing"`
	Source         PricingSource `json:"source"`
	RetrievedAt    time.Time     `json:"retrievedAt"`
	Confidence     Confidence    `json:"confidence"`
	CPUClass       string        `json:"cpuClass,omitempty"`
	Description    string        `json:"description,omitempty"`
	Removable      *bool         `json:"removable,omitempty"`
	Notes          []string      `json:"notes,omitempty"`
}

// HourlyEffective returns the effective hourly rate, deriving from monthly when needed.
func (o Offer) HourlyEffective() Money {
	if o.Hourly > 0 {
		return o.Hourly
	}
	if o.Monthly > 0 {
		return o.Monthly.DivInt(HoursPerMonth)
	}
	return 0
}

// MonthlyEffective returns the effective monthly rate.
func (o Offer) MonthlyEffective() Money {
	if o.Monthly > 0 {
		return o.Monthly
	}
	if o.Hourly > 0 {
		return o.Hourly.MulInt(HoursPerMonth)
	}
	return 0
}

// Catalog is a normalized set of offers from one or more providers.
type Catalog struct {
	SchemaVersion int       `json:"schemaVersion"`
	UpdatedAt     time.Time `json:"updatedAt"`
	Currency      string    `json:"currency,omitempty"`
	Offers        []Offer   `json:"offers"`
	Sources       []string  `json:"sources,omitempty"`
	Notes         []string  `json:"notes,omitempty"`
}

const CatalogSchemaVersion = 1

// NodePrice is the resolved price for one cluster node.
type NodePrice struct {
	Node         string        `json:"node"`
	Offer        *Offer        `json:"offer,omitempty"`
	Hourly       Money         `json:"hourlyMicros"`
	Monthly      Money         `json:"monthlyMicros"`
	Currency     string        `json:"currency,omitempty"`
	Confidence   Confidence    `json:"confidence"`
	Source       PricingSource `json:"source,omitempty"`
	Covered      bool          `json:"covered"`
	Billing      BillingModel  `json:"billing,omitempty"`
	Removable    bool          `json:"removable"`
	Identity     NodeIdentity  `json:"identity"`
	Notes        []string      `json:"notes,omitempty"`
	ExcludedFees []string      `json:"excludedFees,omitempty"`
}

// CostEstimate separates catalog estimates from realized bill impact.
type CostEstimate struct {
	Currency               string         `json:"currency,omitempty"`
	CurrentHourly          Money          `json:"currentHourlyMicros"`
	CurrentMonthly         Money          `json:"currentMonthlyMicros"`
	ProposedHourly         Money          `json:"proposedHourlyMicros"`
	ProposedMonthly        Money          `json:"proposedMonthlyMicros"`
	PotentialHourlySavings Money          `json:"potentialHourlySavingsMicros"`
	PotentialMonthlySave   Money          `json:"potentialMonthlySavingsMicros"`
	ActualRealizedSavings  Money          `json:"actualRealizedSavingsMicros"`
	PricingCoverage        float64        `json:"pricingCoverage"`
	PricedNodes            int            `json:"pricedNodes"`
	TotalNodes             int            `json:"totalNodes"`
	PricingSource          PricingSource  `json:"pricingSource,omitempty"`
	BillingNotes           []string       `json:"billingNotes,omitempty"`
	ExcludedFromEstimate   []string       `json:"excludedFromEstimate,omitempty"`
	NodePrices             []NodePrice    `json:"nodePrices,omitempty"`
	DiscountApplied        *DiscountModel `json:"discountApplied,omitempty"`
	Synthetic              bool           `json:"synthetic,omitempty"`
}

// DiscountModel is a user-defined adjustment on catalog prices.
type DiscountModel struct {
	PercentOff float64 `json:"percentOff,omitempty"` // 0-100
	CapMonthly Money   `json:"capMonthlyMicros,omitempty"`
	Note       string  `json:"note,omitempty"`
}

func (d DiscountModel) ApplyHourly(h Money) Money {
	if d.PercentOff > 0 && d.PercentOff <= 100 {
		h = Money(float64(h) * (1 - d.PercentOff/100))
	}
	return h
}

func (d DiscountModel) ApplyMonthly(m Money) Money {
	m = d.ApplyHourly(m) // percent applies equally
	if d.CapMonthly > 0 && m > d.CapMonthly {
		return d.CapMonthly
	}
	return m
}

// DefaultExcludedFees lists costs never implied by compute catalog prices.
func DefaultExcludedFees() []string {
	return []string{
		"storage (block volumes, object storage, local disk upgrades)",
		"networking (egress, load balancers, floating IPs)",
		"taxes and VAT beyond catalog net/gross choice",
		"managed service fees (control plane, databases, registries)",
		"negotiated enterprise discounts not supplied by the user",
	}
}
