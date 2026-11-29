package mutualfund

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/shopspring/decimal"
	log "github.com/sirupsen/logrus"

	"github.com/ananthakumaran/paisa/internal/config"
	"github.com/ananthakumaran/paisa/internal/model/price"
)

// defaultHTTPClient bounds every provider call. A hung provider must never
// stall the shared price-sync runner forever.
var defaultHTTPClient = &http.Client{Timeout: 30 * time.Second}

func GetNav(schemeCode string, commodityName string) ([]*price.Price, error) {
	return GetNavWithClient(defaultHTTPClient, schemeCode, commodityName)
}

// GetNavWithClient is GetNav with a caller-provided HTTP client so offline
// callers can bound the time spent fetching price history.
func GetNavWithClient(client *http.Client, schemeCode string, commodityName string) ([]*price.Price, error) {
	log.Info("Fetching Mutual Fund nav from mfapi.in")
	url := fmt.Sprintf("https://api.mfapi.in/mf/%s", schemeCode)
	resp, err := client.Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		io.Copy(io.Discard, resp.Body)
		return nil, fmt.Errorf("mfapi returned status %d", resp.StatusCode)
	}

	respBytes, err := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if err != nil {
		return nil, err
	}

	type Data struct {
		Date string
		Nav  string
	}
	type Result struct {
		Data []Data
	}

	var result Result
	err = json.Unmarshal(respBytes, &result)
	if err != nil {
		return nil, err
	}

	var prices []*price.Price
	skipped := 0
	for _, data := range result.Data {
		date, err := time.ParseInLocation("02-01-2006", data.Date, config.TimeZone())
		if err != nil {
			skipped++
			continue
		}
		value, err := strconv.ParseFloat(data.Nav, 64)
		if err != nil || value <= 0 {
			// NFO rows carry "N.A." and holiday rows carry 0. One such row must
			// not discard the rest of the fund's history.
			skipped++
			continue
		}

		price := price.Price{Date: date, CommodityType: config.MutualFund, CommodityID: schemeCode, CommodityName: commodityName, Value: decimal.NewFromFloat(value)}
		prices = append(prices, &price)
	}
	if len(prices) == 0 {
		return nil, fmt.Errorf("mfapi returned no usable NAV rows for %s", schemeCode)
	}
	if skipped > 0 {
		log.Warnf("Skipped %d invalid mfapi NAV rows for %s", skipped, schemeCode)
	}
	return prices, nil
}
