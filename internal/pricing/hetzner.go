package pricing

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"
)

const hetznerAPI = "https://api.hetzner.cloud/v1"

// HetznerOptions configures the Hetzner Cloud pricing provider.
type HetznerOptions struct {
	Token   string
	BaseURL string
	HTTP    HTTPOptions
	// FixturePath loads a recorded API response instead of calling the network.
	FixturePath string
	// UseGross prefers VAT-inclusive prices from the Hetzner catalog.
	UseGross bool
}

// Hetzner implements Provider using the official Hetzner Cloud API
// (GET /v1/server_types), which embeds per-location prices.
type Hetzner struct {
	opts   HetznerOptions
	client *HTTPClient
}

func NewHetzner(opts HetznerOptions) *Hetzner {
	if opts.Token == "" {
		opts.Token = os.Getenv("HCLOUD_TOKEN")
	}
	if opts.BaseURL == "" {
		opts.BaseURL = hetznerAPI
	}
	return &Hetzner{opts: opts, client: NewHTTPClient(opts.HTTP)}
}

func (h *Hetzner) Name() string { return "hetzner" }

func (h *Hetzner) Fetch(ctx context.Context) (Catalog, error) {
	body, err := h.loadBody(ctx)
	if err != nil {
		return Catalog{}, err
	}
	return ParseHetznerServerTypes(body, h.opts.UseGross)
}

func (h *Hetzner) loadBody(ctx context.Context) ([]byte, error) {
	if h.opts.FixturePath != "" {
		return os.ReadFile(h.opts.FixturePath)
	}
	if h.opts.Token == "" {
		return nil, fmt.Errorf("hetzner: set HCLOUD_TOKEN or provide a fixture; refusing unauthenticated live call")
	}
	url := strings.TrimRight(h.opts.BaseURL, "/") + "/server_types?per_page=50"
	return h.client.GetJSON(ctx, url, h.opts.Token)
}

// hetznerServerTypesResponse mirrors the documented Hetzner Cloud API schema.
type hetznerServerTypesResponse struct {
	ServerTypes []hetznerServerType `json:"server_types"`
}

type hetznerServerType struct {
	ID           int64               `json:"id"`
	Name         string              `json:"name"`
	Description  string              `json:"description"`
	Cores        int                 `json:"cores"`
	Memory       float64             `json:"memory"` // GB
	Disk         float64             `json:"disk"`
	Architecture string              `json:"architecture"`
	CPUType      string              `json:"cpu_type"`
	Prices       []hetznerTypePrice  `json:"prices"`
}

type hetznerTypePrice struct {
	Location     string        `json:"location"`
	PriceHourly  hetznerAmount `json:"price_hourly"`
	PriceMonthly hetznerAmount `json:"price_monthly"`
}

type hetznerAmount struct {
	Net   string `json:"net"`
	Gross string `json:"gross"`
}

// ParseHetznerServerTypes converts an official API payload into Offers.
func ParseHetznerServerTypes(body []byte, useGross bool) (Catalog, error) {
	var resp hetznerServerTypesResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return Catalog{}, fmt.Errorf("hetzner: parse server_types: %w", err)
	}
	now := time.Now().UTC()
	cat := Catalog{
		SchemaVersion: CatalogSchemaVersion,
		UpdatedAt:     now,
		Currency:      "EUR",
		Sources:       []string{"hetzner"},
		Notes: []string{
			"Hetzner Cloud public catalog (server_types); currency follows project (EUR typical)",
			"compute catalog only; storage, traffic overage, and taxes may differ",
		},
	}
	for _, st := range resp.ServerTypes {
		arch := normalizeArch(st.Architecture)
		memMiB := int(st.Memory * 1024)
		for _, pr := range st.Prices {
			hourlyStr := pr.PriceHourly.Net
			monthlyStr := pr.PriceMonthly.Net
			if useGross {
				hourlyStr = pr.PriceHourly.Gross
				monthlyStr = pr.PriceMonthly.Gross
			}
			hourly, err := ParseMoney(hourlyStr)
			if err != nil {
				continue
			}
			monthly, err := ParseMoney(monthlyStr)
			if err != nil {
				monthly = hourly.MulInt(HoursPerMonth)
			}
			cat.Offers = append(cat.Offers, Offer{
				Provider:     "hetzner",
				InstanceType: st.Name,
				Region:       pr.Location,
				CPUCores:     st.Cores,
				MemoryMiB:    memMiB,
				Architecture: arch,
				Hourly:       hourly,
				Monthly:      monthly,
				Currency:     "EUR",
				Billing:      BillingHourly,
				Source:       SourceProviderCatalog,
				RetrievedAt:  now,
				Confidence:   ConfidenceExact,
				CPUClass:     st.CPUType,
				Description:  st.Description,
			})
		}
	}
	if len(cat.Offers) == 0 {
		return cat, fmt.Errorf("hetzner: no server type prices parsed")
	}
	return cat, nil
}

func normalizeArch(a string) string {
	switch strings.ToLower(a) {
	case "x86", "amd64", "x86_64":
		return "amd64"
	case "arm", "arm64", "aarch64":
		return "arm64"
	default:
		return strings.ToLower(a)
	}
}
