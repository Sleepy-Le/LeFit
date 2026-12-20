// Package terms owns the required account confirmations. Each value identifies
// an immutable text revision, independent of the other two confirmations.
package terms

import (
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"lefit/backend/internal/common/apperr"
)

const RightsOnly = "terms_rights_only"

type Versions map[string]string

func Current() Versions {
	return Versions{"terms": "2026-12-18", "privacy": "2026-12-19.25", "adult": "2026-12-18"}
}

func (required Versions) Check(sent Versions) error {
	current := Current()
	for kind, version := range sent {
		if current[kind] == "" || version != current[kind] {
			return apperr.ErrTermsChanged
		}
	}
	for kind := range required {
		if sent[kind] == "" {
			return apperr.ErrTermsRequired
		}
	}
	return nil
}

type Confirmation struct {
	UserID  uint64
	Kind    string
	Version string
}

func (Confirmation) TableName() string { return "user_confirmations" }

func Pending(db *gorm.DB, id uint64) (Versions, error) {
	var rows []Confirmation
	if err := db.Where("user_id = ?", id).Find(&rows).Error; err != nil {
		return nil, err
	}
	missing := Current()
	for _, row := range rows {
		if missing[row.Kind] == row.Version {
			delete(missing, row.Kind)
		}
	}
	return missing, nil
}

// Fixed lock order for concurrent retries. MySQL assigns the first timestamp.
func Save(db *gorm.DB, id uint64, versions Versions) error {
	var rows []Confirmation
	for _, kind := range []string{"terms", "privacy", "adult"} {
		if v := versions[kind]; v != "" {
			rows = append(rows, Confirmation{id, kind, v})
		}
	}
	if len(rows) == 0 {
		return nil
	}
	return db.Clauses(clause.OnConflict{DoNothing: true}).Create(&rows).Error
}
