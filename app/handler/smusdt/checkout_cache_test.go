package smusdt

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"smusdt/app/model"
)

func TestCheckoutDisablesBrowserCaching(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "checkout-cache.db")), &gorm.Config{})
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	if err := db.AutoMigrate(&model.Order{}); err != nil {
		t.Fatalf("migrate order: %v", err)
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
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodGet, "/pay/checkout/missing", nil)
	ctx.Request.Header.Set("Accept-Language", "en-US,en;q=0.9")
	ctx.Params = gin.Params{{Key: "trade_id", Value: "missing"}}

	(Smusdt{}).Checkout(ctx)

	if got := recorder.Body.String(); got != "Order not found." {
		t.Fatalf("English checkout error = %q", got)
	}
	if got := recorder.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store", got)
	}
}

func TestCheckoutErrorsKeepMessageAndProvideTranslationCode(t *testing.T) {
	for _, tc := range []struct {
		handler gin.HandlerFunc
		body    string
		code    string
	}{
		{Smusdt{}.Info, "{}", "badRequest"},
		{Smusdt{}.GetMethods, "{}", "badRequest"},
		{Smusdt{}.UpdateOrder, "{}", "badRequest"},
		{Smusdt{}.SubmitTxHash, `{"trade_id":"test","tx_hash":""}`, "invalidHash"},
	} {
		recorder := httptest.NewRecorder()
		ctx, _ := gin.CreateTestContext(recorder)
		ctx.Request = httptest.NewRequest(http.MethodPost, "/", strings.NewReader(tc.body))
		tc.handler(ctx)
		var result struct {
			Status  int    `json:"status_code"`
			Code    string `json:"error_code"`
			Message string `json:"message"`
		}
		if err := json.Unmarshal(recorder.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		if result.Status != 400 || result.Code != tc.code || result.Message == "" {
			t.Errorf("unexpected checkout error: %+v", result)
		}
	}
}
