package model

import (
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/ananthakumaran/paisa/internal/config"
	"github.com/ananthakumaran/paisa/internal/ledger"
	"github.com/ananthakumaran/paisa/internal/model/cii"
	"github.com/ananthakumaran/paisa/internal/model/commodity"
	"github.com/ananthakumaran/paisa/internal/model/portfolio"
	"github.com/ananthakumaran/paisa/internal/model/posting"
	"github.com/ananthakumaran/paisa/internal/model/price"
	"github.com/ananthakumaran/paisa/internal/scraper"
	"github.com/ananthakumaran/paisa/internal/scraper/india"
	"github.com/ananthakumaran/paisa/internal/scraper/mutualfund"
	"github.com/ananthakumaran/paisa/internal/utils"
	"github.com/samber/lo"
	log "github.com/sirupsen/logrus"
	"gorm.io/gorm"
)

func SyncJournal(db *gorm.DB) (string, error) {
	log.Info("Syncing transactions from journal")

	errors, _, err := ledger.Cli().ValidateFile(config.GetJournalPath())
	if err != nil {

		if len(errors) == 0 {
			return err.Error(), err
		}

		var message strings.Builder
		for _, error := range errors {
			message.WriteString(error.String() + "\n\n")
		}
		return strings.TrimRight(message.String(), "\n"), err
	}

	prices, err := ledger.Cli().Prices(config.GetJournalPath())
	if err != nil {
		return err.Error(), err
	}

	postings, err := ledger.Cli().Parse(config.GetJournalPath(), prices)
	if err != nil {
		return err.Error(), err
	}

	// Publish journal prices and postings together. If either write fails, the
	// database keeps the previous consistent snapshot instead of mixing new
	// prices with old postings.
	unlock := price.LockWrites()
	defer unlock()
	if err := db.Transaction(func(tx *gorm.DB) error {
		if err := price.ReplaceAllByType(tx, config.Unknown, prices); err != nil {
			return err
		}
		return posting.ReplaceAll(tx, postings)
	}); err != nil {
		return err.Error(), err
	}

	return "", nil
}

// getProvider resolves a configured provider code. It is a variable so tests
// can substitute stub providers.
var getProvider = scraper.GetProviderByCode

// SyncCommoditiesOptions controls a commodity price sync.
type SyncCommoditiesOptions struct {
	// Full forces a complete refresh instead of an incremental one.
	Full bool
	// Now bounds plausible provider dates and defaults to utils.Now().
	Now time.Time
	// Concurrency is the number of commodities fetched in parallel. It
	// defaults to 4.
	Concurrency int
}

// CommoditySyncResult reports per-commodity outcomes of a sync.
type CommoditySyncResult struct {
	Succeeded []string
	Failed    []string
	Errors    []string
}

// Err joins the per-commodity errors, or returns nil when every commodity was
// synced.
func (r CommoditySyncResult) Err() error {
	if len(r.Errors) == 0 {
		return nil
	}
	return fmt.Errorf("%s", strings.Join(r.Errors, "\n"))
}

func SyncCommodities(db *gorm.DB) error {
	return SyncCommoditiesWithOptions(db, SyncCommoditiesOptions{Full: true}).Err()
}

func SyncCommoditiesWithOptions(db *gorm.DB, opts SyncCommoditiesOptions) CommoditySyncResult {
	return syncCommodities(db, commodity.All(), opts)
}

func syncCommodities(db *gorm.DB, all []config.Commodity, opts SyncCommoditiesOptions) CommoditySyncResult {
	log.Info("Fetching commodities price history")

	now := opts.Now
	if now.IsZero() {
		now = utils.Now()
	}

	concurrency := opts.Concurrency
	if concurrency <= 0 {
		concurrency = 4
	}

	commodities := lo.Shuffle(all)
	jobs := make(chan config.Commodity)
	var wg sync.WaitGroup
	var mu sync.Mutex
	result := CommoditySyncResult{}

	worker := func() {
		defer wg.Done()
		for commodity := range jobs {
			name, err := syncCommodity(db, commodity, opts.Full, now)
			mu.Lock()
			if err != nil {
				log.Error(err)
				result.Failed = append(result.Failed, commodity.Name)
				result.Errors = append(result.Errors, err.Error())
			} else {
				result.Succeeded = append(result.Succeeded, name)
			}
			mu.Unlock()
		}
	}

	wg.Add(concurrency)
	for i := 0; i < concurrency; i++ {
		go worker()
	}

	for _, commodity := range commodities {
		jobs <- commodity
	}
	close(jobs)
	wg.Wait()

	return result
}

func syncCommodity(db *gorm.DB, commodity config.Commodity, full bool, now time.Time) (string, error) {
	name := commodity.Name
	code := commodity.Price.Code
	log.Info("Fetching commodity ", name)

	provider := getProvider(commodity.Price.Provider)
	if provider == nil {
		return "", fmt.Errorf("Failed to fetch price for %s: unknown price provider %q", name, commodity.Price.Provider)
	}

	prices, replaceAll, err := fetchCommodityPrices(db, commodity, provider, full, now)
	if err != nil {
		return "", fmt.Errorf("Failed to fetch price for %s: %w", name, err)
	}

	if err := price.UpsertMerged(db, commodity.Type, name, code, prices, replaceAll); err != nil {
		return "", fmt.Errorf("Failed to persist price for %s: %w", name, err)
	}

	return name, nil
}

// fetchCommodityPrices returns the validated prices to persist and whether
// they replace the stored history. Incremental syncs merge so a partial
// provider response can never delete rows it omitted.
func fetchCommodityPrices(db *gorm.DB, commodity config.Commodity, provider price.PriceProvider, full bool, now time.Time) ([]*price.Price, bool, error) {
	name := commodity.Name
	code := commodity.Price.Code

	if full {
		prices, err := provider.GetPrices(code, name)
		if err != nil {
			return nil, false, err
		}
		validated, err := price.ValidatePrices(prices, price.ValidateOptions{Now: now})
		if err != nil {
			return nil, false, err
		}

		// A syntactically valid but truncated provider response must not wipe
		// years of history. Only accept a full replacement that still covers
		// the stored date range.
		if oldMin, oldMax, ok, err := price.DateRange(db, commodity.Type, name, code); err != nil {
			return nil, false, err
		} else if ok {
			newMin, newMax := validated[0].Date, validated[0].Date
			for _, p := range validated[1:] {
				if p.Date.Before(newMin) {
					newMin = p.Date
				}
				if p.Date.After(newMax) {
					newMax = p.Date
				}
			}
			// A short history that has existed for years may legitimately be
			// refreshed with a shorter window (delisting, provider change), so
			// only reject a clearly truncated multi-year series.
			oldSpan := oldMax.Sub(oldMin)
			truncatedStart := oldSpan > 365*24*time.Hour && newMin.After(oldMin.AddDate(0, 0, 90))
			truncatedEnd := newMax.Before(oldMax.AddDate(0, 0, -7))
			if truncatedStart || truncatedEnd {
				return nil, false, fmt.Errorf(
					"refusing to replace %s history %s..%s with a shorter response %s..%s",
					name,
					oldMin.Format("2006-01-02"), oldMax.Format("2006-01-02"),
					newMin.Format("2006-01-02"), newMax.Format("2006-01-02"),
				)
			}
		}
		return validated, true, nil
	}

	latest, ok, err := price.LatestDate(db, commodity.Type, name, code)
	if err != nil {
		return nil, false, err
	}

	if !ok {
		// Nothing stored yet, so there is no incremental window. Fetch the
		// available history and merge it.
		prices, err := provider.GetPrices(code, name)
		if err != nil {
			return nil, false, err
		}
		validated, err := price.ValidatePrices(prices, price.ValidateOptions{Now: now})
		if err != nil {
			return nil, false, err
		}
		return validated, false, nil
	}

	since := latest.AddDate(0, 0, -7)

	prices, usedFullFetch, err := fetchSince(provider, code, name, since)
	if err != nil {
		return nil, false, err
	}

	validated, err := price.ValidatePrices(prices, price.ValidateOptions{Since: since, Now: now, RequireSince: true})
	if err == nil {
		return lo.Filter(validated, func(p *price.Price, _ int) bool {
			return !p.Date.Before(since)
		}), false, nil
	}

	if usedFullFetch {
		return nil, false, err
	}

	// The provider supports a range but returned nothing usable for the
	// window. Fall back to a full fetch, but only accept it if it still
	// covers the requested window.
	log.Infof("Incremental fetch for %s failed (%s), falling back to full history", name, err)
	prices, err = provider.GetPrices(code, name)
	if err != nil {
		return nil, false, err
	}
	validated, err = price.ValidatePrices(prices, price.ValidateOptions{Since: since, Now: now, RequireSince: true})
	if err != nil {
		return nil, false, err
	}
	return validated, false, nil
}

func fetchSince(provider price.PriceProvider, code string, name string, since time.Time) ([]*price.Price, bool, error) {
	if rangeProvider, ok := provider.(price.RangeProvider); ok {
		prices, err := rangeProvider.GetPricesSince(code, name, since)
		return prices, false, err
	}
	prices, err := provider.GetPrices(code, name)
	return prices, true, err
}

func SyncCII(db *gorm.DB) error {
	log.Info("Fetching taxation related info")
	ciis, err := india.GetCostInflationIndex()
	if err != nil {
		return fmt.Errorf("Failed to fetch CII: %w", err)
	}
	if err := cii.UpsertAll(db, ciis); err != nil {
		return fmt.Errorf("Failed to store CII: %w", err)
	}
	return nil
}

func SyncPortfolios(db *gorm.DB) error {
	log.Info("Fetching commodities portfolio")
	commodities := commodity.FindByType(config.MutualFund)
	for _, commodity := range commodities {
		if commodity.Price.Provider != "in-mfapi" {
			continue
		}

		name := commodity.Name
		log.Info("Fetching portfolio for ", name)
		portfolios, err := mutualfund.GetPortfolio(commodity.Price.Code, commodity.Name)

		if err != nil {
			log.Error(err)
			return fmt.Errorf("Failed to fetch portfolio for %s: %w", name, err)
		}

		if err := portfolio.UpsertAll(db, commodity.Type, commodity.Price.Code, portfolios); err != nil {
			return fmt.Errorf("Failed to store portfolio for %s: %w", name, err)
		}
	}
	return nil
}
