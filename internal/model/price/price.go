package price

import (
	"fmt"
	"sort"
	"sync"
	"time"

	"gorm.io/gorm"

	"github.com/ananthakumaran/paisa/internal/config"
	"github.com/google/btree"
	"github.com/shopspring/decimal"
)

type Price struct {
	ID            uint                 `gorm:"primaryKey" json:"id"`
	Date          time.Time            `gorm:"index" json:"date"`
	CommodityType config.CommodityType `json:"commodity_type"`
	CommodityID   string               `json:"commodity_id"`
	CommodityName string               `gorm:"index" json:"commodity_name"`
	Value         decimal.Decimal      `json:"value"`
}

// upsertMu serializes price writes. SQLite allows only one writer at a time,
// and all price persistence shares the same connection pool.
var upsertMu sync.Mutex

func (p Price) Less(o btree.Item) bool {
	return p.Date.Before(o.(Price).Date)
}

// LockWrites serializes a caller-owned price transaction with provider upserts.
// The returned function releases the lock.
func LockWrites() func() {
	upsertMu.Lock()
	return upsertMu.Unlock
}

func DeleteAll(db *gorm.DB) error {
	err := db.Exec("DELETE FROM prices").Error
	if err != nil {
		return err
	}
	return nil
}

// identityFilter scopes rows to one commodity. The ID (provider code) is the
// stable identity; the name fallback only exists for rows written before IDs
// were populated.
func identityFilter(commodityType config.CommodityType, commodityName, commodityID string) (string, []any) {
	if commodityID == "" {
		return "commodity_type = ? and commodity_name = ?", []any{commodityType, commodityName}
	}
	return "commodity_type = ? and commodity_id = ?", []any{commodityType, commodityID}
}

// LatestDate returns the most recent stored price date for a commodity.
func LatestDate(db *gorm.DB, commodityType config.CommodityType, commodityName, commodityID string) (time.Time, bool, error) {
	var latest Price
	query, args := identityFilter(commodityType, commodityName, commodityID)
	err := db.Where(query, args...).
		Order("date desc").
		Limit(1).
		Find(&latest).Error
	if err != nil {
		return time.Time{}, false, err
	}
	if latest.ID == 0 {
		return time.Time{}, false, nil
	}
	return latest.Date, true, nil
}

// DateRange returns the stored min/max date for a commodity.
func DateRange(db *gorm.DB, commodityType config.CommodityType, commodityName, commodityID string) (time.Time, time.Time, bool, error) {
	query, args := identityFilter(commodityType, commodityName, commodityID)
	var first, last Price
	if err := db.Where(query, args...).Order("date asc").Limit(1).Find(&first).Error; err != nil {
		return time.Time{}, time.Time{}, false, err
	}
	if first.ID == 0 {
		return time.Time{}, time.Time{}, false, nil
	}
	if err := db.Where(query, args...).Order("date desc").Limit(1).Find(&last).Error; err != nil {
		return time.Time{}, time.Time{}, false, err
	}
	return first.Date, last.Date, true, nil
}

// UpsertMerged persists a validated price series for one commodity. When
// replaceAll is false, prices are merged into the existing history by date, so
// a partial provider response can never delete rows it omitted. An empty
// response is only rejected for a full replacement; callers that merge can
// treat it as a no-op.
func UpsertMerged(db *gorm.DB, commodityType config.CommodityType, commodityName, commodityID string, prices []*Price, replaceAll bool) error {
	upsertMu.Lock()
	defer upsertMu.Unlock()

	if len(prices) == 0 {
		if replaceAll {
			return fmt.Errorf("price: refusing to replace prices for %s with an empty response", commodityName)
		}
		return nil
	}

	merged := make(map[int64]Price, len(prices))

	if !replaceAll {
		var existing []Price
		query, args := identityFilter(commodityType, commodityName, commodityID)
		err := db.Where(query, args...).Find(&existing).Error
		if err != nil {
			return err
		}
		for _, p := range existing {
			merged[p.Date.UTC().UnixNano()] = p
		}
	}

	for i, p := range prices {
		if p == nil {
			return fmt.Errorf("price: nil price at index %d for %s", i, commodityName)
		}
		if p.Date.IsZero() {
			return fmt.Errorf("price: zero date at index %d for %s", i, commodityName)
		}

		row := *p
		row.ID = 0
		row.CommodityType = commodityType
		row.CommodityID = commodityID
		row.CommodityName = commodityName
		merged[row.Date.UTC().UnixNano()] = row
	}

	rows := make([]Price, 0, len(merged))
	for _, p := range merged {
		rows = append(rows, p)
	}
	sort.Slice(rows, func(i, j int) bool {
		return rows[i].Date.Before(rows[j].Date)
	})

	return db.Transaction(func(tx *gorm.DB) error {
		query, args := identityFilter(commodityType, commodityName, commodityID)
		if err := tx.Where(query, args...).Delete(&Price{}).Error; err != nil {
			return err
		}

		return tx.CreateInBatches(&rows, 500).Error
	})
}

func UpsertAllByTypeNameAndID(db *gorm.DB, commodityType config.CommodityType, commodityName string, commodityID string, prices []*Price) error {
	return UpsertMerged(db, commodityType, commodityName, commodityID, prices, true)
}

// ReplaceAllByType replaces every price of a commodity type inside an already
// open transaction. It does not take the writer lock; callers that need it use
// UpsertAllByType.
func ReplaceAllByType(tx *gorm.DB, commodityType config.CommodityType, prices []Price) error {
	if err := tx.Delete(&Price{}, "commodity_type = ?", commodityType).Error; err != nil {
		return err
	}
	if len(prices) == 0 {
		return nil
	}
	return tx.CreateInBatches(&prices, 500).Error
}

// UpsertAllByType replaces every price of a commodity type. It is a full
// replacement even for an empty set: journal prices (config.Unknown) are the
// source of truth, so a journal without prices must clear the old rows.
func UpsertAllByType(db *gorm.DB, commodityType config.CommodityType, prices []Price) error {
	upsertMu.Lock()
	defer upsertMu.Unlock()

	return db.Transaction(func(tx *gorm.DB) error {
		return ReplaceAllByType(tx, commodityType, prices)
	})
}
