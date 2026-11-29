package transaction

import (
	"sync"
	"sync/atomic"
	"time"

	"github.com/ananthakumaran/paisa/internal/model/posting"
	"github.com/ananthakumaran/paisa/internal/query"
	"github.com/samber/lo"
	"gorm.io/gorm"
)

type Transaction struct {
	ID           string            `json:"id"`
	Date         time.Time         `json:"date"`
	Payee        string            `json:"payee"`
	Postings     []posting.Posting `json:"postings"`
	TagRecurring string            `json:"tag_recurring"`
	TagPeriod    string            `json:"tag_period"`
	BeginLine    uint64            `json:"beginLine"`
	EndLine      uint64            `json:"endLine"`
	FileName     string            `json:"fileName"`
	Note         string            `json:"note"`
}

var (
	tcache     atomic.Pointer[map[string]Transaction]
	tcacheOnce sync.Mutex
)

func loadTransactionCache(db *gorm.DB) map[string]Transaction {
	postings := query.Init(db).All()
	transactions := make(map[string]Transaction)

	for _, t := range Build(postings) {
		transactions[t.ID] = t
	}
	return transactions
}

func GetById(db *gorm.DB, id string) (Transaction, bool) {
	cached := tcache.Load()
	if cached == nil {
		tcacheOnce.Lock()
		cached = tcache.Load()
		if cached == nil {
			loaded := loadTransactionCache(db)
			cached = &loaded
			tcache.Store(cached)
		}
		tcacheOnce.Unlock()
	}
	t, found := (*cached)[id]
	return t, found
}

func ClearCache() {
	tcache.Store(nil)
}

func Build(postings []posting.Posting) []Transaction {
	grouped := lo.GroupBy(postings, func(p posting.Posting) string { return p.TransactionID })
	return lo.Map(lo.Values(grouped), func(ps []posting.Posting, _ int) Transaction {
		sample := ps[0]
		var tagRecurring string
		var tagPeriod string
		for _, p := range ps {
			if p.TagRecurring != "" {
				tagRecurring = p.TagRecurring
			}

			if p.TagPeriod != "" {
				tagPeriod = p.TagPeriod
			}
		}
		return Transaction{
			ID:           sample.TransactionID,
			Date:         sample.Date,
			Payee:        sample.Payee,
			Postings:     ps,
			TagRecurring: tagRecurring,
			TagPeriod:    tagPeriod,
			BeginLine:    sample.TransactionBeginLine,
			EndLine:      sample.TransactionEndLine,
			Note:         sample.TransactionNote,
			FileName:     sample.FileName,
		}
	})

}
