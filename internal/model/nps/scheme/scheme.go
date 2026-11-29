package scheme

import (
	"fmt"

	"github.com/ananthakumaran/paisa/internal/model/price"
	"github.com/samber/lo"
	"gorm.io/gorm"
)

type Scheme struct {
	ID         uint `gorm:"primaryKey" json:"id"`
	PFMName    string
	SchemeID   string
	SchemeName string
}

func (Scheme) TableName() string {
	return "nps_schemes"
}

func Count(db *gorm.DB) int64 {
	var count int64
	db.Model(&Scheme{}).Count(&count)
	return count
}

func UpsertAll(db *gorm.DB, schemes []*Scheme) error {
	if len(schemes) == 0 {
		return fmt.Errorf("scheme: refusing to replace the scheme table with an empty response")
	}
	return db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("DELETE FROM nps_schemes").Error; err != nil {
			return err
		}
		rows := make([]Scheme, 0, len(schemes))
		for _, scheme := range schemes {
			if scheme != nil {
				rows = append(rows, *scheme)
			}
		}
		return tx.CreateInBatches(&rows, 500).Error
	})
}

func GetPFMCompletions(db *gorm.DB) []price.AutoCompleteItem {
	var pfms []string
	db.Model(&Scheme{}).Distinct().Pluck("PFMName", &pfms)
	return lo.Map(pfms, func(pfm string, _ int) price.AutoCompleteItem {
		return price.AutoCompleteItem{Label: pfm, ID: pfm}
	})
}

func GetSchemeNameCompletions(db *gorm.DB, pfm string) []price.AutoCompleteItem {
	var schemes []Scheme
	db.Model(&Scheme{}).Where("pfm_name = ?", pfm).Find(&schemes)
	return lo.Map(schemes, func(scheme Scheme, _ int) price.AutoCompleteItem {
		return price.AutoCompleteItem{Label: scheme.SchemeName, ID: scheme.SchemeID}
	})
}
