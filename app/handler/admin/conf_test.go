package admin

import (
	"encoding/json"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"smusdt/app/handler/epay"
	"smusdt/app/model"
)

func TestValidPublicURLSetting(t *testing.T) {
	tests := []struct {
		name  string
		key   model.ConfKey
		value string
		want  bool
	}{
		{name: "empty support URL", key: model.PaymentSupportUrl, value: "", want: true},
		{name: "HTTPS support URL", key: model.PaymentSupportUrl, value: "https://support.example/help", want: true},
		{name: "HTTP support URL", key: model.PaymentSupportUrl, value: "http://support.example/help", want: false},
		{name: "javascript support URL", key: model.PaymentSupportUrl, value: "javascript:alert(1)", want: false},
		{name: "unrelated setting", key: model.PaymentCheckout, value: "sm", want: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := validPublicURLSetting(tt.key, tt.value); got != tt.want {
				t.Fatalf("validPublicURLSetting(%q, %q) = %v, want %v", tt.key, tt.value, got, tt.want)
			}
		})
	}
}

func TestValidateConfValuePaymentTimeout(t *testing.T) {
	tests := []struct {
		name    string
		value   string
		wantErr bool
	}{
		{name: "empty uses default", value: ""},
		{name: "minimum", value: "180"},
		{name: "maximum", value: "86400"},
		{name: "below minimum", value: "179", wantErr: true},
		{name: "above maximum", value: "86401", wantErr: true},
		{name: "not a number", value: "abc", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateConfValue(model.PaymentTimeout, tt.value)
			if (err != nil) != tt.wantErr {
				t.Fatalf("validateConfValue(%q) error = %v, wantErr=%t", tt.value, err, tt.wantErr)
			}
		})
	}
}

func TestRemovedMQTTSettingsCannotBeRecreated(t *testing.T) {
	for key := range editableConfKeys {
		if strings.HasPrefix(string(key), "mqtt_") {
			t.Fatalf("obsolete setting %q is editable", key)
		}
	}
}

func TestSensitiveConfigurationValuesAreMasked(t *testing.T) {
	tests := []struct {
		key      model.ConfKey
		value    string
		wantSafe string
	}{
		{key: model.ApiAuthToken, value: "token-value", wantSafe: maskedConfValue},
		{key: model.NotifierParams, value: `{"bot_token":"test-token"}`, wantSafe: maskedConfValue},
		{key: model.ExchangeOKXSecretKey, value: "secret-value", wantSafe: maskedConfValue},
		{key: model.RpcEndpointEthereum, value: "https://rpc.invalid/key", wantSafe: maskedConfValue},
		{key: model.RpcGlobalConfigUrlTon, value: "https://ton.invalid/key", wantSafe: maskedConfValue},
		{key: model.RpcEndpointTronGridApiKey, value: "rpc-key", wantSafe: maskedConfValue},
		{key: model.AdminSecure, value: "/private-entry", wantSafe: "/private-entry"},
		{key: model.PaymentTimeout, value: "1200", wantSafe: "1200"},
	}
	for _, tt := range tests {
		t.Run(string(tt.key), func(t *testing.T) {
			if got := safeConfValue(tt.key, tt.value); got != tt.wantSafe {
				t.Fatalf("safeConfValue(%q) = %q, want %q", tt.key, got, tt.wantSafe)
			}
		})
	}
}

func TestConfGetsMasksSecretsWithoutMaskingSecureEntry(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "conf-api.db")+"?cache=shared&mode=rwc"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := db.AutoMigrate(&model.Conf{}); err != nil {
		t.Fatalf("migrate conf: %v", err)
	}
	if err := db.Create(&[]model.Conf{
		{K: model.ApiAuthToken, V: "secret-token"},
		{K: model.AdminSecure, V: "/private-entry"},
		{K: model.AdminUsername, V: "admin"},
	}).Error; err != nil {
		t.Fatal(err)
	}
	previousDB := model.Db
	model.Db = db
	t.Cleanup(func() {
		model.Db = previousDB
		if sqlDB, dbErr := db.DB(); dbErr == nil {
			_ = sqlDB.Close()
		}
	})

	gin.SetMode(gin.TestMode)
	request := httptest.NewRequest("POST", "/api/conf/gets", strings.NewReader(`{"keys":["api_auth_token","admin_secure","admin_username"]}`))
	request.Header.Set("Content-Type", "application/json")
	writer := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(writer)
	ctx.Request = request
	(Conf{}).Gets(ctx)

	var response struct {
		Code int               `json:"code"`
		Data map[string]string `json:"data"`
	}
	if err := json.Unmarshal(writer.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode conf response %q: %v", writer.Body.String(), err)
	}
	if response.Code != 200 || response.Data["api_auth_token"] != maskedConfValue || response.Data["admin_secure"] != "/private-entry" {
		t.Fatalf("conf response = %+v", response)
	}

	request = httptest.NewRequest("POST", "/api/conf/sets", strings.NewReader(`[{"key":"admin_username","value":"owner"},{"key":"admin_secure","value":"/private-entry"}]`))
	request.Header.Set("Content-Type", "application/json")
	writer = httptest.NewRecorder()
	ctx, _ = gin.CreateTestContext(writer)
	ctx.Request = request
	(Conf{}).Sets(ctx)
	var secure model.Conf
	if err := db.Where("k = ?", model.AdminSecure).First(&secure).Error; err != nil {
		t.Fatal(err)
	}
	if secure.V != "/private-entry" {
		t.Fatalf("secure entry after save = %q", secure.V)
	}
}

func TestConfSetsRejectsInternalSecurityKeys(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "conf-security.db")+"?cache=shared&mode=rwc"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := db.AutoMigrate(&model.Conf{}); err != nil {
		t.Fatalf("migrate conf: %v", err)
	}
	if err := db.Create(&[]model.Conf{
		{K: model.AdminPassword, V: "original-hash"},
		{K: model.SystemInstallLock, V: "1"},
	}).Error; err != nil {
		t.Fatal(err)
	}
	previousDB := model.Db
	model.Db = db
	t.Cleanup(func() {
		model.Db = previousDB
		if sqlDB, dbErr := db.DB(); dbErr == nil {
			_ = sqlDB.Close()
		}
	})

	gin.SetMode(gin.TestMode)
	request := httptest.NewRequest("POST", "/api/conf/sets", strings.NewReader(`[{"key":"admin_password","value":"attacker-value"},{"key":"payment_timeout","value":"600"}]`))
	request.Header.Set("Content-Type", "application/json")
	writer := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(writer)
	ctx.Request = request
	(Conf{}).Sets(ctx)

	var response struct {
		Code int `json:"code"`
	}
	if err := json.Unmarshal(writer.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response %q: %v", writer.Body.String(), err)
	}
	if response.Code != 400 {
		t.Fatalf("response code = %d, want 400", response.Code)
	}
	if got := model.GetK(model.AdminPassword); got != "original-hash" {
		t.Fatalf("admin password = %q, want original hash", got)
	}
	var timeoutCount int64
	if err := db.Model(&model.Conf{}).Where("k = ?", model.PaymentTimeout).Count(&timeoutCount).Error; err != nil {
		t.Fatal(err)
	}
	if timeoutCount != 0 {
		t.Fatal("mixed request partially saved an editable configuration")
	}
}

func TestConfDelCannotRemoveRequiredConfiguration(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "conf-delete.db")+"?cache=shared&mode=rwc"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := db.AutoMigrate(&model.Conf{}); err != nil {
		t.Fatalf("migrate conf: %v", err)
	}
	if err := db.Create(&model.Conf{K: model.PaymentTimeout, V: "1200"}).Error; err != nil {
		t.Fatal(err)
	}
	previousDB := model.Db
	model.Db = db
	t.Cleanup(func() {
		model.Db = previousDB
		if sqlDB, dbErr := db.DB(); dbErr == nil {
			_ = sqlDB.Close()
		}
	})

	request := httptest.NewRequest("POST", "/api/conf/del", strings.NewReader(`{"key":"payment_timeout"}`))
	request.Header.Set("Content-Type", "application/json")
	writer := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(writer)
	ctx.Request = request
	(Conf{}).Del(ctx)

	var response struct {
		Code int `json:"code"`
	}
	if err := json.Unmarshal(writer.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response %q: %v", writer.Body.String(), err)
	}
	if response.Code != 400 {
		t.Fatalf("response code = %d, want 400", response.Code)
	}
	if got := model.GetK(model.PaymentTimeout); got != "1200" {
		t.Fatalf("payment timeout = %q, want preserved value", got)
	}
}

func TestNotifierConfigReadsAndClearsTelegramTopic(t *testing.T) {
	db := newAdminOrderTestDB(t)
	if err := db.AutoMigrate(&model.Conf{}); err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&[]model.Conf{
		{K: model.NotifierChannel, V: "telegram"},
		{K: model.NotifierParams, V: `{"bot_token":"test-token","chat_id":-1001234567890,"topic_id":42,"extra":"private"}`},
	}).Error; err != nil {
		t.Fatal(err)
	}

	post := func(path, body string, handler gin.HandlerFunc) map[string]string {
		t.Helper()
		out := httptest.NewRecorder()
		ctx, _ := gin.CreateTestContext(out)
		ctx.Request = httptest.NewRequest("POST", "/api/conf/"+path, strings.NewReader(body))
		ctx.Request.Header.Set("Content-Type", "application/json")
		handler(ctx)
		if path == "notifier_config" && out.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("notification credentials must not be cached")
		}
		var reply struct {
			Code int
			Data map[string]string
		}
		if err := json.Unmarshal(out.Body.Bytes(), &reply); err != nil || reply.Code != 200 {
			t.Fatalf("%s: code %d, error %v", path, reply.Code, err)
		}
		return reply.Data
	}
	read := func() map[string]string { return post("notifier_config", "{}", (Conf{}).NotifierConfig) }
	if data := read(); len(data) != 4 || data["notifier_channel"] != "telegram" || data["bot_token"] != "test-token" ||
		data["chat_id"] != "-1001234567890" || data["topic_id"] != "42" {
		t.Fatal("expected only Telegram form fields with numeric IDs converted to strings")
	}
	post("notifier", `{"channel":"telegram","params":{"bot_token":"[已配置]","chat_id":""}}`, (Conf{}).Notifier)
	if data := read(); data["bot_token"] != "test-token" || data["chat_id"] != "-1001234567890" || data["topic_id"] != "42" {
		t.Fatal("omitted topic and masked fields should be preserved")
	}
	post("notifier", `{"channel":"telegram","params":{"bot_token":"updated","topic_id":""}}`, (Conf{}).Notifier)
	if data := read(); data["bot_token"] != "updated" || data["chat_id"] != "-1001234567890" || data["topic_id"] != "" {
		t.Fatal("an empty topic should clear only the topic")
	}
	post("notifier", `{"channel":"none","params":{}}`, (Conf{}).Notifier)
	if data := read(); len(data) != 1 || data["notifier_channel"] != "none" || model.GetK(model.NotifierParams) != "{}" {
		t.Fatal("disabling notifications should clear the saved Telegram credentials")
	}
}

func TestApiAuthTokenReadAndResetKeepGenericReadsMasked(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "conf-token.db")+"?cache=shared&mode=rwc"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := db.AutoMigrate(&model.Conf{}); err != nil {
		t.Fatalf("migrate conf: %v", err)
	}
	previousDB := model.Db
	model.Db = db
	t.Cleanup(func() {
		model.Db = previousDB
		if sqlDB, dbErr := db.DB(); dbErr == nil {
			_ = sqlDB.Close()
		}
	})

	gin.SetMode(gin.TestMode)
	requestCredentials := func(path string, handler gin.HandlerFunc) map[string]string {
		t.Helper()
		writer := httptest.NewRecorder()
		ctx, _ := gin.CreateTestContext(writer)
		ctx.Request = httptest.NewRequest("POST", "/api/conf/"+path, nil)
		handler(ctx)
		if writer.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("token response must not be cached")
		}
		var response struct {
			Code int               `json:"code"`
			Data map[string]string `json:"data"`
		}
		if err := json.Unmarshal(writer.Body.Bytes(), &response); err != nil {
			t.Fatal(err)
		}
		if response.Code != 200 || response.Data["pid"] != epay.Pid {
			t.Fatalf("response = %+v, want fixed PID %q", response, epay.Pid)
		}
		return response.Data
	}
	read := func() map[string]string { return requestCredentials("api_auth_token", (Conf{}).ApiAuthToken) }
	if read()["token"] != "" {
		t.Fatal("reading an unconfigured token should not generate one")
	}
	if err := db.Create(&model.Conf{K: model.ApiAuthToken, V: "old-token"}).Error; err != nil {
		t.Fatal(err)
	}
	if read()["token"] != "old-token" || model.AuthToken() != "old-token" {
		t.Fatal("reading the existing token must not rotate it")
	}
	token := requestCredentials("reset_api_auth_token", (Conf{}).ResetApiAuthToken)["token"]
	if len(token) != 64 || model.AuthToken() != token || read()["token"] != token {
		t.Fatal("the API and the settings page must use the same token after reset")
	}
	if got := safeConfValue(model.ApiAuthToken, model.GetK(model.ApiAuthToken)); got != maskedConfValue {
		t.Fatal("generic configuration reads must still mask the API token")
	}
}
