package pricing

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Persister abstracts ClickHouse pricing persistence to avoid package cycles.
type Persister interface {
	SaveRates(ctx context.Context, rates []InstanceRate) error
	LoadRates(ctx context.Context) ([]InstanceRate, error)
	ActiveProviderRegions(ctx context.Context) ([]ProviderRegionPair, error)
}

type ProviderRegionPair struct {
	Provider string
	Region   string
}

type ProviderSyncStatus struct {
	Provider     string `json:"provider"`
	Status       string `json:"status"` // ok | fallback | error | skipped
	RatesUpdated int    `json:"rates_updated"`
	Regions      []string `json:"regions"`
	Message      string `json:"message,omitempty"`
}

type SyncStatus struct {
	Enabled         bool                 `json:"enabled"`
	IntervalHours   int                  `json:"interval_hours"`
	InProgress      bool                 `json:"in_progress"`
	LastSyncAt      string               `json:"last_sync_at,omitempty"`
	NextSyncAt      string               `json:"next_sync_at,omitempty"`
	TotalSynced     int                  `json:"total_synced"`
	PersistedLoaded int                  `json:"persisted_loaded"`
	Providers       []ProviderSyncStatus `json:"providers"`
}

// Syncer automatically fetches live cloud pricing on startup (deploy), on a
// recurring monthly schedule (default 720h), and on-demand via API/UI, persisting
// every rate into ClickHouse so data survives pod restarts.
type Syncer struct {
	catalog       *Catalog
	persister     Persister
	httpCli       *http.Client
	enabled       bool
	interval      time.Duration
	gcpAPIKey     string

	mu     sync.RWMutex
	status SyncStatus
}

func NewSyncer(catalog *Catalog, persister Persister, enabled bool, intervalHours int, gcpAPIKey string) *Syncer {
	if intervalHours <= 0 {
		intervalHours = 720 // 30 days (monthly)
	}
	return &Syncer{
		catalog:   catalog,
		persister: persister,
		httpCli:   &http.Client{Timeout: 25 * time.Second},
		enabled:   enabled,
		interval:  time.Duration(intervalHours) * time.Hour,
		gcpAPIKey: strings.TrimSpace(gcpAPIKey),
		status: SyncStatus{
			Enabled:       enabled,
			IntervalHours: intervalHours,
			Providers:     []ProviderSyncStatus{},
		},
	}
}

// RestoreFromStore reloads all previously synced & custom pricing rates from ClickHouse on startup.
func (s *Syncer) RestoreFromStore(ctx context.Context) int {
	if s.persister == nil {
		return 0
	}
	rates, err := s.persister.LoadRates(ctx)
	if err != nil {
		slog.Warn("failed loading persisted pricing rates from ClickHouse", "err", err)
		return 0
	}
	for _, r := range rates {
		s.catalog.UpsertRate(r)
	}
	s.mu.Lock()
	s.status.PersistedLoaded = len(rates)
	s.mu.Unlock()
	if len(rates) > 0 {
		slog.Info("restored persisted pricing rates from ClickHouse", "count", len(rates))
	}
	return len(rates)
}

// PersistCustomRate saves a user-entered custom rate to memory AND ClickHouse so it survives restarts.
func (s *Syncer) PersistCustomRate(ctx context.Context, r InstanceRate) error {
	r.Source = "custom"
	r.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	s.catalog.UpsertRate(r)
	if s.persister != nil {
		return s.persister.SaveRates(ctx, []InstanceRate{r})
	}
	return nil
}

// Start runs an immediate pricing sync on deploy/startup, then refreshes monthly (every interval).
func (s *Syncer) Start(ctx context.Context) {
	if !s.enabled {
		slog.Info("live cloud pricing sync disabled via config")
		return
	}

	go func() {
		// Short delay (3s) so initial cluster heartbeats can register active regions first
		select {
		case <-ctx.Done():
			return
		case <-time.After(3 * time.Second):
		}
		_, _ = s.SyncNow(ctx)

		ticker := time.NewTicker(s.interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				_, _ = s.SyncNow(ctx)
			}
		}
	}()
}

// Status returns the latest sync metadata for the /pricing UI.
func (s *Syncer) Status() SyncStatus {
	s.mu.RLock()
	defer s.mu.RUnlock()
	cp := s.status
	cp.Providers = append([]ProviderSyncStatus(nil), s.status.Providers...)
	return cp
}

// SyncNow fetches fresh prices from official AWS, Azure, and GCP APIs and persists them to ClickHouse.
func (s *Syncer) SyncNow(ctx context.Context) (SyncStatus, error) {
	s.mu.Lock()
	if s.status.InProgress {
		st := s.status
		s.mu.Unlock()
		return st, nil
	}
	s.status.InProgress = true
	s.mu.Unlock()

	defer func() {
		s.mu.Lock()
		s.status.InProgress = false
		s.mu.Unlock()
	}()

	// Determine active regions from connected clusters + defaults
	awsRegions := map[string]bool{"us-east-1": true}
	azureRegions := map[string]bool{"westeurope": true}
	gcpRegions := map[string]bool{"us-central1": true}

	if s.persister != nil {
		if prs, err := s.persister.ActiveProviderRegions(ctx); err == nil {
			for _, pr := range prs {
				switch strings.ToLower(pr.Provider) {
				case "aws":
					awsRegions[strings.ToLower(pr.Region)] = true
				case "azure":
					azureRegions[strings.ToLower(pr.Region)] = true
				case "gcp":
					gcpRegions[strings.ToLower(pr.Region)] = true
				}
			}
		}
	}

	var allSynced []InstanceRate
	var statuses []ProviderSyncStatus
	nowStr := time.Now().UTC().Format(time.RFC3339)

	// 1. AWS Live Sync (official public AWS EC2 Linux On-Demand regional JSON — no API key required)
	awsRegList := mapKeys(awsRegions)
	awsRates, awsErr := s.syncAWS(ctx, awsRegList, nowStr)
	if awsErr != nil {
		statuses = append(statuses, ProviderSyncStatus{
			Provider: "aws", Status: "fallback", Regions: awsRegList, Message: awsErr.Error(),
		})
	} else {
		allSynced = append(allSynced, awsRates...)
		statuses = append(statuses, ProviderSyncStatus{
			Provider: "aws", Status: "ok", RatesUpdated: len(awsRates), Regions: awsRegList,
			Message: "Synced from AWS public EC2 pricing feed",
		})
	}

	// 2. Azure Live Sync (official public Azure Retail Prices API — no API key required)
	azRegList := mapKeys(azureRegions)
	azRates, azErr := s.syncAzure(ctx, azRegList, nowStr)
	if azErr != nil {
		statuses = append(statuses, ProviderSyncStatus{
			Provider: "azure", Status: "fallback", Regions: azRegList, Message: azErr.Error(),
		})
	} else {
		allSynced = append(allSynced, azRates...)
		statuses = append(statuses, ProviderSyncStatus{
			Provider: "azure", Status: "ok", RatesUpdated: len(azRates), Regions: azRegList,
			Message: "Synced from Azure Retail Prices API",
		})
	}

	// 3. GCP Live Sync (official Cloud Billing Catalog API via GCP_BILLING_API_KEY or GKE Metadata Server)
	gcpRegList := mapKeys(gcpRegions)
	gcpRates, gcpStatus, gcpMsg := s.syncGCP(ctx, gcpRegList, nowStr)
	allSynced = append(allSynced, gcpRates...)
	statuses = append(statuses, ProviderSyncStatus{
		Provider: "gcp", Status: gcpStatus, RatesUpdated: len(gcpRates), Regions: gcpRegList, Message: gcpMsg,
	})

	// Apply to live catalog & persist to ClickHouse
	for _, r := range allSynced {
		s.catalog.UpsertRate(r)
	}
	if s.persister != nil && len(allSynced) > 0 {
		if err := s.persister.SaveRates(ctx, allSynced); err != nil {
			slog.Warn("failed persisting synced pricing rates to ClickHouse", "err", err)
		}
	}

	now := time.Now().UTC()
	next := now.Add(s.interval)
	s.mu.Lock()
	s.status.LastSyncAt = now.Format(time.RFC3339)
	s.status.NextSyncAt = next.Format(time.RFC3339)
	s.status.TotalSynced = len(allSynced)
	s.status.Providers = statuses
	st := s.status
	st.Providers = append([]ProviderSyncStatus(nil), statuses...)
	s.mu.Unlock()

	slog.Info("live cloud pricing sync completed",
		"total_synced", len(allSynced),
		"next_sync", next.Format(time.RFC3339),
	)
	return st, nil
}

// syncAzure fetches live Linux VM hourly prices from https://prices.azure.com/api/retail/prices.
func (s *Syncer) syncAzure(ctx context.Context, regions []string, nowStr string) ([]InstanceRate, error) {
	var out []InstanceRate
	// Target the VM SKUs currently known in catalog (or common AKS D/E/B/NC families)
	knownSKUs := map[string]InstanceRate{}
	for _, r := range s.catalog.ListRates() {
		if strings.EqualFold(r.Provider, "azure") {
			knownSKUs[strings.ToLower(r.InstanceType)] = r
		}
	}

	type azureResp struct {
		Items []struct {
			ArmSKUName    string  `json:"armSkuName"`
			ArmRegionName string  `json:"armRegionName"`
			RetailPrice   float64 `json:"retailPrice"`
			ProductName   string  `json:"productName"`
			MeterName     string  `json:"meterName"`
			UnitOfMeasure string  `json:"unitOfMeasure"`
		} `json:"Items"`
		NextPageLink string `json:"NextPageLink"`
	}

	var firstErr error
	for _, reg := range regions {
		for _, baseRate := range knownSKUs {
			filter := fmt.Sprintf(
				"serviceName eq 'Virtual Machines' and armRegionName eq '%s' and armSkuName eq '%s' and priceType eq 'Consumption'",
				reg, baseRate.InstanceType,
			)
			endpoint := "https://prices.azure.com/api/retail/prices?$filter=" + url.QueryEscape(filter)
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
			if err != nil {
				continue
			}
			resp, err := s.httpCli.Do(req)
			if err != nil {
				if firstErr == nil {
					firstErr = err
				}
				continue
			}
			body, _ := io.ReadAll(io.LimitReader(resp.Body, 2*1024*1024))
			resp.Body.Close()
			if resp.StatusCode != http.StatusOK {
				continue
			}

			var parsed azureResp
			if err := json.Unmarshal(body, &parsed); err != nil {
				continue
			}
			for _, it := range parsed.Items {
				if it.RetailPrice <= 0 || !strings.EqualFold(it.UnitOfMeasure, "1 Hour") {
					continue
				}
				if strings.Contains(it.ProductName, "Windows") || strings.Contains(it.MeterName, "Spot") || strings.Contains(it.MeterName, "Low Priority") {
					continue
				}
				updated := baseRate
				updated.Region = reg
				updated.HourlyPriceUSD = round4(it.RetailPrice)
				updated.CarbonGPerKWh = s.catalog.CarbonIntensity(reg)
				updated.Source = "live-api"
				updated.UpdatedAt = nowStr
				out = append(out, updated)
				break
			}
		}
	}

	if len(out) == 0 && firstErr != nil {
		return nil, firstErr
	}
	return out, nil
}

var awsRegionDisplayNames = map[string]string{
	"us-east-1":      "US East (N. Virginia)",
	"us-east-2":      "US East (Ohio)",
	"us-west-1":      "US West (N. California)",
	"us-west-2":      "US West (Oregon)",
	"eu-west-1":      "EU (Ireland)",
	"eu-west-2":      "EU (London)",
	"eu-central-1":   "EU (Frankfurt)",
	"eu-north-1":     "EU (Stockholm)",
	"ap-southeast-1": "Asia Pacific (Singapore)",
	"ap-northeast-1": "Asia Pacific (Tokyo)",
}

// syncAWS fetches live Linux On-Demand EC2 pricing from AWS's public regional pricing JSON.
func (s *Syncer) syncAWS(ctx context.Context, regions []string, nowStr string) ([]InstanceRate, error) {
	known := map[string]InstanceRate{}
	for _, r := range s.catalog.ListRates() {
		if strings.EqualFold(r.Provider, "aws") {
			known[strings.ToLower(r.InstanceType)] = r
		}
	}

	type awsFeed struct {
		Regions map[string]map[string]struct {
			Price        string `json:"price"`
			InstanceType string `json:"Instance Type"`
			VCPU         string `json:"vCPU"`
			Memory       string `json:"Memory"`
		} `json:"regions"`
	}

	var out []InstanceRate
	var lastErr error

	for _, reg := range regions {
		disp, ok := awsRegionDisplayNames[reg]
		if !ok {
			continue
		}
		endpoint := fmt.Sprintf(
			"https://b0.p.awsstatic.com/pricing/2.0/meteredUnitMaps/ec2/USD/current/ec2-ondemand-without-sec-sel/%s/Linux/index.json",
			url.PathEscape(disp),
		)
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
		if err != nil {
			continue
		}
		resp, err := s.httpCli.Do(req)
		if err != nil {
			lastErr = err
			continue
		}
		body, err := io.ReadAll(io.LimitReader(resp.Body, 25*1024*1024))
		resp.Body.Close()
		if err != nil || resp.StatusCode != http.StatusOK {
			lastErr = fmt.Errorf("aws pricing HTTP %d for %s", resp.StatusCode, reg)
			continue
		}

		var feed awsFeed
		if err := json.Unmarshal(body, &feed); err != nil {
			lastErr = err
			continue
		}

		seenType := map[string]bool{}
		for _, skuMap := range feed.Regions {
			for _, item := range skuMap {
				itKey := strings.ToLower(item.InstanceType)
				baseRate, wanted := known[itKey]
				if !wanted || seenType[itKey] {
					continue
				}
				price, err := strconv.ParseFloat(item.Price, 64)
				if err != nil || price <= 0 {
					continue
				}
				seenType[itKey] = true
				updated := baseRate
				updated.Region = reg
				updated.HourlyPriceUSD = round4(price)
				updated.CarbonGPerKWh = s.catalog.CarbonIntensity(reg)
				updated.Source = "live-api"
				updated.UpdatedAt = nowStr
				out = append(out, updated)
			}
		}
	}

	if len(out) == 0 && lastErr != nil {
		return nil, lastErr
	}
	return out, nil
}

// syncGCP queries the official Google Cloud Billing Catalog API (Compute Engine service 6F81-5844-456A)
// using either GCP_BILLING_API_KEY or GKE Workload Identity / Metadata Server token.
func (s *Syncer) syncGCP(ctx context.Context, regions []string, nowStr string) ([]InstanceRate, string, string) {
	token := ""
	apiKey := s.gcpAPIKey
	if apiKey == "" {
		token = s.fetchGCPMetadataToken(ctx)
	}
	if apiKey == "" && token == "" {
		return nil, "fallback", "Using built-in GCP regional catalog (set GCP_BILLING_API_KEY or run on GKE Workload Identity for live Billing API sync)"
	}

	regionSet := map[string]bool{}
	for _, r := range regions {
		regionSet[strings.ToLower(r)] = true
	}

	// Collect per-family CPU & RAM unit prices per region from Cloud Billing Catalog SKUs
	type unitPair struct {
		cpu float64
		ram float64
	}
	familyRates := map[string]*unitPair{} // key: family|region

	type gcpSKUList struct {
		SKUs []struct {
			Description    string   `json:"description"`
			ServiceRegions []string `json:"serviceRegions"`
			Category       struct {
				ResourceFamily string `json:"resourceFamily"`
				ResourceGroup  string `json:"resourceGroup"`
				UsageType      string `json:"usageType"`
			} `json:"category"`
			PricingInfo []struct {
				PricingExpression struct {
					TieredRates []struct {
						UnitPrice struct {
							Units string `json:"units"`
							Nanos int64  `json:"nanos"`
						} `json:"unitPrice"`
					} `json:"tieredRates"`
				} `json:"pricingExpression"`
			} `json:"pricingInfo"`
		} `json:"skus"`
		NextPageToken string `json:"nextPageToken"`
	}

	pageToken := ""
	for page := 0; page < 15; page++ {
		u := "https://cloudbilling.googleapis.com/v1/services/6F81-5844-456A/skus?pageSize=500"
		if apiKey != "" {
			u += "&key=" + url.QueryEscape(apiKey)
		}
		if pageToken != "" {
			u += "&pageToken=" + url.QueryEscape(pageToken)
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if err != nil {
			break
		}
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		resp, err := s.httpCli.Do(req)
		if err != nil {
			return nil, "fallback", fmt.Sprintf("GCP Billing API unreachable (%v); using regional catalog", err)
		}
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 15*1024*1024))
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return nil, "fallback", fmt.Sprintf("GCP Billing API returned HTTP %d; using regional catalog", resp.StatusCode)
		}

		var list gcpSKUList
		if err := json.Unmarshal(body, &list); err != nil {
			break
		}

		for _, sku := range list.SKUs {
			if sku.Category.UsageType != "OnDemand" || sku.Category.ResourceFamily != "Compute" {
				continue
			}
			desc := sku.Description
			family := matchGCPFamily(desc)
			if family == "" {
				continue
			}
			if len(sku.PricingInfo) == 0 || len(sku.PricingInfo[0].PricingExpression.TieredRates) == 0 {
				continue
			}
			up := sku.PricingInfo[0].PricingExpression.TieredRates[0].UnitPrice
			units, _ := strconv.ParseFloat(up.Units, 64)
			price := units + float64(up.Nanos)/1e9
			if price <= 0 {
				continue
			}

			for _, sr := range sku.ServiceRegions {
				rl := strings.ToLower(sr)
				if !regionSet[rl] {
					continue
				}
				key := family + "|" + rl
				pair, ok := familyRates[key]
				if !ok {
					pair = &unitPair{}
					familyRates[key] = pair
				}
				if strings.Contains(desc, "Instance Core") && pair.cpu == 0 {
					pair.cpu = price
				} else if strings.Contains(desc, "Instance Ram") && pair.ram == 0 {
					pair.ram = price
				}
			}
		}

		if list.NextPageToken == "" {
			break
		}
		pageToken = list.NextPageToken
	}

	// Update matching GCP catalog instance types from live family Core/RAM rates
	var out []InstanceRate
	for _, base := range s.catalog.ListRates() {
		if !strings.EqualFold(base.Provider, "gcp") || base.GPUCount > 0 {
			continue
		}
		fam := strings.Split(strings.ToLower(base.InstanceType), "-")[0]
		for _, reg := range regions {
			pair, ok := familyRates[fam+"|"+strings.ToLower(reg)]
			if !ok || pair.cpu <= 0 || pair.ram <= 0 {
				continue
			}
			total := float64(base.VCPU)*pair.cpu + base.MemoryGiB*pair.ram
			updated := base
			updated.Region = reg
			updated.HourlyPriceUSD = round4(total)
			updated.CPUWeight = round4((float64(base.VCPU) * pair.cpu) / total)
			updated.MemWeight = round4(1.0 - updated.CPUWeight)
			updated.CarbonGPerKWh = s.catalog.CarbonIntensity(reg)
			updated.Source = "live-api"
			updated.UpdatedAt = nowStr
			out = append(out, updated)
		}
	}

	if len(out) == 0 {
		return nil, "fallback", "GCP Billing API returned no matching regional SKUs; using built-in regional catalog"
	}
	return out, "ok", "Synced live Compute Engine SKUs from GCP Cloud Billing Catalog API"
}

func (s *Syncer) fetchGCPMetadataToken(ctx context.Context) string {
	metaCli := &http.Client{Timeout: 1500 * time.Millisecond}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://metadata.google.internal/computeMetadata/v1/instance/service-accounts/default/token", nil)
	if err != nil {
		return ""
	}
	req.Header.Set("Metadata-Flavor", "Google")
	resp, err := metaCli.Do(req)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return ""
	}
	var tok struct {
		AccessToken string `json:"access_token"`
	}
	if json.NewDecoder(resp.Body).Decode(&tok) == nil {
		return tok.AccessToken
	}
	return ""
}

func matchGCPFamily(desc string) string {
	switch {
	case strings.HasPrefix(desc, "E2 Instance "):
		return "e2"
	case strings.HasPrefix(desc, "N2D AMD Instance "):
		return "n2d"
	case strings.HasPrefix(desc, "N2 Instance "):
		return "n2"
	case strings.HasPrefix(desc, "Compute optimized ") || strings.HasPrefix(desc, "C2 Instance "):
		return "c2"
	case strings.HasPrefix(desc, "C3 Instance "):
		return "c3"
	case strings.HasPrefix(desc, "T2D AMD Instance "):
		return "t2d"
	default:
		return ""
	}
}

func mapKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
