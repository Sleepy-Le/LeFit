package journal

import (
	"errors"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/go-sql-driver/mysql"
	"gorm.io/gorm"

	"lefit/backend/internal/common/apperr"
)

type Page struct {
	DraftOrigin string  `json:"draft_origin"`
	ID          uint64  `json:"-"`
	UserID      uint64  `json:"-"`
	JournalDate string  `json:"-"`
	Version     uint64  `json:"version"`
	Body        string  `json:"body"`
	Draft       string  `json:"draft"`
	Theme       string  `json:"theme"`
	Mood        string  `json:"mood"`
	Layers      []Layer `json:"layers" gorm:"-"`
}

func (Page) TableName() string { return "journal_pages" }

type Layer struct {
	PageID    uint64  `json:"-"`
	LayerID   string  `json:"id"`
	FileID    *uint64 `json:"file_id"`
	CheckinID *uint64 `json:"checkin_id"`
	Content   string  `json:"content"`
	Style     string  `json:"style"`
	X         float64 `json:"x"`
	Y         float64 `json:"y"`
	Scale     float64 `json:"scale"`
	Rotation  float64 `json:"rotation"`
	ZIndex    int     `json:"z_index"`
}

func (Layer) TableName() string { return "journal_layers" }

var layerKey = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,64}$`)

func (p Page) valid() bool {
	if len(p.Layers) > 100 || p.Layers == nil || utf8.RuneCountInString(p.Body) > 5000 || utf8.RuneCountInString(p.Draft) > 300 {
		return false
	}
	switch p.Theme {
	case "linen", "mint", "sky":
	default:
		return false
	}
	switch p.Mood {
	case "", "开心", "平静", "疲惫", "低落", "期待":
	default:
		return false
	}
	seen := map[string]bool{}
	for _, l := range p.Layers {
		if !layerKey.MatchString(l.LayerID) || seen[l.LayerID] ||
			l.X < 0 || l.X > 1 || l.Y < 0 || l.Y > 1 ||
			l.Scale <= 0 || l.Scale > 10 || l.Rotation < -360 || l.Rotation > 360 ||
			l.ZIndex < 0 || l.ZIndex > 1000 {
			return false
		}
		seen[l.LayerID] = true
		if l.FileID == nil {
			if l.CheckinID != nil || l.Style != "" || strings.TrimSpace(l.Content) == "" || utf8.RuneCountInString(l.Content) > 300 {
				return false
			}
		} else if *l.FileID == 0 || l.Content != "" || (l.Style != "pixel" && l.Style != "cutout" && l.Style != "original") {
			return false
		}
	}
	return true
}

// Revalidate on reads as well as writes, including soft deletion and date corrections.
const visibleLayers = `
 FROM journal_layers l JOIN journal_pages p ON p.id=l.page_id
 LEFT JOIN files f ON f.id=l.file_id AND f.owner_user_id=p.user_id AND f.deleted_at IS NULL
   AND f.variant='original' AND f.kind='image' AND f.purpose IN ('food_image','life_image') AND f.status='ready'
 LEFT JOIN food_checkins c ON c.id=l.checkin_id AND c.user_id=p.user_id
   AND c.checkin_date=p.journal_date AND c.original_file_id=f.id
 WHERE p.user_id=? AND (l.file_id IS NULL OR f.id IS NOT NULL)
   AND (l.checkin_id IS NULL OR c.id IS NOT NULL) `

func load(db *gorm.DB, uid uint64, date string) (Page, error) {
	p := Page{Layers: []Layer{}, Theme: "linen"}
	err := db.Where("user_id=? AND journal_date=?", uid, date).Take(&p).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return p, nil
	}
	if err != nil {
		return p, err
	}
	err = db.Raw("SELECT l.*"+visibleLayers+" AND p.id=? ORDER BY l.z_index,l.layer_id", uid, p.ID).Scan(&p.Layers).Error
	return p, err
}

func (s service) read(_ *gin.Context, db *gorm.DB, uid uint64, date string) (any, error) {
	var p Page
	styles := []struct {
		ID    uint64 `json:"id"`
		Style string `json:"style"`
	}{}
	err := db.Transaction(func(tx *gorm.DB) error {
		var err error
		p, err = load(tx, uid, date)
		if err != nil {
			return err
		}
		// Include each ready original even if the first sticker has not finished yet.
		return tx.Raw(`SELECT DISTINCT f.id, COALESCE(f.sticker_style,'original') AS style
    FROM food_checkins c JOIN files f ON (f.id=c.original_file_id OR f.parent_file_id=c.original_file_id)
    WHERE c.user_id=? AND c.checkin_date=? AND f.owner_user_id=c.user_id
      AND f.deleted_at IS NULL AND f.status='ready' AND f.purpose IN ('food_image','life_image','food_sticker')`, uid, date).Scan(&styles).Error
	})
	return gin.H{"page_id": p.ID, "page": p, "sources": styles}, err
}

func (s service) month(_ *gin.Context, db *gorm.DB, uid uint64, month string) (any, error) {
	type day struct {
		Date  string  `json:"date"`
		Mood  string  `json:"mood"`
		Cover *uint64 `json:"cover_file_id"`
	}
	days := []day{}
	err := db.Raw(`SELECT DATE_FORMAT(journal_date,'%Y-%m-%d') date, mood,
 (SELECT l.file_id `+visibleLayers+` AND l.page_id=outer_page.id AND l.file_id IS NOT NULL
 ORDER BY l.z_index DESC,l.layer_id DESC LIMIT 1) cover
 FROM journal_pages outer_page WHERE user_id=? AND journal_date BETWEEN ? AND LAST_DAY(?)
 ORDER BY journal_date`, uid, uid, month+"-01", month+"-01").Scan(&days).Error
	return gin.H{"items": days}, err
}

// Lock the parent rows before replacing any layer so a moved or deleted meal
// cannot be resurrected by a stale browser tab.
func checkReferences(tx *gorm.DB, p Page) error {
	for _, l := range p.Layers {
		if l.FileID == nil {
			continue
		}
		if l.CheckinID != nil {
			var id uint64
			err := tx.Raw("SELECT id FROM food_checkins WHERE user_id=? AND id=? AND checkin_date=? AND original_file_id=? FOR SHARE", p.UserID, *l.CheckinID, p.JournalDate, *l.FileID).Scan(&id).Error
			if err != nil {
				return err
			}
			if id == 0 {
				return apperr.ErrFoodCheckinNotFound
			}
		}
		var id uint64
		err := tx.Raw(`SELECT id FROM files WHERE owner_user_id=? AND id=? AND deleted_at IS NULL
    AND variant='original' AND kind='image' AND purpose IN ('food_image','life_image') AND status='ready' FOR SHARE`, p.UserID, *l.FileID).Scan(&id).Error
		if err != nil {
			return err
		}
		if id == 0 {
			return apperr.ErrFileNotFound
		}
	}
	return nil
}

func (s service) save(c *gin.Context, db *gorm.DB, uid uint64, date string) (any, error) {
	var p Page
	if c.ShouldBindJSON(&p) != nil || !p.valid() {
		return nil, apperr.ErrInvalidInput
	}
	p.UserID, p.JournalDate = uid, date
	err := db.Transaction(func(tx *gorm.DB) error {
		switch p.DraftOrigin {
		case "", "unknown", "rule", "manual", "user_corrected", "ai_generated":
		default:
			return apperr.ErrInvalidInput
		}
		var count int
		if p.Draft != "" {
			if err := tx.Raw("SELECT COUNT(*) FROM journal_polishes WHERE user_id=? AND journal_date=? AND BINARY result=BINARY ?", uid, date, p.Draft).Scan(&count).Error; err != nil {
				return err
			}
		}
		if count > 0 {
			p.DraftOrigin = "ai_generated"
		} else if p.DraftOrigin == "ai_generated" {
			p.DraftOrigin = "user_corrected"
		}
		if p.DraftOrigin == "" || p.Draft == "" {
			p.DraftOrigin = "unknown"
		}
		if err := checkReferences(tx, p); err != nil {
			return err
		}
		if p.Version == 0 {
			p.Version = 1
			err := tx.Create(&p).Error
			var dup *mysql.MySQLError
			if errors.As(err, &dup) && dup.Number == 1062 {
				return apperr.ErrJournalConflict
			}
			if err != nil {
				return err
			}
		} else {
			result := tx.Model(&Page{}).Where("user_id=? AND journal_date=? AND version=?", uid, date, p.Version).
				Updates(map[string]any{"version": gorm.Expr("version+1"), "body": p.Body, "draft": p.Draft, "draft_origin": p.DraftOrigin, "mood": p.Mood, "theme": p.Theme})
			if result.Error != nil {
				return result.Error
			}
			if result.RowsAffected != 1 {
				return apperr.ErrJournalConflict
			}
			p.Version++
			if err := tx.Model(&Page{}).Select("id").Where("user_id=? AND journal_date=?", uid, date).Scan(&p.ID).Error; err != nil {
				return err
			}
			if err := tx.Where("page_id=?", p.ID).Delete(&Layer{}).Error; err != nil {
				return err
			}
		}
		for i := range p.Layers {
			p.Layers[i].PageID = p.ID
		}
		if len(p.Layers) > 0 {
			return tx.Create(&p.Layers).Error
		}
		return nil
	})
	return gin.H{"page_id": p.ID, "version": p.Version}, err
}
