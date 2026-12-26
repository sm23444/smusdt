package migration

import (
	"github.com/go-gormigrate/gormigrate/v2"
	"gorm.io/gorm"
)

func m202612261210RemoveWalletNotifications() *gormigrate.Migration {
	return &gormigrate.Migration{
		ID: "202612261210_remove_wallet_notifications",
		Migrate: func(tx *gorm.DB) error {
			if tx.Migrator().HasColumn("sm_wallet", "other_notify") {
				if err := tx.Exec("ALTER TABLE sm_wallet DROP COLUMN other_notify").Error; err != nil {
					return err
				}
			}
			if tx.Migrator().HasTable("sm_conf") {
				if err := tx.Exec("DELETE FROM sm_conf WHERE k = ?", "monitor_min_amount").Error; err != nil {
					return err
				}
			}
			// 仅用于钱包提醒去重，订单回调状态保存在订单表中。
			return tx.Exec("DROP TABLE IF EXISTS sm_notify").Error
		},
	}
}
