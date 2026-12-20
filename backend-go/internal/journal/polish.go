package journal

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"lefit/backend/internal/privacy"
	"lefit/backend/internal/safety"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/go-sql-driver/mysql"
	"gorm.io/gorm"

	"lefit/backend/internal/ai"
	"lefit/backend/internal/common/apperr"
	"lefit/backend/internal/common/response"
)

func (s service) polish(c *gin.Context, db *gorm.DB, uid uint64, date string) (any, error) {
	var req struct {
		Version uint64 `json:"version"`
		Note    string `json:"note"`
	}
	if c.ShouldBindJSON(&req) != nil || utf8.RuneCountInString(req.Note) > 200 {
		return nil, apperr.ErrInvalidInput
	}
	if safety.Disabled("journal") {
		return nil, apperr.ErrAICapabilityNotAvailable
	}
	if advice := safety.Decision(req.Note); advice != "" {
		return nil, apperr.ErrInvalidInput.WithFields([]apperr.FieldError{{Field: "note", Message: advice}})
	}
	facts := ai.JournalFacts{Note: strings.TrimSpace(req.Note)}
	err := db.Transaction(func(tx *gorm.DB) error {
		p, err := load(tx, uid, date)
		if err != nil {
			return err
		}
		if p.Version != req.Version {
			return apperr.ErrJournalConflict
		}
		for _, l := range p.Layers {
			if l.FileID != nil && l.CheckinID == nil {
				facts.Photos++
			}
		}
		return tx.Raw(`SELECT COUNT(*) FROM food_checkins c WHERE c.user_id=? AND c.checkin_date=?
   AND EXISTS(SELECT 1 FROM food_checkin_items i WHERE i.checkin_id=c.id AND i.category='food')`, uid, date).Scan(&facts.FoodRecords).Error
	})
	if err != nil {
		return nil, err
	}
	if facts.Note == "" && facts.FoodRecords == 0 && facts.Photos == 0 {
		return nil, apperr.ErrInvalidInput
	}

	// Reserve before the network call. Even an ambiguous timeout must not cause
	// a second bill. Layout-only edits retain the same model input digest.
	raw, _ := json.Marshal(facts)
	digest := sha256.Sum256(append(raw, privacy.Token(c.Request.Context())...))
	reference := fmt.Sprintf("draft-%x", digest[:10])
	key := []any{uid, date, digest[:]}
	err = db.Exec("INSERT INTO journal_polishes(user_id,journal_date,digest) VALUES(?,?,?)", key...).Error
	var dup *mysql.MySQLError
	const where = " WHERE user_id=? AND journal_date=? AND digest=?"
	if errors.As(err, &dup) && dup.Number == 1062 {
		var cached string
		if err = db.Raw("SELECT COALESCE(result,'') FROM journal_polishes"+where, key...).Scan(&cached).Error; err != nil {
			return nil, err
		}
		if safety.Decision(cached) != "" {
			return nil, apperr.ErrAIInvalidOutput
		}
		return gin.H{"reference": reference, "draft": cached, "reused": true}, nil
	}
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 12*time.Second)
	defer cancel()
	draft, err := s.client.PolishJournal(ctx, response.RequestID(c), facts)
	if errors.Is(err, apperr.ErrAIInvalidOutput) || safety.Decision(draft) != "" {
		return nil, apperr.ErrAIInvalidOutput
	}
	if err != nil || strings.TrimSpace(draft) == "" || utf8.RuneCountInString(draft) > 300 {
		return gin.H{"draft": "", "reused": false}, nil
	}
	if privacy.Bound(ctx) && privacy.Check(ctx) != nil {
		return nil, privacy.Changed
	}
	result := db.Table("journal_polishes").Scopes(privacy.Fence(ctx)).Where("user_id=? AND journal_date=? AND digest=?", key...).Update("result", draft)
	if result.Error != nil {
		return nil, result.Error
	}
	if result.RowsAffected == 0 {
		return nil, privacy.Changed
	}
	return gin.H{"reference": reference, "draft": draft, "reused": false}, nil
}
