// Command catalog imports unpublished teaching drafts and maps legacy muscle labels.
// Only an explicit LEFIT_DATABASE_DSN is accepted. Default mode is read-only.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"slices"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"lefit/backend/internal/equipment/model"
	"lefit/backend/internal/platform/database"
)

type draft struct {
	key, name, alias, pattern, primary string
	secondary                          []string
	steps, path                        string
}

var drafts = []draft{
	{"squat", "深蹲", "徒手深蹲", "蹲", "quads", []string{"glutes", "core"}, "双脚略宽于髋，脚尖略向外。屈髋屈膝下蹲，保持躯干稳定，双脚发力起身。", "135/bodyweight-squat/"},
	{"pushup", "俯卧撑", "伏地挺身", "水平推", "chest", []string{"triceps", "shoulders", "core"}, "双手撑地，伸腿保持身体平直。屈肘缓慢下降，再推地回到起点。", "41/push-up/"},
	{"plank", "平板支撑", "前臂平板", "抗伸展", "core", []string{"back"}, "俯卧，双肘放在肩下。前臂和脚尖支撑身体，抬起躯干并保持平直，自然呼吸。", "32/front-plank/"},
	{"knee_pushup", "跪姿俯卧撑", "屈膝俯卧撑", "水平推", "chest", []string{"triceps", "shoulders", "core"}, "双膝着地，双手撑在肩下。保持膝到肩成直线，缓慢屈肘下降，再推回起点。", "13/bent-knee-push-up/"},
}

func seed(tx *gorm.DB) error {
	// Serialize imports and never overwrite edited drafts or recreate a deleted mat.
	var token string
	if err := tx.Raw("SELECT token FROM catalog_revision WHERE id=1 FOR UPDATE").Scan(&token).Error; err != nil {
		return err
	}
	var existing int64
	if err := tx.Model(&model.Exercise{}).Where("seed_key IS NOT NULL").Count(&existing).Error; err != nil {
		return err
	}
	for _, d := range drafts {
		x := model.Exercise{SeedKey: &d.key, ExerciseFields: model.ExerciseFields{
			Name: d.name, Aliases: []string{d.alias}, Bodyweight: true, PrimaryMuscles: []string{d.primary},
			SecondaryMuscles: d.secondary, Pattern: d.pattern, Steps: d.steps, Source: "https://www.acefitness.org/resources/everyone/exercise-library/" + d.path, Status: model.StatusDraft,
		}}
		if d.key != "knee_pushup" {
			x.PoseCode = &d.key
		}
		if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&x).Error; err != nil {
			return err
		}
	}
	if existing > 0 {
		return nil
	}
	const category = "地面训练辅助用品"
	if err := tx.Exec("INSERT INTO equipment_categories(name) VALUES(?) ON DUPLICATE KEY UPDATE id=id", category).Error; err != nil {
		return err
	}
	var c model.Category
	if err := tx.Where("name=?", category).First(&c).Error; err != nil {
		return err
	}
	if err := tx.Exec(`INSERT INTO equipment(category_id,name,summary,usage_steps,target_muscles,common_mistakes,precautions,guide,status)
 VALUES (?, '训练垫','用于跪姿或前臂支撑的地面练习。以下以跪姿俯卧撑为例。',
 JSON_ARRAY('双膝跪在垫上，双手与肩同宽撑地。','膝至肩保持平直，屈肘缓慢降低身体，再推地回到起点。'),
 JSON_ARRAY('胸肌','肱三头肌'),JSON_ARRAY('下降时塌腰或抬高臀部。'),
 JSON_ARRAY('手腕承受压力，感到不适时停止练习。'),
 JSON_OBJECT('aliases',JSON_ARRAY('运动垫'),'muscles',JSON_ARRAY('chest','triceps'),
 'preparation',JSON_ARRAY('将垫子铺平，预留双手和双膝的支撑空间。'),
 'source','ACE · Bent Knee Push-up https://www.acefitness.org/resources/everyone/exercise-library/13/bent-knee-push-up/'),'draft')`, c.ID).Error; err != nil {
		return err
	}
	return tx.Exec(`INSERT INTO equipment_exercises(equipment_id,exercise_id)
 SELECT LAST_INSERT_ID(),id FROM exercises WHERE seed_key IN ('plank','pushup','knee_pushup')`).Error
}

func run(tx *gorm.DB, apply, importDrafts bool) error {
	if importDrafts {
		if err := seed(tx); err != nil {
			return err
		}
	}
	var rows []model.Equipment
	query := tx.Order("id")
	if apply {
		query = query.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	if err := query.Find(&rows).Error; err != nil {
		return err
	}
	changes := 0
	for _, row := range rows {
		if row.TargetMuscles == nil {
			continue
		}
		var labels []string
		if err := json.Unmarshal([]byte(*row.TargetMuscles), &labels); err != nil {
			fmt.Printf("equipment_id=%d invalid_target_muscles\n", row.ID)
			continue
		}
		var guide model.Guide
		if row.Guide != nil {
			if err := json.Unmarshal([]byte(*row.Guide), &guide); err != nil {
				return err
			}
		}
		old := len(guide.Muscles)
		for _, term := range labels {
			codes := model.MuscleCodes(term)
			if len(codes) != 1 {
				fmt.Printf("equipment_id=%d unmatched=%q candidates=%v\n", row.ID, term, codes)
				continue
			}
			if !slices.Contains(guide.Muscles, codes[0]) {
				guide.Muscles = append(guide.Muscles, codes[0])
			}
		}
		if old == len(guide.Muscles) {
			continue
		}
		changes++
		if apply {
			data, _ := json.Marshal(guide.Muscles)
			if err := tx.Exec("UPDATE equipment SET guide=JSON_SET(COALESCE(guide,JSON_OBJECT()),'$.muscles',CAST(? AS JSON)) WHERE id=?", string(data), row.ID).Error; err != nil {
				return err
			}
		}
	}
	fmt.Printf("apply=%v seed=%v changed_equipment=%d\n", apply, importDrafts, changes)
	if changes > 0 && apply {
		return tx.Exec("UPDATE catalog_revision SET token=UUID() WHERE id=1").Error
	}
	return nil
}

func main() {
	apply := flag.Bool("apply", false, "write unambiguous mappings")
	importDrafts := flag.Bool("seed", false, "insert missing teaching drafts")
	flag.Parse()
	dsn := os.Getenv("LEFIT_DATABASE_DSN")
	if dsn == "" {
		fmt.Fprintln(os.Stderr, "LEFIT_DATABASE_DSN required")
		os.Exit(2)
	}
	db, err := database.Open(context.Background(), database.Options{DSN: dsn, MaxOpenConns: 2, MaxIdleConns: 1})
	if err == nil {
		err = db.Transaction(func(tx *gorm.DB) error { return run(tx, *apply, *importDrafts) })
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "catalog operation failed, verify connection and migration 15")
		os.Exit(1)
	}
}
