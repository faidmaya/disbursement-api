package cleanup

import (
	"time"

	"disbursement-platform/internal/logger"
	"gorm.io/gorm"
)

// StartIdempotencyCleaner starts a background goroutine that deletes idempotency records older than 24 hours
// interval defines how often the cleanup runs (e.g., 1 hour)
func StartIdempotencyCleaner(db *gorm.DB, interval time.Duration) {
	go func() {
		for {
			res := db.Exec("DELETE FROM idempotency_records WHERE created_at < NOW() - INTERVAL '24 hours'")
			if res.Error != nil {
				logger.Error("idempotency_cleanup_failed", map[string]interface{}{"error": res.Error.Error()})
			} else {
				logger.Info("idempotency_cleanup_done", map[string]interface{}{"rows_deleted": res.RowsAffected})
			}
			time.Sleep(interval)
		}
	}()
}
