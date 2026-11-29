package metal

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/ananthakumaran/paisa/internal/config"
	"github.com/ananthakumaran/paisa/internal/model/price"
	"github.com/shopspring/decimal"
	log "github.com/sirupsen/logrus"
	"gorm.io/gorm"
)

var metalHTTPClient = &http.Client{Timeout: 30 * time.Second}

type PriceProvider struct {
}

func (p *PriceProvider) Code() string {
	return "com-finbodhi-metal"
}

func (p *PriceProvider) Label() string {
	return "FinBodhi Metals India"
}

func (p *PriceProvider) Description() string {
	return "Supports India-market IBJA metal prices and normalizes them to INR per gram. Gold codes are sourced in 10g market units and silver is sourced in kg market units."
}

func (p *PriceProvider) AutoCompleteFields() []price.AutoCompleteField {
	return []price.AutoCompleteField{
		{Label: "Metal", ID: "metal", Help: "Metal name with purity."},
	}
}

func (p *PriceProvider) AutoComplete(db *gorm.DB, field string, filter map[string]string) ([]price.AutoCompleteItem, error) {
	return []price.AutoCompleteItem{
		{Label: "Gold 999", ID: "gold-999"},
		{Label: "Gold 995", ID: "gold-995"},
		{Label: "Gold 916", ID: "gold-916"},
		{Label: "Gold 750", ID: "gold-750"},
		{Label: "Gold 585", ID: "gold-585"},
		{Label: "Silver 999", ID: "silver-999"},
	}, nil
}

func (p *PriceProvider) ClearCache(db *gorm.DB) {
}

func (p *PriceProvider) GetPrices(code string, commodityName string) ([]*price.Price, error) {
	log.Info("Fetching Metal price history from FinBodhi")
	url := fmt.Sprintf("https://india.finbodhi.com/api/metal/%s/price.json", code)
	resp, err := metalHTTPClient.Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	type Data struct {
		Date  string
		Open  decimal.Decimal
		Close decimal.Decimal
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
	for _, data := range result.Data {
		date, err := time.ParseInLocation("2006-01-02", data.Date, config.TimeZone())
		if err != nil {
			return nil, err
		}

		price := price.Price{
			Date:          date,
			CommodityType: config.Metal,
			CommodityID:   code,
			CommodityName: commodityName,
			Value:         normalizeIndiaMetalPrice(code, data.Close),
		}
		prices = append(prices, &price)
	}
	return prices, nil
}

func normalizeIndiaMetalPrice(code string, value decimal.Decimal) decimal.Decimal {
	if strings.HasPrefix(code, "silver-") {
		return value.Div(decimal.NewFromInt(1000))
	}

	return value.Div(decimal.NewFromInt(10))
}
