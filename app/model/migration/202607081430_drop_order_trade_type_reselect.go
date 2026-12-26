package migration

import (
	"github.com/go-gormigrate/gormigrate/v2"
	"gorm.io/gorm"
)

// 202607081430 - 删除 sm_order.trade_type_reselect 列
func m202607081430DropOrderTradeTypeReselect() *gormigrate.Migration {
	return &gormigrate.Migration{
		ID: "202607081430_drop_order_trade_type_reselect",
		Migrate: func(tx *gorm.DB) error {
			if !tx.Migrator().HasTable("sm_order") {
				return nil
			}
			if tx.Migrator().HasColumn("sm_order", "trade_type_reselect") {
				return tx.Exec("ALTER TABLE sm_order DROP COLUMN trade_type_reselect").Error
			}
			return nil
		},
		Rollback: func(tx *gorm.DB) error {
			if !tx.Migrator().HasTable("sm_order") {
				return nil
			}
			if !tx.Migrator().HasColumn("sm_order", "trade_type_reselect") {
				return tx.Exec("ALTER TABLE sm_order ADD COLUMN trade_type_reselect INTEGER NOT NULL DEFAULT 0").Error
			}
			return nil
		},
	}
}
