package accounting

import (
	"path"
	"sort"
	"strings"
	"time"

	"github.com/ananthakumaran/paisa/internal/model/posting"
	"github.com/ananthakumaran/paisa/internal/model/transaction"
	"github.com/ananthakumaran/paisa/internal/service"
	"github.com/ananthakumaran/paisa/internal/utils"
	"github.com/samber/lo"
	"github.com/shopspring/decimal"
	log "github.com/sirupsen/logrus"
	"gorm.io/gorm"
)

type Balance struct {
	Date      time.Time
	Commodity string
	Quantity  decimal.Decimal
}

func Register(postings []posting.Posting) []Balance {
	balances := make([]Balance, 0)
	current := Balance{Quantity: decimal.Zero}
	for _, p := range postings {
		sameDay := p.Date.Equal(current.Date)
		current = Balance{Date: p.Date, Quantity: p.Quantity.Add(current.Quantity), Commodity: p.Commodity}
		if sameDay {
			balances = balances[:len(balances)-1]
		}
		balances = append(balances, current)

	}
	return balances
}

func matchAccountGlob(pattern string, account string) (bool, error) {
	if strings.Contains(pattern, "*") {
		return path.Match(pattern, account)
	}
	return utils.IsSameOrParent(account, pattern), nil
}

func FilterByGlob(postings []posting.Posting, accounts []string) []posting.Posting {
	positives := make([]string, 0, len(accounts))
	negatives := make([]string, 0, len(accounts))
	for _, accountGlob := range accounts {
		if accountGlob == "" {
			continue
		}
		if accountGlob[0] == '!' {
			if len(accountGlob) > 1 {
				negatives = append(negatives, accountGlob[1:])
			}
			continue
		}
		positives = append(positives, accountGlob)
	}

	matches := func(globs []string, account string) bool {
		for _, glob := range globs {
			match, err := matchAccountGlob(glob, account)
			if err != nil {
				log.Warn("Invalid account glob used for filtering ", glob, err)
				continue
			}
			if match {
				return true
			}
		}
		return false
	}

	return lo.Filter(postings, func(p posting.Posting, _ int) bool {
		account := p.Account
		if service.IsCapitalGains(p) {
			account = service.CapitalGainsSourceAccount(p.Account)
		}

		if matches(negatives, account) {
			return false
		}

		if len(positives) == 0 {
			return true
		}

		return matches(positives, account)
	})
}

// FIFO returns the remaining lots after every sale has consumed its own
// commodity's oldest lots. The queue is keyed by commodity: a single account
// can hold several commodities, and a sale of one must never consume a lot of
// another.
func FIFO(postings []posting.Posting) []posting.Posting {
	byCommodity := make(map[string][]posting.Posting)
	order := make([]string, 0)
	for _, p := range postings {
		if _, found := byCommodity[p.Commodity]; !found {
			order = append(order, p.Commodity)
		}
		byCommodity[p.Commodity] = append(byCommodity[p.Commodity], p)
	}

	remaining := make([]posting.Posting, 0, len(postings))
	for _, commodity := range order {
		remaining = append(remaining, fifoSingleCommodity(byCommodity[commodity])...)
	}

	sort.SliceStable(remaining, func(i, j int) bool {
		if remaining[i].Date.Equal(remaining[j].Date) {
			return remaining[i].ID < remaining[j].ID
		}
		return remaining[i].Date.Before(remaining[j].Date)
	})

	return remaining
}

func fifoSingleCommodity(postings []posting.Posting) []posting.Posting {
	available := make([]posting.Posting, 0, len(postings))
	head := 0
	for _, p := range postings {
		if utils.IsCurrency(p.Commodity) {
			if p.Amount.GreaterThan(decimal.Zero) {
				available = append(available, p)
			} else {
				amount := p.Amount.Neg()
				for amount.GreaterThan(decimal.Zero) && head < len(available) {
					first := available[head]
					if first.Amount.GreaterThan(amount) {
						first.AddAmount(amount.Neg())
						available[head] = first
						amount = decimal.Zero
					} else {
						amount = amount.Sub(first.Amount)
						head++
					}
				}
			}
		} else {
			if p.Quantity.GreaterThan(decimal.Zero) {
				available = append(available, p)
			} else {
				quantity := p.Quantity.Neg()
				for quantity.GreaterThan(decimal.Zero) && head < len(available) {
					first := available[head]
					if first.Quantity.GreaterThan(quantity) {
						first.AddQuantity(quantity.Neg())
						available[head] = first
						quantity = decimal.Zero
					} else {
						quantity = quantity.Sub(first.Quantity)
						head++
					}
				}
			}
		}
	}

	return available[head:]
}

func CostBalance(postings []posting.Posting) decimal.Decimal {
	byAccount := lo.GroupBy(postings, func(p posting.Posting) string { return p.Account })
	return utils.SumBy(lo.Values(byAccount), func(ps []posting.Posting) decimal.Decimal {
		return utils.SumBy(FIFO(ps), func(p posting.Posting) decimal.Decimal {
			return p.Amount
		})
	})

}

func CurrentBalance(postings []posting.Posting) decimal.Decimal {
	return utils.SumBy(postings, func(p posting.Posting) decimal.Decimal {
		return p.MarketAmount
	})
}

func CurrentBalanceOn(db *gorm.DB, postings []posting.Posting, date time.Time) decimal.Decimal {
	return utils.SumBy(postings, func(p posting.Posting) decimal.Decimal {
		return service.GetMarketPrice(db, p, date)
	})
}

func CostSum(postings []posting.Posting) decimal.Decimal {
	return utils.SumBy(postings, func(p posting.Posting) decimal.Decimal {
		return p.Amount
	})
}

type Point struct {
	Date  time.Time       `json:"date"`
	Value decimal.Decimal `json:"value"`
}

func RunningBalance(db *gorm.DB, postings []posting.Posting) []Point {
	SortAsc(postings)
	var series []Point

	if len(postings) == 0 {
		return series
	}

	var p posting.Posting
	accumulator := make(map[string]decimal.Decimal)

	end := utils.EndOfToday()
	for start := utils.BeginningOfDay(postings[0].Date); start.Before(end); start = utils.BeginningOfDay(start.AddDate(0, 0, 1)) {
		for len(postings) > 0 && (postings[0].Date.Before(start) || postings[0].Date.Equal(start)) {
			p, postings = postings[0], postings[1:]
			accumulator[p.Commodity] = accumulator[p.Commodity].Add(p.Quantity)
		}

		balance := decimal.Zero

		for commodity, quantity := range accumulator {
			if utils.IsCurrency(commodity) {
				balance = balance.Add(quantity)
			} else {
				price, found := service.FindUnitPrice(db, commodity, start)
				if found && price.Value.GreaterThan(decimal.Zero) {
					balance = balance.Add(quantity.Mul(price.Value))
				} else {
					balance = balance.Add(quantity)
				}
			}
		}
		series = append(series, Point{Date: start, Value: balance})
	}
	return series
}

func SortTransactionAsc(transactions []transaction.Transaction) []transaction.Transaction {
	sort.Slice(transactions, func(i, j int) bool { return transactions[i].Date.Before(transactions[j].Date) })
	return transactions
}

func SortAsc(postings []posting.Posting) []posting.Posting {
	sort.Slice(postings, func(i, j int) bool { return postings[i].Date.Before(postings[j].Date) })
	return postings
}

func SortDesc(postings []posting.Posting) []posting.Posting {
	sort.Slice(postings, func(i, j int) bool { return postings[i].Date.After(postings[j].Date) })
	return postings
}

func PopulateBalance(postings []posting.Posting) []posting.Posting {
	SortAsc(postings)
	accumulator := make(map[string]decimal.Decimal)

	for i, p := range postings {
		key := p.Account + "\x00" + p.Commodity
		accumulator[key] = accumulator[key].Add(p.Quantity)
		postings[i].Balance = accumulator[key]
	}
	return postings
}

func GroupByAccount(posts []posting.Posting) map[string][]posting.Posting {
	return lo.GroupBy(posts, func(post posting.Posting) string {
		return post.Account
	})
}

func GroupByMonthlyBillingCycle(postsings []posting.Posting, billDate int) map[string][]posting.Posting {
	return lo.GroupBy(postsings, func(p posting.Posting) string {
		effectiveBillDay := billDate
		lastDay := time.Date(p.Date.Year(), p.Date.Month()+1, 0, 0, 0, 0, 0, p.Date.Location()).Day()
		if effectiveBillDay > lastDay {
			effectiveBillDay = lastDay
		}
		if p.Date.Day() > effectiveBillDay {
			return utils.BeginningOfMonth(p.Date).AddDate(0, 1, 0).Format("2006-01")
		}
		return p.Date.Format("2006-01")
	})
}
