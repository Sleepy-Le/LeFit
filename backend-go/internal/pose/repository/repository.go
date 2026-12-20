package repository

import (
	"context"
	"errors"
	"lefit/backend/internal/privacy"
	"time"

	gomysql "github.com/go-sql-driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"gorm.io/gorm/logger"

	"lefit/backend/internal/memoryqueue"
	"lefit/backend/internal/pose/dto"
	"lefit/backend/internal/pose/model"
)

var (
	ErrRuleConfigNotFound  = errors.New("pose rule config not found")
	ErrRuleConfigConflict  = errors.New("pose rule config version exists")
	ErrRuleConfigImmutable = errors.New("pose rule config is not a draft")
	ErrSessionNotFound     = errors.New("pose session not found")
	ErrSessionNotActive    = errors.New("pose session is not active")
	ErrSessionExpired      = errors.New("pose session expired")
	ErrEventSeqConflict    = errors.New("pose event seq conflict")
	ErrReportNotFound      = errors.New("pose report not found")
)

type FinishInput struct {
	Session *model.Session
	Batches []model.EventBatch
	Reps    []model.RepEvent
	Issues  []model.IssueEvent
}

type FinishOutput struct {
	Sets            []model.SessionSet
	Report          *model.Report
	TotalReps       int
	ValidDurationMS int64
	QualityScore    *float64
	DataStatus      string
}

type FinishBuilder func(input FinishInput) (FinishOutput, error)

type ReportWithSession struct {
	WorkoutID    *uint64
	MoveID       *uint64
	Reps         []model.RepEvent   `gorm:"-"`
	Issues       []model.IssueEvent `gorm:"-"`
	Trend        []dto.TrendPoint   `gorm:"-"`
	ReportID     uint64             `gorm:"column:report_id"`
	SessionID    uint64             `gorm:"column:session_id"`
	ActionType   string             `gorm:"column:action_type"`
	ViewAngle    string             `gorm:"column:view_angle"`
	RuleVersion  string             `gorm:"column:rule_version"`
	StartedAt    time.Time          `gorm:"column:started_at"`
	EndedAt      time.Time          `gorm:"column:ended_at"`
	QualityScore *float64           `gorm:"column:quality_score"`
	StatsJSON    string             `gorm:"column:stats_json"`
	AIComment    *string            `gorm:"column:ai_comment"`
	ModelName    *string            `gorm:"column:model_name"`
	DataStatus   string             `gorm:"column:data_status"`
	CreatedAt    time.Time          `gorm:"column:created_at"`
}

type Repository interface {
	CurrentPublishedRuleConfig(ctx context.Context, actionType string) (*model.RuleConfig, error)
	ListRuleConfigs(ctx context.Context, actionType, status string) ([]model.RuleConfig, error)
	GetRuleConfig(ctx context.Context, id uint64) (*model.RuleConfig, error)
	GetRuleConfigByVersion(ctx context.Context, actionType, version string) (*model.RuleConfig, error)
	CreateRuleConfig(ctx context.Context, config *model.RuleConfig) error
	UpdateDraftRuleConfig(ctx context.Context, id uint64, configJSON string) error
	PublishRuleConfig(ctx context.Context, id uint64, publishedAt time.Time) (*model.RuleConfig, error)
	CreateSession(ctx context.Context, session *model.Session) error
	GetSession(ctx context.Context, userID, id uint64) (*model.Session, error)
	ListSessions(ctx context.Context, userID uint64, actionType string, offset, limit int) ([]model.Session, int64, error)
	AppendEvents(ctx context.Context, userID, sessionID uint64, now time.Time, batch model.EventBatch, reps []model.RepEvent, issues []model.IssueEvent) (int, bool, error)
	FinalizeSession(ctx context.Context, userID, sessionID uint64, now time.Time, maxDuration time.Duration, build FinishBuilder) (*model.Report, error)
	ListReports(ctx context.Context, userID uint64, actionType string, offset, limit int) ([]ReportWithSession, int64, error)
	GetReport(ctx context.Context, userID, reportID uint64) (*ReportWithSession, error)
	SaveReportComment(ctx context.Context, reportID uint64, comment, modelName string) error
	RecentFinishedSessions(ctx context.Context, userID uint64, limit int) ([]model.Session, error)
	IssueCodesForSessions(ctx context.Context, sessionIDs []uint64) (map[uint64][]string, error)
	StaleActiveSessions(ctx context.Context, before time.Time, limit int) ([]model.Session, error)
	ExpireSession(ctx context.Context, sessionID uint64, now time.Time, build FinishBuilder) error
}

type gormRepository struct {
	db *gorm.DB
}

// Prevent event data and private comments from appearing in slow SQL logs.
type privateLogger struct{ logger.Interface }

func (privateLogger) ParamsFilter(_ context.Context, sql string, _ ...interface{}) (string, []interface{}) {
	return sql, nil
}
func New(db *gorm.DB) Repository {
	return &gormRepository{db: db.Session(&gorm.Session{Logger: privateLogger{db.Logger}})}
}

func (r *gormRepository) CurrentPublishedRuleConfig(
	ctx context.Context,
	actionType string,
) (*model.RuleConfig, error) {
	var config model.RuleConfig
	err := r.db.WithContext(ctx).
		Where("action_type = ? AND status = ?", actionType, model.RuleStatusPublished).
		Order("published_at DESC, id DESC").
		First(&config).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrRuleConfigNotFound
	}
	if err != nil {
		return nil, err
	}
	return &config, nil
}

func (r *gormRepository) ListRuleConfigs(
	ctx context.Context,
	actionType, status string,
) ([]model.RuleConfig, error) {
	var configs []model.RuleConfig
	query := r.db.WithContext(ctx).Model(&model.RuleConfig{})
	if actionType != "" {
		query = query.Where("action_type = ?", actionType)
	}
	if status != "" {
		query = query.Where("status = ?", status)
	}
	err := query.Order("action_type ASC, id DESC").Find(&configs).Error
	return configs, err
}

func (r *gormRepository) GetRuleConfig(ctx context.Context, id uint64) (*model.RuleConfig, error) {
	var config model.RuleConfig
	err := r.db.WithContext(ctx).First(&config, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrRuleConfigNotFound
	}
	if err != nil {
		return nil, err
	}
	return &config, nil
}

func (r *gormRepository) GetRuleConfigByVersion(
	ctx context.Context,
	actionType, version string,
) (*model.RuleConfig, error) {
	var config model.RuleConfig
	err := r.db.WithContext(ctx).
		Where("action_type = ? AND version = ?", actionType, version).
		First(&config).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrRuleConfigNotFound
	}
	if err != nil {
		return nil, err
	}
	return &config, nil
}

func (r *gormRepository) CreateRuleConfig(
	ctx context.Context,
	config *model.RuleConfig,
) error {
	err := r.db.WithContext(ctx).Create(config).Error
	if isDuplicate(err) {
		return ErrRuleConfigConflict
	}
	return err
}

func (r *gormRepository) UpdateDraftRuleConfig(
	ctx context.Context,
	id uint64,
	configJSON string,
) error {
	result := r.db.WithContext(ctx).
		Model(&model.RuleConfig{}).
		Where("id = ? AND status = ?", id, model.RuleStatusDraft).
		Update("config_json", configJSON)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		var count int64
		if err := r.db.WithContext(ctx).Model(&model.RuleConfig{}).Where("id = ?", id).Count(&count).Error; err != nil {
			return err
		}
		if count == 0 {
			return ErrRuleConfigNotFound
		}
		return ErrRuleConfigImmutable
	}
	return nil
}

func (r *gormRepository) PublishRuleConfig(
	ctx context.Context,
	id uint64,
	publishedAt time.Time,
) (*model.RuleConfig, error) {
	var config model.RuleConfig
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			First(&config, id).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrRuleConfigNotFound
			}
			return err
		}
		if config.Status != model.RuleStatusDraft {
			return ErrRuleConfigImmutable
		}
		if err := tx.Model(&model.RuleConfig{}).
			Where("action_type = ? AND status = ?", config.ActionType, model.RuleStatusPublished).
			Update("status", model.RuleStatusArchived).Error; err != nil {
			return err
		}
		if err := tx.Model(&config).Updates(map[string]any{
			"status":       model.RuleStatusPublished,
			"published_at": publishedAt,
		}).Error; err != nil {
			return err
		}
		config.Status = model.RuleStatusPublished
		config.PublishedAt = &publishedAt
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &config, nil
}

func (r *gormRepository) CreateSession(ctx context.Context, session *model.Session) error {
	if session.MoveID == nil {
		return r.db.WithContext(ctx).Create(session).Error
	}
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var found uint64
		err := tx.Raw(`SELECT m.id FROM workouts w JOIN workout_moves m ON m.workout_id=w.id
 JOIN exercises e ON e.id=m.exercise_id
 WHERE w.user_id=? AND w.id=? AND w.status='active' AND m.id=?
 AND e.status='published' AND e.pose_code=? FOR UPDATE`, session.UserID, session.WorkoutID, session.MoveID, session.ActionType).Scan(&found).Error
		if err != nil {
			return err
		}
		if found == 0 {
			return ErrSessionNotFound
		}
		return tx.Create(session).Error
	})
}

func (r *gormRepository) GetSession(
	ctx context.Context,
	userID, id uint64,
) (*model.Session, error) {
	var session model.Session
	err := r.db.WithContext(ctx).
		Select(`pose_sessions.*,
 (SELECT COALESCE(MAX(seq),0) FROM pose_event_batches b WHERE b.session_id=pose_sessions.id) AS last_seq,
 (SELECT r.id FROM pose_reports r WHERE r.session_id=pose_sessions.id) AS report_id`).
		Where("id = ? AND user_id = ?", id, userID).
		First(&session).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrSessionNotFound
	}
	if err != nil {
		return nil, err
	}
	return &session, nil
}

func isDuplicate(err error) bool {
	var mysqlErr *gomysql.MySQLError
	return errors.As(err, &mysqlErr) && mysqlErr.Number == 1062
}

func (r *gormRepository) ListSessions(
	ctx context.Context,
	userID uint64,
	actionType string,
	offset, limit int,
) ([]model.Session, int64, error) {
	query := r.db.WithContext(ctx).Model(&model.Session{}).Where("user_id = ?", userID)
	if actionType != "" {
		query = query.Where("action_type = ?", actionType)
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var sessions []model.Session
	err := query.Order("started_at DESC, id DESC").Offset(offset).Limit(limit).Find(&sessions).Error
	return sessions, total, err
}

func (r *gormRepository) AppendEvents(
	ctx context.Context,
	userID, sessionID uint64,
	now time.Time,
	batch model.EventBatch,
	reps []model.RepEvent,
	issues []model.IssueEvent,
) (int, bool, error) {
	lastSeq := 0
	duplicate := false
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var session model.Session
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ? AND user_id = ?", sessionID, userID).
			First(&session).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrSessionNotFound
			}
			return err
		}
		if session.Status != model.SessionStatusActive {
			return ErrSessionNotActive
		}
		if now.Sub(session.StartedAt) > 60*time.Minute {
			return ErrSessionExpired
		}
		var existing model.EventBatch
		err := tx.Where("session_id = ? AND seq = ?", sessionID, batch.Seq).
			First(&existing).Error
		switch {
		case err == nil:
			if existing.PayloadSHA256 != batch.PayloadSHA256 {
				return ErrEventSeqConflict
			}
			duplicate = true
		case errors.Is(err, gorm.ErrRecordNotFound):
			batch.SessionID = sessionID
			if err := tx.Create(&batch).Error; err != nil {
				return err
			}
			for i := range reps {
				reps[i].SessionID = sessionID
			}
			if len(reps) > 0 {
				if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&reps).Error; err != nil {
					return err
				}
			}
			for i := range issues {
				issues[i].SessionID = sessionID
			}
			if len(issues) > 0 {
				if err := tx.Create(&issues).Error; err != nil {
					return err
				}
			}
		default:
			return err
		}
		return tx.Model(&model.EventBatch{}).
			Where("session_id = ?", sessionID).
			Select("COALESCE(MAX(seq), 0)").
			Scan(&lastSeq).Error
	})
	if err != nil {
		return 0, false, err
	}
	return lastSeq, duplicate, nil
}

func (r *gormRepository) FinalizeSession(
	ctx context.Context,
	userID, sessionID uint64,
	now time.Time,
	maxDuration time.Duration,
	build FinishBuilder,
) (*model.Report, error) {
	var report model.Report
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var session model.Session
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ? AND user_id = ?", sessionID, userID).
			First(&session).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrSessionNotFound
			}
			return err
		}
		if session.Status != model.SessionStatusActive {
			err := tx.Where("session_id = ?", sessionID).First(&report).Error
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrSessionNotActive
			}
			return err
		}
		var batches []model.EventBatch
		if err := tx.Where("session_id = ?", sessionID).Order("seq ASC").Find(&batches).Error; err != nil {
			return err
		}
		var reps []model.RepEvent
		if err := tx.Where("session_id = ?", sessionID).
			Order("set_index ASC, rep_index ASC").Find(&reps).Error; err != nil {
			return err
		}
		var issues []model.IssueEvent
		if err := tx.Where("session_id = ?", sessionID).
			Order("set_index ASC, id ASC").Find(&issues).Error; err != nil {
			return err
		}
		overdue := maxDuration > 0 && now.Sub(session.StartedAt) > maxDuration
		if overdue {
			session.Status = model.SessionStatusExpired
		}
		session.EndedAt = &now
		out, err := build(FinishInput{
			Session: &session,
			Batches: batches,
			Reps:    reps,
			Issues:  issues,
		})
		if err != nil {
			return err
		}
		if out.Report == nil {
			return errors.New("pose finish builder returned no report")
		}
		status := model.SessionStatusFinished
		if overdue {
			status = model.SessionStatusExpired
			out.DataStatus = model.DataStatusDegraded
			out.QualityScore = nil
			out.Report.DataStatus = model.DataStatusDegraded
		}
		for i := range out.Sets {
			out.Sets[i].SessionID = sessionID
		}
		if len(out.Sets) > 0 {
			if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&out.Sets).Error; err != nil {
				return err
			}
		}
		if err := tx.Model(&model.Session{}).
			Where("id = ?", sessionID).
			Updates(map[string]any{
				"status":            status,
				"ended_at":          now,
				"total_reps":        out.TotalReps,
				"valid_duration_ms": out.ValidDurationMS,
				"quality_score":     out.QualityScore,
				"data_status":       out.DataStatus,
			}).Error; err != nil {
			return err
		}
		out.Report.SessionID = sessionID
		out.Report.DataStatus = out.DataStatus
		if err := tx.Create(out.Report).Error; err != nil {
			return err
		}
		report = *out.Report
		return memoryqueue.Invalidate(tx, userID, session.StartedAt.In(time.FixedZone("Asia/Shanghai", 8*3600)).Format(time.DateOnly))
	})
	if err != nil {
		return nil, err
	}
	return &report, nil
}

func (r *gormRepository) ListReports(
	ctx context.Context,
	userID uint64,
	actionType string,
	offset, limit int,
) ([]ReportWithSession, int64, error) {
	base := r.db.WithContext(ctx).
		Table("pose_reports AS r").
		Joins("JOIN pose_sessions AS s ON s.id = r.session_id").
		Where("s.user_id = ?", userID)
	if actionType != "" {
		base = base.Where("s.action_type = ?", actionType)
	}
	var total int64
	if err := base.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []ReportWithSession
	err := base.
		Select(`r.id AS report_id, r.session_id, s.workout_id, s.move_id, s.action_type, s.view_angle,
			s.rule_version, s.started_at, s.ended_at, s.quality_score,
			r.stats_json, r.ai_comment, r.model_name, r.data_status, r.created_at`).
		Order("r.created_at DESC, r.id DESC").
		Offset(offset).Limit(limit).
		Scan(&rows).Error
	return rows, total, err
}

func (r *gormRepository) GetReport(
	ctx context.Context,
	userID, reportID uint64,
) (*ReportWithSession, error) {
	var row ReportWithSession
	err := r.db.WithContext(ctx).
		Table("pose_reports AS r").
		Joins("JOIN pose_sessions AS s ON s.id = r.session_id").
		Where("r.id = ? AND s.user_id = ?", reportID, userID).
		Select(`r.id AS report_id, r.session_id, s.workout_id, s.move_id, s.action_type, s.view_angle,
			s.rule_version, s.started_at, s.ended_at, s.quality_score,
			r.stats_json, r.ai_comment, r.model_name, r.data_status, r.created_at`).
		Scan(&row).Error
	if err != nil {
		return nil, err
	}
	if row.ReportID == 0 {
		return nil, ErrReportNotFound
	}
	// The owner check above scopes every detail query to this immutable report.
	db := r.db.WithContext(ctx)
	if err := db.Where("session_id=?", row.SessionID).Order("set_index,rep_index").Find(&row.Reps).Error; err != nil {
		return nil, err
	}
	if err := db.Where("session_id=?", row.SessionID).Order("set_index,started_at_ms,id").Find(&row.Issues).Error; err != nil {
		return nil, err
	}
	if row.DataStatus == model.DataStatusComplete && row.QualityScore != nil {
		err = db.Raw(`SELECT s.started_at,s.valid_duration_ms,
 (SELECT COUNT(*) FROM pose_rep_events p WHERE p.session_id=s.id AND p.hit_high=0) AS valid_reps
 FROM pose_sessions s WHERE user_id=? AND action_type=? AND view_angle=? AND rule_version=?
 AND planned_duration_ms <=> (SELECT planned_duration_ms FROM pose_sessions WHERE id=?)
 AND status='finished' AND data_status='complete' AND quality_score IS NOT NULL
 AND (started_at < ? OR (started_at=? AND id<?))
 ORDER BY started_at DESC,id DESC LIMIT 5`, userID, row.ActionType, row.ViewAngle, row.RuleVersion, row.SessionID, row.StartedAt, row.StartedAt, row.SessionID).Scan(&row.Trend).Error
		if err != nil {
			return nil, err
		}
	}
	return &row, nil
}

func (r *gormRepository) SaveReportComment(
	ctx context.Context,
	reportID uint64,
	comment, modelName string,
) error {
	result := r.db.WithContext(ctx).
		Model(&model.Report{}).
		Where("id = ?", reportID).
		Scopes(privacy.Fence(ctx)).Updates(map[string]any{"ai_comment": comment, "model_name": modelName})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrReportNotFound
	}
	return nil
}

func (r *gormRepository) RecentFinishedSessions(
	ctx context.Context,
	userID uint64,
	limit int,
) ([]model.Session, error) {
	var sessions []model.Session
	err := r.db.WithContext(ctx).
		Where("user_id = ? AND status = ? AND data_status = ? AND quality_score IS NOT NULL", userID, model.SessionStatusFinished, model.DataStatusComplete).
		Order("started_at DESC, id DESC").
		Limit(limit).
		Find(&sessions).Error
	return sessions, err
}

func (r *gormRepository) IssueCodesForSessions(
	ctx context.Context,
	sessionIDs []uint64,
) (map[uint64][]string, error) {
	result := make(map[uint64][]string)
	if len(sessionIDs) == 0 {
		return result, nil
	}
	type row struct {
		SessionID uint64 `gorm:"column:session_id"`
		Code      string `gorm:"column:code"`
	}
	var rows []row
	err := r.db.WithContext(ctx).
		Model(&model.IssueEvent{}).
		Select("session_id, code").
		Where("session_id IN ?", sessionIDs).
		Group("session_id, code").
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	for _, item := range rows {
		result[item.SessionID] = append(result[item.SessionID], item.Code)
	}
	return result, nil
}

func (r *gormRepository) StaleActiveSessions(
	ctx context.Context,
	before time.Time,
	limit int,
) ([]model.Session, error) {
	var sessions []model.Session
	err := r.db.WithContext(ctx).
		Where("status = ? AND started_at < ?", model.SessionStatusActive, before).
		Order("started_at ASC").
		Limit(limit).
		Find(&sessions).Error
	return sessions, err
}

func (r *gormRepository) ExpireSession(
	ctx context.Context,
	sessionID uint64,
	now time.Time,
	build FinishBuilder,
) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var session model.Session
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			First(&session, sessionID).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil
			}
			return err
		}
		if session.Status != model.SessionStatusActive {
			return nil
		}
		var batches []model.EventBatch
		if err := tx.Where("session_id = ?", sessionID).Order("seq ASC").Find(&batches).Error; err != nil {
			return err
		}
		var reps []model.RepEvent
		if err := tx.Where("session_id = ?", sessionID).
			Order("set_index ASC, rep_index ASC").Find(&reps).Error; err != nil {
			return err
		}
		var issues []model.IssueEvent
		if err := tx.Where("session_id = ?", sessionID).
			Order("set_index ASC, id ASC").Find(&issues).Error; err != nil {
			return err
		}
		session.Status = model.SessionStatusExpired
		session.EndedAt = &now
		out, err := build(FinishInput{
			Session: &session,
			Batches: batches,
			Reps:    reps,
			Issues:  issues,
		})
		if err != nil {
			return err
		}
		if out.Report == nil {
			return errors.New("pose expire builder returned no report")
		}
		out.DataStatus = model.DataStatusDegraded
		out.QualityScore = nil
		out.Report.DataStatus = model.DataStatusDegraded
		for i := range out.Sets {
			out.Sets[i].SessionID = sessionID
		}
		if len(out.Sets) > 0 {
			if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&out.Sets).Error; err != nil {
				return err
			}
		}
		if err := tx.Model(&model.Session{}).
			Where("id = ?", sessionID).
			Updates(map[string]any{
				"status":            model.SessionStatusExpired,
				"ended_at":          now,
				"total_reps":        out.TotalReps,
				"valid_duration_ms": out.ValidDurationMS,
				"quality_score":     nil,
				"data_status":       model.DataStatusDegraded,
			}).Error; err != nil {
			return err
		}
		out.Report.SessionID = sessionID
		return tx.Create(out.Report).Error
	})
}
