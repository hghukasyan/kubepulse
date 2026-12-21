package pricing

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"
)

const digitalOceanAPI = "https://api.digitalocean.com/v2"

// DigitalOceanOptions configures the DigitalOcean sizes provider.
type DigitalOceanOptions struct {
	Token       string
	BaseURL     string
	HTTP        HTTPOptions
	FixturePath string
}

// DigitalOcean implements Provider using GET /v2/sizes from the official API.
type DigitalOcean struct {
	opts   DigitalOceanOptions
	client *HTTPClient
}

func NewDigitalOcean(opts DigitalOceanOptions) *DigitalOcean {
	if opts.Token == "" {
		opts.Token = os.Getenv("DIGITALOCEAN_TOKEN")
		if opts.Token == "" {
			opts.Token = os.Getenv("DO_TOKEN")
		}
	}
	if opts.BaseURL == "" {
		opts.BaseURL = digitalOceanAPI
	}
	return &DigitalOcean{opts: opts, client: NewHTTPClient(opts.HTTP)}
}

func (d *DigitalOcean) Name() string { return "digitalocean" }

func (d *DigitalOcean) Fetch(ctx context.Context) (Catalog, error) {
	body, err := d.loadBody(ctx)
	if err != nil {
		return Catalog{}, err
	}
	return ParseDigitalOceanSizes(body)
}

func (d *DigitalOcean) loadBody(ctx context.Context) ([]byte, error) {
	if d.opts.FixturePath != "" {
		return os.ReadFile(d.opts.FixturePath)
	}
	if d.opts.Token == "" {
		return nil, fmt.Errorf("digitalocean: set DIGITALOCEAN_TOKEN or provide a fixture; refusing unauthenticated live call")
	}
	// Paginate; fixture mode returns a single page.
	var all doSizesResponse
	page := 1
	for {
		url := fmt.Sprintf("%s/sizes?per_page=200&page=%d", strings.TrimRight(d.opts.BaseURL, "/"), page)
		body, err := d.client.GetJSON(ctx, url, d.opts.Token)
		if err != nil {
			return nil, err
		}
		var resp doSizesResponse
		if err := json.Unmarshal(body, &resp); err != nil {
			return nil, fmt.Errorf("digitalocean: parse sizes page %d: %w", page, err)
		}
		all.Sizes = append(all.Sizes, resp.Sizes...)
		if resp.Links.Pages.Next == "" || len(resp.Sizes) == 0 {
			break
		}
		page++
		if page > 20 {
			break
		}
	}
	return json.Marshal(all)
}

type doSizesResponse struct {
	Sizes []doSize `json:"sizes"`
	Links struct {
		Pages struct {
			Next string `json:"next"`
		} `json:"pages"`
	} `json:"links"`
}

type doSize struct {
	Slug         string   `json:"slug"`
	Memory       int      `json:"memory"` // MiB
	VCPUs        int      `json:"vcpus"`
	Disk         int      `json:"disk"`
	Transfer     float64  `json:"transfer"`
	PriceMonthly float64  `json:"price_monthly"`
	PriceHourly  float64  `json:"price_hourly"`
	Regions      []string `json:"regions"`
	Available    bool     `json:"available"`
	Description  string   `json:"description"`
}

// ParseDigitalOceanSizes converts an official /v2/sizes payload into Offers.
func ParseDigitalOceanSizes(body []byte) (Catalog, error) {
	var resp doSizesResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return Catalog{}, fmt.Errorf("digitalocean: parse sizes: %w", err)
	}
	now := time.Now().UTC()
	cat := Catalog{
		SchemaVersion: CatalogSchemaVersion,
		UpdatedAt:     now,
		Currency:      "USD",
		Sources:       []string{"digitalocean"},
		Notes: []string{
			"DigitalOcean public Droplet sizes catalog",
			"compute catalog only; volumes, bandwidth overage, and taxes excluded",
		},
	}
	for _, s := range resp.Sizes {
		if !s.Available && len(s.Regions) == 0 {
			continue
		}
		hourly := MoneyFromFloat(s.PriceHourly)
		monthly := MoneyFromFloat(s.PriceMonthly)
		arch := "amd64"
		if strings.Contains(strings.ToLower(s.Slug), "amd") {
			arch = "amd64"
		}
		regions := s.Regions
		if len(regions) == 0 {
			regions = []string{""}
		}
		for _, region := range regions {
			cat.Offers = append(cat.Offers, Offer{
				Provider:     "digitalocean",
				InstanceType: s.Slug,
				Region:       region,
				CPUCores:     s.VCPUs,
				MemoryMiB:    s.Memory,
				Architecture: arch,
				Hourly:       hourly,
				Monthly:      monthly,
				Currency:     "USD",
				Billing:      BillingHourly,
				Source:       SourceProviderCatalog,
				RetrievedAt:  now,
				Confidence:   ConfidenceExact,
				CPUClass:     s.Description,
				Description:  s.Description,
			})
		}
	}
	if len(cat.Offers) == 0 {
		return cat, fmt.Errorf("digitalocean: no sizes parsed")
	}
	return cat, nil
}
