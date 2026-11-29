package server

import (
	"github.com/ananthakumaran/paisa/internal/config"
	c "github.com/ananthakumaran/paisa/internal/model/commodity"
	"github.com/ananthakumaran/paisa/internal/model/posting"
	"github.com/ananthakumaran/paisa/internal/query"
	"github.com/ananthakumaran/paisa/internal/taxation"
	"github.com/ananthakumaran/paisa/internal/utils"
	"github.com/samber/lo"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

type PostingPair struct {
	Purchase posting.Posting `json:"purchase"`
	Sell     posting.Posting `json:"sell"`
	Tax      taxation.Tax    `json:"tax"`
}

type FYCapitalGain struct {
	Units         decimal.Decimal `json:"units"`
	PurchasePrice decimal.Decimal `json:"purchase_price"`
	SellPrice     decimal.Decimal `json:"sell_price"`
	Tax           taxation.Tax    `json:"tax"`
	PostingPairs  []PostingPair   `json:"posting_pairs"`
}

type CapitalGain struct {
	Account     string                   `json:"account"`
	TaxCategory string                   `json:"tax_category"`
	FY          map[string]FYCapitalGain `json:"fy"`
}

func GetCapitalGains(deps Deps) CapitalGainsResponse {
	capitalGains := map[string]CapitalGain{}
	if deps.Config.SupportsIndiaTaxFeatures() {
		db := deps.DB
		commodities := lo.Filter(c.All(), func(c config.Commodity, _ int) bool {
			return (c.Type == config.MutualFund || c.Type == config.Stock) &&
				(c.TaxCategory == config.Debt || c.TaxCategory == config.Equity || c.TaxCategory == config.Equity65 || c.TaxCategory == config.Equity35 || c.TaxCategory == config.UnlistedEquity)
		})
		postings := query.Init(db).Like("Assets:%").Commodities(commodities).All()
		byAccount := lo.GroupBy(postings, func(p posting.Posting) string { return p.Account })
		for _, account := range utils.SortedKeys(byAccount) {
			byCommodity := lo.GroupBy(byAccount[account], func(p posting.Posting) string { return p.Commodity })
			merged := CapitalGain{Account: account, FY: map[string]FYCapitalGain{}}
			for _, commodityName := range utils.SortedKeys(byCommodity) {
				one := computeCapitalGains(db, account, c.FindByName(commodityName), byCommodity[commodityName])
				if merged.TaxCategory == "" {
					merged.TaxCategory = one.TaxCategory
				}
				for fy, gain := range one.FY {
					merged.FY[fy] = mergeFYCapitalGain(merged.FY[fy], gain)
				}
			}
			capitalGains[account] = merged
		}
	}

	return CapitalGainsResponse{CapitalGains: capitalGains, Totals: ComputeCapitalGainTotals(capitalGains)}
}

// ComputeCapitalGainTotals nets capital gains across accounts per financial
// year. Taxable gains and slab income stay signed so losses remain visible,
// while the actual tax liabilities floor at zero.
func ComputeCapitalGainTotals(gains map[string]CapitalGain) map[string]FYCapitalGain {
	totals := make(map[string]FYCapitalGain)
	for _, gain := range gains {
		for fy, fyGain := range gain.FY {
			total := totals[fy]
			total.Units = total.Units.Add(fyGain.Units)
			total.PurchasePrice = total.PurchasePrice.Add(fyGain.PurchasePrice)
			total.SellPrice = total.SellPrice.Add(fyGain.SellPrice)
			total.Tax = taxation.Add(total.Tax, fyGain.Tax)
			totals[fy] = total
		}
	}

	for fy, total := range totals {
		total.Tax.ShortTerm = decimal.Max(total.Tax.ShortTerm, decimal.Zero)
		total.Tax.LongTerm = decimal.Max(total.Tax.LongTerm, decimal.Zero)
		if total.PostingPairs == nil {
			total.PostingPairs = []PostingPair{}
		}
		totals[fy] = total
	}

	return totals
}

func mergeFYCapitalGain(a, b FYCapitalGain) FYCapitalGain {
	a.Units = a.Units.Add(b.Units)
	a.PurchasePrice = a.PurchasePrice.Add(b.PurchasePrice)
	a.SellPrice = a.SellPrice.Add(b.SellPrice)
	a.Tax = taxation.Add(a.Tax, b.Tax)
	a.PostingPairs = append(a.PostingPairs, b.PostingPairs...)
	if a.PostingPairs == nil {
		a.PostingPairs = []PostingPair{}
	}
	return a
}

func computeCapitalGains(db *gorm.DB, account string, commodity config.Commodity, postings []posting.Posting) CapitalGain {
	capitalGain := CapitalGain{Account: account, TaxCategory: string(commodity.TaxCategory), FY: make(map[string]FYCapitalGain)}
	var available []posting.Posting
	for _, p := range postings {
		if p.Quantity.GreaterThan(decimal.Zero) {
			available = append(available, p)
		} else {
			quantity := p.Quantity.Neg()
			totalTax := taxation.Tax{}
			purchasePrice := decimal.Zero
			postingPairs := make([]PostingPair, 0)
			for quantity.GreaterThan(decimal.Zero) && len(available) > 0 {
				first := available[0]
				q := decimal.Zero

				if first.Quantity.GreaterThan(quantity) {
					first.AddQuantity(quantity.Neg())
					q = quantity
					available[0] = first
					quantity = decimal.Zero
				} else {
					quantity = quantity.Sub(first.Quantity)
					q = first.Quantity
					available = available[1:]
				}

				purchasePrice = purchasePrice.Add(q.Mul(first.Price()))
				tax := taxation.Calculate(db, q, commodity, first.Price(), first.Date, p.Price(), p.Date)
				totalTax = taxation.Add(totalTax, tax)
				postingPair := PostingPair{Purchase: first.WithQuantity(q), Sell: p.WithQuantity(q.Neg()), Tax: tax}
				postingPairs = append(postingPairs, postingPair)

			}
			fy := utils.FY(p.Date)
			fyCapitalGain := capitalGain.FY[fy]
			fyCapitalGain.Tax = taxation.Add(fyCapitalGain.Tax, totalTax)
			fyCapitalGain.Units = fyCapitalGain.Units.Add(p.Quantity.Neg())
			fyCapitalGain.PurchasePrice = fyCapitalGain.PurchasePrice.Add(purchasePrice)
			fyCapitalGain.SellPrice = fyCapitalGain.SellPrice.Add(p.Amount.Neg())
			fyCapitalGain.PostingPairs = append(fyCapitalGain.PostingPairs, postingPairs...)
			if fyCapitalGain.PostingPairs == nil {
				fyCapitalGain.PostingPairs = []PostingPair{}
			}

			capitalGain.FY[fy] = fyCapitalGain

		}
	}

	return capitalGain
}
