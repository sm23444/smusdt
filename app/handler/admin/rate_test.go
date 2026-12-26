package admin

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"smusdt/app/model"
)

func TestRateListOnlyReturnsSupportedFiat(t *testing.T) {
	db := newAdminOrderTestDB(t)
	if err := db.AutoMigrate(&model.Rate{}, &model.Conf{}); err != nil {
		t.Fatalf("migrate rate tables: %v", err)
	}
	if err := db.Create(&[]model.Rate{
		{Fiat: string(model.CNY), Crypto: string(model.USDT), Rate: "7.2", RawRate: 7.2},
		{Fiat: string(model.USD), Crypto: string(model.USDT), Rate: "1", RawRate: 1},
		{Fiat: "ZZZ", Crypto: string(model.USDT), Rate: "0.9", RawRate: 0.9},
	}).Error; err != nil {
		t.Fatalf("create rates: %v", err)
	}

	gin.SetMode(gin.TestMode)
	request := httptest.NewRequest("POST", "/api/rate/list", strings.NewReader(`{"page":1,"size":20,"sort":"desc"}`))
	request.Header.Set("Content-Type", "application/json")
	writer := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(writer)
	ctx.Request = request
	(Rate{}).List(ctx)

	var response struct {
		Code int `json:"code"`
		Data []struct {
			Fiat string `json:"fiat"`
		} `json:"data"`
		Total int64 `json:"total"`
	}
	if err := json.Unmarshal(writer.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response %q: %v", writer.Body.String(), err)
	}
	if response.Code != 200 || response.Total != 2 || len(response.Data) != 2 {
		t.Fatalf("rate response = %+v, want only CNY and USD", response)
	}
	for _, rate := range response.Data {
		if rate.Fiat != string(model.CNY) && rate.Fiat != string(model.USD) {
			t.Fatalf("unsupported fiat returned: %s", rate.Fiat)
		}
	}
}

func TestRateListCollapsesUnchangedSamplesBeforePagination(t *testing.T) {
	db := newAdminOrderTestDB(t)
	if err := db.AutoMigrate(&model.Rate{}, &model.Conf{}); err != nil {
		t.Fatalf("migrate rate tables: %v", err)
	}

	samples := []model.Rate{
		{Fiat: "CNY", Crypto: "USDT", Rate: "7.2", RawRate: 7.2},
		{Fiat: "USD", Crypto: "USDT", Rate: "7.2", RawRate: 7.2},
		{Fiat: "CNY", Crypto: "USDT", Rate: "7.2", RawRate: 7.2},
		{Fiat: "CNY", Crypto: "USDT", Rate: "7.3", RawRate: 7.3},
		{Fiat: "CNY", Crypto: "USDT", Rate: "7.2", RawRate: 7.2},
		{Fiat: "CNY", Crypto: "USDT", Rate: "7.2", RawRate: 7.2, Syntax: "7.2"},
		{Fiat: "CNY", Crypto: "USDT", Rate: "7.2", RawRate: 7.21, Syntax: "7.2"},
		{Fiat: "CNY", Crypto: "USDT", Rate: "7.2", RawRate: 7.21, Syntax: "7.2"},
	}
	if err := db.Create(&samples).Error; err != nil {
		t.Fatalf("create samples: %v", err)
	}
	for i, sample := range samples {
		day := []string{"01", "01", "02", "03", "04", "05", "06", "07"}[i]
		if err := db.Exec("UPDATE sm_rate SET created_at = ? WHERE id = ?", "2026-12-"+day+" 12:00:00", sample.ID).Error; err != nil {
			t.Fatalf("set sample time: %v", err)
		}
	}

	gin.SetMode(gin.TestMode)
	check := func(name, body string, wantTotal int64, sampleIndexes ...int) {
		t.Helper()
		t.Run(name, func(t *testing.T) {
			request := httptest.NewRequest("POST", "/api/rate/list", strings.NewReader(body))
			request.Header.Set("Content-Type", "application/json")
			writer := httptest.NewRecorder()
			ctx, _ := gin.CreateTestContext(writer)
			ctx.Request = request
			(Rate{}).List(ctx)

			var response struct {
				Code int `json:"code"`
				Data []struct {
					ID int64 `json:"id"`
				} `json:"data"`
				Total int64 `json:"total"`
			}
			if err := json.Unmarshal(writer.Body.Bytes(), &response); err != nil {
				t.Fatalf("decode response %q: %v", writer.Body.String(), err)
			}
			got := make([]int64, 0, len(response.Data))
			want := make([]int64, 0, len(sampleIndexes))
			for _, rate := range response.Data {
				got = append(got, rate.ID)
			}
			for _, index := range sampleIndexes {
				want = append(want, samples[index].ID)
			}
			if response.Code != 200 || response.Total != wantTotal || !reflect.DeepEqual(got, want) {
				t.Fatalf("ids = %v, want %v; total = %d, want %d; response: %s", got, want, response.Total, wantTotal, writer.Body.String())
			}
		})
	}
	check("page one", `{"page":1,"size":3,"sort":"desc","collapse_unchanged":true}`, 6, 7, 5, 4)
	check("page two", `{"page":2,"size":3,"sort":"desc","collapse_unchanged":true}`, 6, 3, 2, 1)
	check("filter pair and date", `{"page":1,"size":20,"sort":"asc","fiat":"CNY","crypto":"USDT","collapse_unchanged":true,"datetime":["2026-12-01 00:00:00","2026-12-06 23:59:59"]}`, 5, 2, 3, 4, 5, 6)
	check("all samples", `{"page":1,"size":20,"sort":"desc"}`, 8, 7, 6, 5, 4, 3, 2, 1, 0)
}

func TestRateSetSyntaxRejectsUnsupportedFiat(t *testing.T) {
	db := newAdminOrderTestDB(t)
	if err := db.AutoMigrate(&model.Conf{}); err != nil {
		t.Fatalf("migrate conf table: %v", err)
	}
	gin.SetMode(gin.TestMode)
	request := httptest.NewRequest("POST", "/api/rate/set_syntax", strings.NewReader(`{"fiat":"ZZZ","crypto":"USDT","syntax":""}`))
	request.Header.Set("Content-Type", "application/json")
	writer := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(writer)
	ctx.Request = request
	(Rate{}).SetSyntax(ctx)

	if !strings.Contains(writer.Body.String(), `"code":400`) {
		t.Fatalf("syntax response = %q, want code 400", writer.Body.String())
	}
	var count int64
	if err := db.Model(&model.Conf{}).Where("k = ?", "rate_float_USDT_ZZZ").Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatal("unsupported fiat syntax was saved")
	}
}

func TestRateSyncOnlyStoresSupportedFiatAndReportsWriteFailure(t *testing.T) {
	db := newAdminOrderTestDB(t)
	if err := db.AutoMigrate(&model.Conf{}, &model.Rate{}); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v3/simple/price" {
			t.Errorf("unexpected quote path %q", r.URL.Path)
		}
		_, _ = fmt.Fprint(w, "{\"tether\":{\"usd\":1,\"cny\":7.2,\"eur\":0.9}}")
	}))
	defer srv.Close()
	oldURL := model.GetC(model.RateSyncCoingeckoApiUrl)
	t.Cleanup(func() { _ = model.SetK(model.RateSyncCoingeckoApiUrl, oldURL) })
	if err := model.SetK(model.RateSyncCoingeckoApiUrl, srv.URL); err != nil {
		t.Fatal(err)
	}
	if err := model.CoingeckoRate(); err != nil {
		t.Fatal(err)
	}
	var fiats []string
	if err := db.Model(&model.Rate{}).Order("fiat").Pluck("fiat", &fiats).Error; err != nil || !reflect.DeepEqual(fiats, []string{"CNY", "USD"}) {
		t.Fatalf("saved fiats = %v, error = %v", fiats, err)
	}
	injected := errors.New("rate write rejected by test database")
	if err := db.Callback().Create().Before("gorm:create").Register("rate_test:write_failure", func(tx *gorm.DB) {
		if tx.Statement.Table == "sm_rate" {
			tx.AddError(injected)
		}
	}); err != nil {
		t.Fatal(err)
	}
	if err := model.CoingeckoRate(); !errors.Is(err, injected) {
		t.Fatalf("sync write error = %v", err)
	}
	writer := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(writer)
	ctx.Request = httptest.NewRequest(http.MethodPost, "/api/rate/sync", nil)
	(Rate{}).Sync(ctx)
	var response struct{ Code int }
	if err := json.Unmarshal(writer.Body.Bytes(), &response); err != nil || response.Code == 200 || !strings.Contains(writer.Body.String(), injected.Error()) {
		t.Fatalf("unexpected sync response: %s, %v", writer.Body.String(), err)
	}
}
