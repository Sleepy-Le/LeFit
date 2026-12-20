package rights

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"lefit/backend/internal/common/apperr"
	"lefit/backend/internal/common/response"
)

// Fixed projection. Newly added columns must be reviewed before disclosure.
var sections = []struct{ name, columns, owner string }{
	{"chat_message_sources", "id,message_id,source_type,source_id,doc_id,section_path,title,snippet,score,created_at", "message_id IN (SELECT id FROM chat_messages WHERE user_id=?)"},
	{"chat_messages", "id,message_id,reply_to_message_id,session_id,role,intent,content,image_file_id,structured_result,plan_id,status,model,duration_ms,created_at,updated_at,completed_at", "user_id=?"},
	{"chat_sessions", "id,title,last_message_preview,last_message_at,history_summary,history_summary_until_message_id,history_summary_updated_at,pinned_at,archived_at,created_at,updated_at", "user_id=?"},
	{"cycle_events", "id,cycle_id,slot_id,action,version,proposal,created_at", "cycle_id IN (SELECT id FROM training_cycles WHERE user_id=?)"},
	{"cycle_slots", "id,cycle_id,week_no,day_index,focus,version,scheduled,state,targets,workout_id", "cycle_id IN (SELECT id FROM training_cycles WHERE user_id=?)"},
	{"daily_states", "state_date,source,answers,diet_complete,food_version,version,updated_at", "user_id=?"},
	{"files", "id,parent_file_id,original_name,mime_type,kind,variant,purpose,sticker_style,style_version,size_bytes,sticker_low_confidence,status,width,height,confirmed_at,deleted_at,created_at", "owner_user_id=? AND deleted_at IS NULL"},
	{"food_checkin_items", "id,checkin_id,item_name,category,sticker_file_id,portion_value,portion_unit,calories_min,calories_max,protein_g_min,protein_g_max,carbs_g_min,carbs_g_max,fat_g_min,fat_g_max,confidence,source,position_x,position_y,scale,rotation,z_index,created_at,updated_at", "checkin_id IN (SELECT id FROM food_checkins WHERE user_id=?)"},
	{"food_checkins", "id,meal,occurred_at,checkin_date,total_calories_min,total_calories_max,protein_g_min,protein_g_max,carbs_g_min,carbs_g_max,fat_g_min,fat_g_max,original_file_id,created_at,updated_at", "user_id=?"},
	{"journal_layers", "page_id,layer_id,checkin_id,file_id,style,content,x,y,scale,rotation,z_index", "page_id IN (SELECT id FROM journal_pages WHERE user_id=?)"},
	{"journal_pages", "id,journal_date,body,draft,mood,theme,version,updated_at,draft_origin", "user_id=?"},
	{"journal_polishes", "journal_date,result", "user_id=?"},
	{"memories", "id,consent,source,source_id,date_from,date_to,content,cycle_versions,version,deleted,dirty,state", "user_id=? AND deleted=0"},
	{"memory_settings", "enabled,consent", "user_id=?"},
	{"pose_event_batches", "id,session_id,seq,set_index,valid_duration_ms,rep_count,issue_count,abandoned_count,created_at", "session_id IN (SELECT id FROM pose_sessions WHERE user_id=?)"},
	{"pose_issue_events", "id,session_id,code,severity,started_at_ms,duration_frames,set_index,rep_index,created_at", "session_id IN (SELECT id FROM pose_sessions WHERE user_id=?)"},
	{"pose_rep_events", "id,session_id,set_index,rep_index,min_angle,duration_ms,hit_high,issue_codes,created_at", "session_id IN (SELECT id FROM pose_sessions WHERE user_id=?)"},
	{"pose_reports", "id,session_id,stats_json,ai_comment,model_name,data_status,created_at", "session_id IN (SELECT id FROM pose_sessions WHERE user_id=?)"},
	{"pose_session_sets", "id,session_id,set_index,reps,min_angle,duration_ms,created_at", "session_id IN (SELECT id FROM pose_sessions WHERE user_id=?)"},
	{"pose_sessions", "id,action_type,view_angle,rule_version,started_at,ended_at,status,total_reps,valid_duration_ms,planned_duration_ms,quality_score,data_status,created_at,updated_at,workout_id,move_id", "user_id=?"},
	{"privacy_events", "id,purpose,version,action,decided_at", "user_id=?"},
	{"rights_tickets", "id,kind,body,state,reply,created_at,updated_at", "user_id=?"},
	{"training_cycles", "id,plan_id,start_date,end_date,weekdays,minutes,ended_at", "user_id=?"},
	{"training_plans", "id,assistant_message_id,goal,experience_level,weekly_training_days,session_duration_min,cycle_weeks,split_type,planned_sessions,planned_sets,rule_version,plan_json,status,adopted_at,created_at,updated_at", "user_id=?"},
	{"user_body_metrics", "id,weight_kg,body_fat_pct,recorded_at,created_at", "user_id=?"},
	{"user_conditions", "id,body_part,description,status,restricted_movements,doctor_advice_summary,created_at,updated_at", "user_id=?"},
	{"user_confirmations", "kind,version,confirmed_at", "user_id=?"},
	{"user_profiles", "gender,birth_year,height_cm,current_weight_kg,body_fat_pct,target_weight_kg,experience_level,goal,weekly_training_days,session_duration_min,available_equipment,daily_calorie_target_kcal,daily_protein_target_g,sticker_style,injury_status,created_at,updated_at,target_origin,target_message_id", "user_id=?"},
	{"user_roles", "role_id,created_at", "user_id=?"},
	{"users", "id,username,email,status,created_at,updated_at", "id=?"},
	{"workout_moves", "id,workout_id,target,exercise_id,name,equipment_id,equipment_name,replacement_reason,rest_seconds", "workout_id IN (SELECT id FROM workouts WHERE user_id=?)"},
	{"workout_revisions", "workout_id,version,snapshot,created_at", "workout_id IN (SELECT id FROM workouts WHERE user_id=?)"},
	{"workout_sets", "id,move_id,status,weight_kg,reps,duration_seconds,rpe,warmup,bodyweight,pose_session_id,pose_set_index", "move_id IN (SELECT id FROM workout_moves WHERE workout_id IN (SELECT id FROM workouts WHERE user_id=?))"},
	{"workouts", "id,plan_id,plan_version,cycle_week,day_index,title,training_date,started_at,paused_at,paused_ms,rest_until,ended_at,status,version,feedback,planned_sets,completed_sets,effective_sets,skipped_sets,volume_kg,elapsed_seconds", "user_id=?"},
}

func download(c *gin.Context, db *gorm.DB) (any, error) {
	var req struct{ Receipt string }
	if decode(c, &req) != nil || len(req.Receipt) != 36 {
		return nil, apperr.ErrInvalidInput
	}
	allowed := func() error {
		var n int64
		err := db.Raw(`SELECT COUNT(*) FROM rights_exports e JOIN users u ON u.id=e.user_id
 WHERE e.user_id=? AND u.status=1 AND receipt=? AND expires_at>NOW(3)`, uid(c), req.Receipt).Scan(&n).Error
		if err != nil {
			return err
		}
		if n != 1 {
			return conflict
		}
		return nil
	}
	if err := allowed(); err != nil {
		return nil, err
	}
	// A truncated response deliberately lacks the final brace. Clients must parse
	// and verify complete=true before offering a file.
	c.Header("X-Accel-Buffering", "no")
	c.Header("Content-Disposition", "attachment; filename=lefit-v1.json")
	c.Header("Content-Type", "application/json; charset=utf-8")
	rid, _ := json.Marshal(response.RequestID(c))
	write := func(s string) error { _, err := c.Writer.WriteString(s); return err }
	if err := write(`{"code":0,"message":"","error_key":"","request_id":` + string(rid) + `,"data":{"format":"lefit/1","generated_at":"` + time.Now().UTC().Format(time.RFC3339) + `","scope":"本人账号、档案、计划与训练、状态、饮食手帐、姿态、会话引用、记忆、授权、工单及媒体清单。日期时间按本站设置。","origin":"assistant 消息与生成计划按 AI 辅助内容核对，姿态评分为规则，ai_comment 为 AI 点评，保留 source、origin、来源编号与引用，历史不明按未知。","media":"原件不内嵌。凭本人账号在对应记录查看或按 files.id 申请短时下载，无法访问时提交隐私申请。","records":{`); err != nil {
		return nil, err
	}
	for i, part := range sections {
		if err := allowed(); err != nil {
			return nil, nil
		}
		if i > 0 {
			if err := write(","); err != nil {
				return nil, err
			}
		}
		if err := write(`"` + part.name + `":[`); err != nil {
			return nil, err
		}
		if err := streamRows(db, part.columns, part.name, part.owner, uid(c), write, allowed); err != nil {
			return nil, nil
		}
		if err := write("]"); err != nil {
			return nil, err
		}
	}
	if allowed() == nil {
		return nil, write(`},"complete":true}}`)
	}
	return nil, nil
}

func streamRows(db *gorm.DB, columns, table, where string, id uint64, write func(string) error, allowed func() error) error {
	var args []string
	for _, col := range strings.Split(columns, ",") {
		args = append(args, "'"+col+"'", "`"+col+"`")
	}
	rows, err := db.Raw("SELECT JSON_OBJECT("+strings.Join(args, ",")+") FROM "+table+" WHERE "+where, id).Rows()
	if err != nil {
		return err
	}
	defer rows.Close()
	for n := 0; rows.Next(); n++ {
		var row string
		if err := rows.Scan(&row); err != nil {
			return err
		}
		// Apply a second filter to historical nested cards and snapshots.
		row, err = filterRow(row)
		if err != nil {
			return err
		}
		if n%32 == 0 {
			if err := allowed(); err != nil {
				return err
			}
		}
		if n > 0 {
			row = "," + row
		}
		if err := write(row); err != nil {
			return err
		}
	}
	return rows.Err()
}

// Preserve numbers exactly and leave user-authored prose intact.
func filterRow(row string) (string, error) {
	d := json.NewDecoder(strings.NewReader(row))
	d.UseNumber()
	var fields map[string]any
	if err := d.Decode(&fields); err != nil {
		return "", err
	}
	stripInternal(fields)
	out, err := json.Marshal(fields)
	return string(out), err
}

func stripInternal(value any) {
	switch x := value.(type) {
	case []any:
		for _, v := range x {
			stripInternal(v)
		}
	case map[string]any:
		for k, v := range x {
			name := strings.ToLower(strings.ReplaceAll(k, "_", ""))
			switch {
			case strings.Contains(name, "token"), strings.Contains(name, "password"), strings.Contains(name, "secret"),
				strings.Contains(name, "prompt"), strings.HasSuffix(name, "url"), strings.HasSuffix(name, "signature"),
				name == "apikey", name == "key", name == "userid", name == "accesskeyid", name == "objectkey", name == "threadid", name == "authorization":
				delete(x, k)
			default:
				stripInternal(v)
			}
		}
	}
}
