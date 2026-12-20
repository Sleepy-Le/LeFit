// Package memoryqueue marks subscribed windows stale inside the source transaction.
package memoryqueue

import "gorm.io/gorm"

func Invalidate(tx *gorm.DB, uid uint64, dates ...string) error {
	// Serialize against creation of a first subscription. A concurrent
	// insert either sees committed source facts or is invalidated here.
	var owner uint64
	if err := tx.Raw("SELECT user_id FROM memory_settings WHERE user_id=? FOR UPDATE", uid).Scan(&owner).Error; err != nil || owner == 0 {
		return err
	}
	seen := map[string]bool{}
	for _, day := range dates {
		if len(day) < 10 || seen[day[:10]] {
			continue
		}
		day = day[:10]
		seen[day] = true
		// A disabled account keeps no scheduled upsert. Outstanding erasures continue.
		err := tx.Exec(`UPDATE memories m JOIN memory_settings s ON s.user_id=m.user_id
 SET m.dirty=1,m.content='',m.cycle_versions='',m.version=m.version+1,
 m.state=IF(s.enabled OR m.state<>'clean','pending','clean'),m.attempts=0,m.due=NOW(3)
 WHERE m.user_id=? AND m.deleted=0 AND m.source IN ('day','week') AND ? BETWEEN m.date_from AND m.date_to`, uid, day).Error
		if err != nil {
			return err
		}
	}
	return nil
}
