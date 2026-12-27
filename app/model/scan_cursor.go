package model

import (
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm/clause"
)

// ScanCursor records per-source progress. An expiry cursor means ChainScanner
// has persisted the recovery work, not that a payment has been confirmed.
type ScanCursor struct {
	Key       string    `gorm:"column:key;type:varchar(128);primaryKey;not null" json:"key"`
	Position  int64     `gorm:"column:position;not null" json:"position"`
	UpdatedAt time.Time `gorm:"column:updated_at;not null;autoUpdateTime" json:"updated_at"`
}

func (ScanCursor) TableName() string {
	return "sm_scan_cursor"
}

func LoadScanCursor(key string) (int64, bool, error) {
	key = strings.TrimSpace(key)
	if key == "" {
		return 0, false, fmt.Errorf("扫描游标键为空")
	}

	var cursor ScanCursor
	result := Db.Where("key = ?", key).Limit(1).Find(&cursor)
	return cursor.Position, result.RowsAffected > 0, result.Error
}

func SaveScanCursor(key string, position int64) error {
	key = strings.TrimSpace(key)
	if key == "" || position < 0 {
		return fmt.Errorf("扫描游标 %q 在 %d 处无效", key, position)
	}

	cursor := ScanCursor{Key: key, Position: position, UpdatedAt: time.Now()}
	return Db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "key"}},
		DoUpdates: clause.AssignmentColumns([]string{"position", "updated_at"}),
	}).Create(&cursor).Error
}
