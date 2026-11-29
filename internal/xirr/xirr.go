package xirr

import (
	"math"
	"sort"
	"time"

	"github.com/samber/lo"
	"github.com/shopspring/decimal"
	log "github.com/sirupsen/logrus"
)

func daysBetween(start, end time.Time) float64 {
	const millisecondsPerDay = 1000 * 60 * 60 * 24
	millisBetween := end.Sub(start).Milliseconds()
	return float64(millisBetween) / millisecondsPerDay
}

type Transaction struct {
	Years  float64
	Amount float64
}

type Cashflow struct {
	Date   time.Time
	Amount float64
}

func newtonXIRR(transactions []Transaction, initialGuess float64) (float64, bool) {
	x := initialGuess
	const MAX_TRIES = 100
	const EPSILON = 1.0e-6

	for range MAX_TRIES {
		fxs := 0.0
		dfxs := 0.0
		for _, tx := range transactions {
			fx := tx.Amount / (math.Pow(1.0+x, tx.Years))
			dfx := (-tx.Years * tx.Amount) / (math.Pow(1.0+x, tx.Years+1))
			fxs += fx
			dfxs += dfx
		}

		xNew := x - fxs/dfxs
		if math.IsNaN(xNew) {
			return 0, false
		}
		epsilon := math.Abs(xNew - x)
		if epsilon <= EPSILON {
			return x, true
		}
		x = xNew
	}
	return 0, false
}

func calculateXIRR(transactions []Transaction, initialGuess float64) float64 {
	if x, ok := newtonXIRR(transactions, initialGuess); ok {
		return x
	}

	// Fall back to a bracketing search. The old fixed grid stopped at 100 %
	// and could not reach the answer for real portfolios either.
	npv := func(rate float64) float64 {
		sum := 0.0
		for _, tx := range transactions {
			sum += tx.Amount / math.Pow(1+rate, tx.Years)
		}
		return sum
	}

	previousRate := -0.9999
	previousValue := npv(previousRate)
	for rate := -0.95; rate <= 10.0; rate += 0.05 {
		value := npv(rate)
		if value == 0 {
			return rate
		}
		if (previousValue < 0 && value > 0) || (previousValue > 0 && value < 0) {
			low, high := previousRate, rate
			lowValue := previousValue
			for range 100 {
				mid := (low + high) / 2
				midValue := npv(mid)
				if (lowValue < 0) == (midValue < 0) {
					low = mid
					lowValue = midValue
				} else {
					high = mid
				}
			}
			return (low + high) / 2
		}
		previousRate = rate
		previousValue = value
	}

	log.Warn("XIRR didn't converge")
	return 0
}

func XIRR(cashflows []Cashflow) decimal.Decimal {
	if len(cashflows) == 0 {
		return decimal.Zero
	}

	sort.Slice(cashflows, func(i, j int) bool { return cashflows[i].Date.Before(cashflows[j].Date) })
	transactions := lo.Map(cashflows, func(cf Cashflow, _ int) Transaction {
		return Transaction{
			Years:  daysBetween(cashflows[0].Date, cf.Date) / 365,
			Amount: cf.Amount,
		}
	})
	return decimal.NewFromFloat(calculateXIRR(transactions, 0.1) * 100).Round(2)
}
