package accounting

import (
	"sync"
	"sync/atomic"

	"github.com/ananthakumaran/paisa/internal/model/posting"
	"golang.org/x/exp/slices"
	"gorm.io/gorm"
)

// The cache is an immutable snapshot behind an atomic pointer. Clear never
// copies a live sync.Once or mutates a map that readers may be traversing.
var (
	acache     atomic.Pointer[[]string]
	acacheOnce sync.Mutex
)

func AllAccounts(db *gorm.DB) []string {
	if cached := acache.Load(); cached != nil {
		return *cached
	}

	acacheOnce.Lock()
	defer acacheOnce.Unlock()
	if cached := acache.Load(); cached != nil {
		return *cached
	}

	var accounts []string
	if err := db.Model(&posting.Posting{}).Distinct().Order("account").Pluck("Account", &accounts).Error; err != nil {
		return accounts
	}
	acache.Store(&accounts)
	return accounts
}

func IsLeafAccount(db *gorm.DB, account string) bool {
	return slices.Contains(AllAccounts(db), account)
}

func ClearCache() {
	acache.Store(nil)
}
