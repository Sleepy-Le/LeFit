package daily

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"math"
	"time"

	"gorm.io/gorm"
)

// Only project the columns needed by the rules. No names, free text, file
// references, journal entries, chat content or pose coordinates.
type meal struct {
	Date                                                             string
	ID                                                               uint64
	Low, High                                                        *int
	ProteinGMin, ProteinGMax, CarbsGMin, CarbsGMax, FatGMin, FatGMax *float64
	Updated                                                          time.Time
}
type session struct {
	Date                                   string
	Planned, Effective, Matched, Exertions int
	Effort                                 float64
	Updated                                time.Time
}
type report struct {
	Date             string
	ID               uint64
	Usable, Degraded bool
	Updated          time.Time
}
type issue struct {
	Date, Code string
	N          int
}
type row struct {
	StateDate, Answers, Source, FoodVersion string
	DietComplete                            *bool
	Version                                 uint64
	UpdatedAt                               time.Time
}
type facts struct {
	Meals    []meal
	Sessions []session
	Reports  []report
	Issues   []issue
	Surveys  map[string]Survey
}

func digest(value any) string {
	data, _ := json.Marshal(value)
	return fmt.Sprintf("%x", sha256.Sum256(data))
}
func loadMeals(tx *gorm.DB, uid uint64, from, to string) ([]meal, error) {
	var rows []meal
	err := tx.Raw(`SELECT CAST(c.checkin_date AS CHAR) date,c.id,
 IF(COUNT(i.calories_min)=COUNT(*),SUM(i.calories_min),NULL) low,
 IF(COUNT(i.calories_max)=COUNT(*),SUM(i.calories_max),NULL) high,
 c.protein_g_min,c.protein_g_max,c.carbs_g_min,c.carbs_g_max,c.fat_g_min,c.fat_g_max,c.updated_at updated
 FROM food_checkins c JOIN food_checkin_items i ON i.checkin_id=c.id AND i.category='food'
 WHERE c.user_id=? AND c.checkin_date BETWEEN ? AND ?
 GROUP BY c.id ORDER BY c.id`, uid, from, to).Scan(&rows).Error
	return rows, err
}
func foodVersion(meals []meal, date string) string {
	var selected []meal
	for _, m := range meals {
		if m.Date == date {
			selected = append(selected, m)
		}
	}
	return digest(selected)
}

func readFacts(tx *gorm.DB, uid uint64, from, to string) (facts, error) {
	f := facts{Surveys: map[string]Survey{}}
	var err error
	if f.Meals, err = loadMeals(tx, uid, from, to); err != nil {
		return f, err
	}

	// Cap each target individually. Extra sets on another movement cannot
	// compensate for a skipped movement. Use the stage 13 effective total.
	err = tx.Raw(`SELECT w.training_date date,w.planned_sets planned,w.effective_sets effective,
 COALESCE(r.created_at,w.ended_at,w.started_at) updated,
 COALESCE(SUM(LEAST(m.goal,m.done)),0) matched,COALESCE(SUM(m.n),0) exertions,
 COALESCE(SUM(m.rpe),0) effort
 FROM workouts w LEFT JOIN workout_revisions r ON r.workout_id=w.id AND r.version=w.version
 LEFT JOIN LATERAL (
 SELECT COALESCE(CAST(JSON_UNQUOTE(JSON_EXTRACT(a.target,'$.sets')) AS UNSIGNED),0) goal,
 COUNT(s.id) done,COUNT(s.rpe) n,SUM(s.rpe) rpe
 FROM workout_moves a LEFT JOIN workout_sets s ON s.move_id=a.id AND s.status='completed' AND s.warmup=0
 WHERE a.workout_id=w.id GROUP BY a.id
 ) m ON TRUE
 WHERE w.user_id=? AND w.status='finished' AND w.training_date BETWEEN ? AND ?
 GROUP BY w.id,r.created_at ORDER BY w.id`, uid, from, to).Scan(&f.Sessions).Error
	if err != nil {
		return f, err
	}
	const usable = "s.status='finished' AND s.data_status='complete' AND p.data_status='complete' AND s.quality_score IS NOT NULL"
	const poseFrom = ` FROM pose_sessions s JOIN pose_reports p ON p.session_id=s.id `
	const poseWhere = ` WHERE s.user_id=? AND s.started_at>=? AND s.started_at<DATE_ADD(?, INTERVAL 1 DAY) AND s.status IN ('finished','expired') `
	err = tx.Raw(`SELECT CAST(DATE(s.started_at) AS CHAR) date,s.id,p.created_at updated, (`+usable+`) usable,
 (s.data_status='degraded' OR p.data_status='degraded' OR s.status='expired') degraded`+
		poseFrom+poseWhere+"ORDER BY s.id", uid, from, to).Scan(&f.Reports).Error
	if err != nil {
		return f, err
	}
	err = tx.Raw("SELECT CAST(DATE(s.started_at) AS CHAR) date,i.code,COUNT(*) n"+poseFrom+
		"JOIN pose_issue_events i ON i.session_id=s.id"+poseWhere+"AND "+usable+" GROUP BY 1,i.code ORDER BY 1,i.code", uid, from, to).Scan(&f.Issues).Error
	if err != nil {
		return f, err
	}
	var rows []row
	if err = tx.Table("daily_states").Where("user_id=? AND state_date BETWEEN ? AND ?", uid, from, to).Find(&rows).Error; err != nil {
		return f, err
	}
	for _, r := range rows {
		var a Answers
		if err = json.Unmarshal([]byte(r.Answers), &a); err != nil {
			return f, err
		}
		token := foodVersion(f.Meals, r.StateDate)
		if r.FoodVersion != token {
			r.DietComplete = nil
		}
		f.Surveys[r.StateDate] = Survey{Input: Input{Answers: a, Version: r.Version, DietComplete: r.DietComplete, FoodVersion: token}, Source: r.Source, UpdatedAt: &r.UpdatedAt}
	}
	return f, nil
}

// MemoryWindow projects just the selected dates, excluding profile and clinical data.
func MemoryWindow(tx *gorm.DB, uid uint64, from, to string) (Window, int, error) {
	f, err := readFacts(tx, uid, from, to)
	if err != nil {
		return Window{}, 0, err
	}
	noTime := 0
	for _, q := range f.Surveys {
		if q.Minutes != nil && *q.Minutes == 0 {
			noTime++
		}
	}
	return f.window(from, to), noTime, nil
}

func (c *Coverage) observe(date string, at time.Time, days map[string]bool) {
	if !days[date] {
		days[date] = true
		c.Days++
	}
	c.Available = true
	if c.UpdatedAt == nil || at.After(*c.UpdatedAt) {
		c.UpdatedAt = &at
	}
}
func average(sum float64, n int) *float64 {
	if n == 0 {
		return nil
	}
	v := math.Round(10*sum/float64(n)) / 10
	return &v
}

// Phase 10 already stores null for a nutrient missing in any food item.
// Preserve that contract across check-ins, including explicit zero grams.
func sumGrams(previous *Grams, lo, hi *float64, first bool) *Grams {
	if lo == nil || hi == nil || (!first && previous == nil) {
		return nil
	}
	if first {
		previous = &Grams{}
	}
	previous.Min = math.Round((previous.Min+*lo)*10) / 10
	previous.Max = math.Round((previous.Max+*hi)*10) / 10
	return previous
}

func (f facts) window(from, to string) Window {
	w := Window{From: from, To: to}
	food, t, p, q := &w.Food, &w.Training, &w.Pose, &w.Survey
	food.Source, t.Source, p.Source, q.Source = "food_checkins", "workouts", "pose_reports", "manual"
	p.Issues = map[string]int{}
	in := func(date string) bool { return date >= from && date <= to }
	days := map[string]bool{}
	low, high, missing := 0, 0, false
	for _, m := range f.Meals {
		if !in(m.Date) {
			continue
		}
		food.observe(m.Date, m.Updated, days)
		food.Entries++
		food.Protein = sumGrams(food.Protein, m.ProteinGMin, m.ProteinGMax, food.Entries == 1)
		food.Carbs = sumGrams(food.Carbs, m.CarbsGMin, m.CarbsGMax, food.Entries == 1)
		food.Fat = sumGrams(food.Fat, m.FatGMin, m.FatGMax, food.Entries == 1)
		if m.Low == nil || m.High == nil {
			missing = true
			continue
		}
		low += *m.Low
		high += *m.High
	}
	if !missing && food.Available {
		food.KcalMin = &low
		food.KcalMax = &high
	}
	days = map[string]bool{}
	var effort float64
	for _, s := range f.Sessions {
		if !in(s.Date) {
			continue
		}
		t.observe(s.Date, s.Updated, days)
		t.Sessions++
		t.Planned += s.Planned
		t.Effective += s.Effective
		t.Matched += s.Matched
		t.RPECount += s.Exertions
		effort += s.Effort
	}
	t.Completion = average(float64(t.Matched)*100, t.Planned)
	t.AvgRPE = average(effort, t.RPECount)
	days = map[string]bool{}
	for _, r := range f.Reports {
		if !in(r.Date) {
			continue
		}
		p.Reports++
		if r.Degraded {
			p.Degraded++
		}
		if r.Usable {
			p.Usable++
			p.observe(r.Date, r.Updated, days)
		} else if p.UpdatedAt == nil || r.Updated.After(*p.UpdatedAt) {
			p.UpdatedAt = &r.Updated
		}
	}
	for _, i := range f.Issues {
		if in(i.Date) {
			p.Issues[i.Code] += i.N
		}
	}
	days = map[string]bool{}
	var sleep, fatigue float64
	for date, a := range f.Surveys {
		if !in(date) {
			continue
		}
		if a.DietComplete != nil {
			if *a.DietComplete {
				food.CompleteDays++
			} else {
				food.PartialDays++
			}
			if food.UpdatedAt == nil || a.UpdatedAt.After(*food.UpdatedAt) {
				food.UpdatedAt = a.UpdatedAt
			}
		}
		if a.SleepHours == nil && a.Fatigue == nil && a.Discomfort == nil && a.Soreness == nil && a.Minutes == nil && a.Equipment == nil {
			continue
		}
		q.observe(date, *a.UpdatedAt, days)
		if a.SleepHours != nil {
			q.SleepDays++
			sleep += *a.SleepHours
		}
		if a.Fatigue != nil {
			q.FatigueDays++
			fatigue += float64(*a.Fatigue)
		}
		if a.Discomfort != nil {
			q.DiscomfortAnswered++
			if *a.Discomfort {
				q.DiscomfortDays++
			}
		}
	}
	q.AvgSleep = average(sleep, q.SleepDays)
	q.AvgFatigue = average(fatigue, q.FatigueDays)
	return w
}

var issues = map[string]string{"knee_valgus": "膝内扣", "shallow_depth": "下蹲深度不足", "torso_lean": "躯干前倾", "asymmetry": "左右不对称", "heel_lift": "脚跟抬起", "sagging_hip": "髋部下沉", "piked_hip": "髋部抬高", "shallow_rep": "下放幅度不足", "forward_head": "头部前伸", "flare_elbow": "肘部外展", "hip_sag": "髋部下沉", "hip_pike": "髋部抬高", "instability": "身体晃动", "head_drop": "头部下垂"}

func IssueLabel(code string) string { return issues[code] }
