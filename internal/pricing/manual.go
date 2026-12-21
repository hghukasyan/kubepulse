package pricing

import (
	"context"
	"fmt"
	"time"
)

// Manual adapts a user-provided pricing File into Catalog offers.
type Manual struct {
	Path string
	File *File
}

func NewManual(path string) *Manual {
	return &Manual{Path: path}
}

func (m *Manual) Name() string { return "manual" }

func (m *Manual) Fetch(ctx context.Context) (Catalog, error) {
	_ = ctx
	f := m.File
	var err error
	if f == nil {
		if m.Path == "" {
			return Catalog{}, fmt.Errorf("manual: no pricing file configured")
		}
		f, err = Load(m.Path)
		if err != nil {
			return Catalog{}, err
		}
		if f == nil {
			return Catalog{}, fmt.Errorf("manual: empty pricing path")
		}
	}
	return CatalogFromFile(f)
}

// CatalogFromFile converts legacy/manual pricing JSON into normalized Offers.
func CatalogFromFile(f *File) (Catalog, error) {
	if f == nil {
		return Catalog{}, fmt.Errorf("manual: nil pricing file")
	}
	now := time.Now().UTC()
	currency := f.Currency
	if currency == "" {
		currency = "USD"
	}
	cat := Catalog{
		SchemaVersion: CatalogSchemaVersion,
		UpdatedAt:     now,
		Currency:      currency,
		Sources:       []string{"manual"},
		Notes: []string{
			"manual pricing configuration; not a live provider catalog",
		},
	}
	for name, plan := range f.InstanceTypes {
		o := offerFromPlan("manual", name, "", plan, currency, now)
		cat.Offers = append(cat.Offers, o)
	}
	// NodePlans stay as node-level overrides during ResolvePrices; they are not
	// generic catalog offers unless they look like instance types.
	for name, plan := range f.NodePlans {
		if _, exists := f.InstanceTypes[name]; exists {
			continue
		}
		// Keep node-named plans out of the cross-provider catalog index.
		_ = plan
		_ = name
	}
	return cat, nil
}

func offerFromPlan(provider, instance, region string, plan NodePlan, currency string, now time.Time) Offer {
	billing := BillingModel(plan.Billing)
	if billing == "" {
		billing = BillingHourly
	}
	o := Offer{
		Provider:     provider,
		InstanceType: instance,
		Region:       region,
		Currency:     currency,
		Billing:      billing,
		Source:       SourceManualFile,
		RetrievedAt:  now,
		Confidence:   ConfidenceMedium,
		Removable:    plan.Removable,
	}
	if plan.Hourly != nil {
		o.Hourly = MoneyFromFloat(*plan.Hourly)
	}
	if plan.Monthly != nil {
		o.Monthly = MoneyFromFloat(*plan.Monthly)
	}
	return o
}
