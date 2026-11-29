package cii

import (
	"fmt"

	log "github.com/sirupsen/logrus"
	"gorm.io/gorm"
)

type CII struct {
	ID                 uint   `gorm:"primaryKey" json:"id"`
	FinancialYear      string `json:"financial_year"`
	CostInflationIndex uint   `json:"cost_inflation_index"`
}

// UpsertAll replaces the fetched CII table. An empty response is rejected so
// a provider glitch cannot erase the tax data the capital-gains report needs.
func UpsertAll(db *gorm.DB, ciis []*CII) error {
	if len(ciis) == 0 {
		return fmt.Errorf("cii: refusing to replace the index table with an empty response")
	}

	return db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("DELETE FROM ciis").Error; err != nil {
			return err
		}
		rows := make([]CII, 0, len(ciis))
		for _, cii := range ciis {
			if cii != nil {
				rows = append(rows, *cii)
			}
		}
		return tx.CreateInBatches(&rows, 500).Error
	})
}

// GetIndex resolves the index for a financial year. A missing year falls back
// to the nearest earlier index; only when no index exists at all is an error
// returned, so callers can skip indexation instead of dividing by zero or
// terminating the server.
func GetIndex(db *gorm.DB, financialYear string) (uint, error) {
	var cii CII
	result := db.Where("financial_year = ?", financialYear).First(&cii)
	if result.Error == gorm.ErrRecordNotFound {
		log.Warnf("Cost Inflation Index not found for %s. Falling back to the nearest earlier value", financialYear)
		result = db.Where("financial_year <= ?", financialYear).Order("financial_year desc").First(&cii)
	}
	if result.Error != nil {
		return 0, result.Error
	}
	if cii.CostInflationIndex == 0 {
		return 0, fmt.Errorf("cii: invalid zero index for financial year %s", cii.FinancialYear)
	}
	return cii.CostInflationIndex, nil
}
