package server

import (
	"time"

	"github.com/ananthakumaran/paisa/internal/accounting"
	"github.com/ananthakumaran/paisa/internal/config"
	"github.com/ananthakumaran/paisa/internal/model/posting"
	"github.com/ananthakumaran/paisa/internal/model/transaction"
	"github.com/ananthakumaran/paisa/internal/query"
	"github.com/ananthakumaran/paisa/internal/service"
	"github.com/ananthakumaran/paisa/internal/utils"
	"github.com/samber/lo"
	"github.com/shopspring/decimal"
	log "github.com/sirupsen/logrus"
	"gorm.io/gorm"
)

type CreditCardSummary struct {
	Account        string                                `json:"account"`
	Network        string                                `json:"network"`
	Number         string                                `json:"number"`
	Balance        decimal.Decimal                       `json:"balance"`
	Bills          []CreditCardBill                      `json:"bills"`
	CreditLimit    decimal.Decimal                       `json:"creditLimit"`
	YearlySpends   map[string]map[string]decimal.Decimal `json:"yearlySpends"`
	ExpirationDate time.Time                             `json:"expirationDate"`
}

type CreditCardBill struct {
	StatementStartDate   time.Time       `json:"statementStartDate"`
	StatementEndDate     time.Time       `json:"statementEndDate"`
	DueDate              time.Time       `json:"dueDate"`
	PaidDate             *time.Time      `json:"paidDate"`
	Credits              decimal.Decimal `json:"credits"`
	Debits               decimal.Decimal `json:"debits"`
	DebitsRunningBalance decimal.Decimal
	OpeningBalance       decimal.Decimal           `json:"openingBalance"`
	ClosingBalance       decimal.Decimal           `json:"closingBalance"`
	Postings             []posting.Posting         `json:"postings"`
	Transactions         []transaction.Transaction `json:"transactions"`
}

func GetCreditCards(deps Deps) CreditCardsResponse {
	db := deps.DB
	creditCards := []CreditCardSummary{}

	for _, creditCardConfig := range deps.Config.Get().CreditCards {
		ps := query.Init(db).Where("account = ?", creditCardConfig.Account).All()
		creditCards = append(creditCards, buildCreditCard(db, creditCardConfig, ps, false, deps.Config))
	}

	return CreditCardsResponse{CreditCards: creditCards}
}

func GetCreditCard(deps Deps, account string) CreditCardResponse {
	db := deps.DB
	for _, creditCardConfig := range deps.Config.Get().CreditCards {
		if creditCardConfig.Account == account {
			ps := query.Init(db).Where("account = ?", creditCardConfig.Account).All()
			creditCard := buildCreditCard(db, creditCardConfig, ps, true, deps.Config)
			return CreditCardResponse{CreditCard: &creditCard, Found: true}
		}
	}

	return CreditCardResponse{Found: false}
}

func yearlySpends(db *gorm.DB, date time.Time, postings []posting.Posting) map[string]map[string]decimal.Decimal {
	yearlySpends := make(map[string]map[string]decimal.Decimal)
	for year, ps := range utils.GroupByYearCutoffAt(postings, date) {
		spends := lo.Filter(ps, func(p posting.Posting, _ int) bool {
			return p.Amount.IsNegative() || service.IsContraPostingRefund(db, p)
		})

		yearlySpends[year] = make(map[string]decimal.Decimal)
		for month, ps := range utils.GroupByMonth(spends) {
			yearlySpends[year][month] = accounting.CostSum(ps).Neg()
		}
	}
	return yearlySpends
}

func buildCreditCard(db *gorm.DB, creditCardConfig config.CreditCard, ps []posting.Posting, includePostings bool, store *config.Store) CreditCardSummary {
	bills := computeBills(db, creditCardConfig, ps, includePostings, store)
	balance := decimal.Zero
	if len(bills) > 0 {
		balance = bills[len(bills)-1].ClosingBalance
	}

	expirationDate, err := time.ParseInLocation("2006-01-02", creditCardConfig.ExpirationDate, store.TimeZone())
	if err != nil {
		log.Errorf("invalid credit card expiration date %q: %v", creditCardConfig.ExpirationDate, err)
	}

	ys := make(map[string]map[string]decimal.Decimal)
	if includePostings {
		ys = yearlySpends(db, expirationDate, ps)
	}
	return CreditCardSummary{
		Account:        creditCardConfig.Account,
		Network:        creditCardConfig.Network,
		Number:         creditCardConfig.Number,
		Balance:        balance,
		Bills:          bills,
		CreditLimit:    decimal.NewFromInt(int64(creditCardConfig.CreditLimit)),
		YearlySpends:   ys,
		ExpirationDate: expirationDate,
	}
}

func computeBills(db *gorm.DB, creditCardConfig config.CreditCard, ps []posting.Posting, includePostings bool, store *config.Store) []CreditCardBill {
	bills := []CreditCardBill{}

	grouped := accounting.GroupByMonthlyBillingCycle(ps, creditCardConfig.StatementEndDay)

	balance := decimal.Zero
	creditsRunningBalance := decimal.Zero
	debitsRunningBalance := decimal.Zero
	unpaidBill := 0

	for _, month := range utils.SortedKeys(grouped) {
		statementEndDate, err := time.ParseInLocation("2006-01", month, store.TimeZone())
		if err != nil {
			log.Errorf("invalid billing month %q: %v", month, err)
			continue
		}

		lastDay := time.Date(statementEndDate.Year(), statementEndDate.Month()+1, 0, 0, 0, 0, 0, statementEndDate.Location()).Day()
		statementEndDay := creditCardConfig.StatementEndDay
		if statementEndDay > lastDay {
			statementEndDay = lastDay
		}
		statementEndDate = time.Date(statementEndDate.Year(), statementEndDate.Month(), statementEndDay, 0, 0, 0, 0, statementEndDate.Location())
		statementStartDate := statementEndDate.AddDate(0, -1, 1)

		dueBase := utils.BeginningOfMonth(statementEndDate)
		if creditCardConfig.StatementEndDay >= creditCardConfig.DueDay {
			dueBase = dueBase.AddDate(0, 1, 0)
		}
		dueLastDay := time.Date(dueBase.Year(), dueBase.Month()+1, 0, 0, 0, 0, 0, dueBase.Location()).Day()
		dueDay := creditCardConfig.DueDay
		if dueDay > dueLastDay {
			dueDay = dueLastDay
		}
		dueDate := time.Date(dueBase.Year(), dueBase.Month(), dueDay, 0, 0, 0, 0, dueBase.Location())

		bill := CreditCardBill{
			StatementStartDate: statementStartDate,
			StatementEndDate:   statementEndDate,
			DueDate:            dueDate,
			OpeningBalance:     balance,
			Postings:           []posting.Posting{},
			Transactions:       []transaction.Transaction{},
		}

		transactionIDs := map[string]bool{}

		for _, p := range grouped[month] {
			balance = balance.Add(p.Amount.Neg())

			if p.Amount.IsPositive() {
				creditsRunningBalance = creditsRunningBalance.Add(p.Amount)
				bill.Credits = bill.Credits.Add(p.Amount)
				for unpaidBill < len(bills) {
					// Banks may round bills, leaving a remainder below one currency unit.
					remaining := bills[unpaidBill].DebitsRunningBalance.Sub(creditsRunningBalance)
					if remaining.LessThan(decimal.NewFromInt(1)) {
						paidDate := p.Date
						bills[unpaidBill].PaidDate = &paidDate
						unpaidBill++
					} else {
						break
					}
				}
			} else {
				bill.Debits = bill.Debits.Add(p.Amount.Neg())
				debitsRunningBalance = debitsRunningBalance.Add(p.Amount.Neg())
			}

			if includePostings {
				bill.Postings = append(bill.Postings, p)
				transactionIDs[p.TransactionID] = true
			}

		}

		bill.DebitsRunningBalance = debitsRunningBalance
		bill.ClosingBalance = balance
		bill.Transactions = lo.Map(lo.Keys(transactionIDs), func(id string, _ int) transaction.Transaction {
			t, _ := transaction.GetById(db, id)
			return t
		})
		accounting.SortTransactionAsc(bill.Transactions)
		bills = append(bills, bill)
	}

	return bills
}
