package service

import (
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/ananthakumaran/paisa/internal/model/posting"
	"github.com/ananthakumaran/paisa/internal/model/transaction"
	"github.com/ananthakumaran/paisa/internal/query"
	"github.com/ananthakumaran/paisa/internal/utils"
	"github.com/samber/lo"
	"gorm.io/gorm"
)

type postingByDay map[int64][]posting.Posting

var (
	icache       atomic.Pointer[postingByDay]
	icacheOnce   sync.Mutex
	icacheLoaded bool

	irepaymentCache       atomic.Pointer[postingByDay]
	irepaymentCacheOnce   sync.Mutex
	irepaymentCacheLoaded bool
)

func loadInterestCache(db *gorm.DB) postingByDay {
	postings := query.Init(db).Like("Income:Interest:%").All()
	return lo.GroupBy(postings, func(p posting.Posting) int64 { return p.Date.Unix() })
}

func loadInterestRepaymentCache(db *gorm.DB) postingByDay {
	postings := query.Init(db).Like("Expenses:Interest:%").All()
	return lo.GroupBy(postings, func(p posting.Posting) int64 { return p.Date.Unix() })
}

func interestPostings(db *gorm.DB) postingByDay {
	if cached := icache.Load(); cached != nil {
		return *cached
	}
	icacheOnce.Lock()
	defer icacheOnce.Unlock()
	if cached := icache.Load(); cached != nil {
		return *cached
	}
	loaded := loadInterestCache(db)
	icache.Store(&loaded)
	icacheLoaded = true
	return loaded
}

func interestRepaymentPostings(db *gorm.DB) postingByDay {
	if cached := irepaymentCache.Load(); cached != nil {
		return *cached
	}
	irepaymentCacheOnce.Lock()
	defer irepaymentCacheOnce.Unlock()
	if cached := irepaymentCache.Load(); cached != nil {
		return *cached
	}
	loaded := loadInterestRepaymentCache(db)
	irepaymentCache.Store(&loaded)
	irepaymentCacheLoaded = true
	return loaded
}

func ClearInterestCache() {
	icache.Store(nil)
	irepaymentCache.Store(nil)
	icacheLoaded = false
	irepaymentCacheLoaded = false
}

func CapitalGainsSourceAccount(account string) string {
	parts := strings.Split(account, ":")
	return "Assets:" + strings.Join(parts[2:], ":")
}

func CapitalGainsAccount(account string) string {
	parts := strings.Split(account, ":")
	return "Income:CapitalGains:" + strings.Join(parts[1:], ":")
}

func IsCapitalGains(p posting.Posting) bool {
	if utils.IsParent(p.Account, "Income:CapitalGains") {
		return true
	}

	return false
}

func IsRefund(p posting.Posting) bool {
	if utils.IsParent(p.Account, "Income:Refund") {
		return true
	}

	return false
}

func IsStockSplit(db *gorm.DB, p posting.Posting) bool {
	if utils.IsCurrency(p.Commodity) {
		return false
	}

	t, found := transaction.GetById(db, p.TransactionID)
	if !found {
		return false
	}

	for _, tp := range t.Postings {
		if utils.IsCurrency(tp.Commodity) || tp.Account != p.Account {
			return false
		}
	}
	return true
}

func IsSellWithCapitalGains(db *gorm.DB, p posting.Posting) bool {
	if utils.IsCurrency(p.Commodity) {
		return false
	}

	t, found := transaction.GetById(db, p.TransactionID)
	if !found {
		return false
	}

	return slices.ContainsFunc(t.Postings, IsCapitalGains)
}

func IsContraPostingRefund(db *gorm.DB, p posting.Posting) bool {
	t, found := transaction.GetById(db, p.TransactionID)
	if !found {
		return false
	}

	return slices.ContainsFunc(t.Postings, IsRefund)
}

func IsInterestRepayment(db *gorm.DB, p posting.Posting) bool {
	if !utils.IsCurrency(p.Commodity) {
		return false
	}

	if strings.HasPrefix(p.Account, "Expenses:Interest:") {
		return true
	}

	for _, ip := range interestRepaymentPostings(db)[p.Date.Unix()] {

		if ip.Date.Equal(p.Date) &&
			ip.Amount.Neg().Equal(p.Amount) &&
			ip.Payee == p.Payee {
			return true
		}
	}

	return false
}

func IsInterest(db *gorm.DB, p posting.Posting) bool {
	if !utils.IsCurrency(p.Commodity) {
		return false
	}

	for _, ip := range interestPostings(db)[p.Date.Unix()] {

		if ip.Date.Equal(p.Date) &&
			ip.Amount.Neg().Equal(p.Amount) &&
			ip.Payee == p.Payee {
			return true
		}
	}

	return false
}
