package migration

import (
	"github.com/go-gormigrate/gormigrate/v2"
	"gorm.io/gorm"
)

func m202612261233RemoveMQTTConfig() *gormigrate.Migration {
	return &gormigrate.Migration{
		ID: "202612261233_remove_mqtt_config",
		Migrate: func(tx *gorm.DB) error {
			if !tx.Migrator().HasTable("sm_conf") {
				return nil
			}
			return tx.Exec(`DELETE FROM sm_conf WHERE k IN (
				'mqtt_host', 'mqtt_port', 'mqtt_user', 'mqtt_pass',
				'mqtt_publish_qos', 'mqtt_topic_prefix', 'mqtt_networks'
			)`).Error
		},
	}
}
