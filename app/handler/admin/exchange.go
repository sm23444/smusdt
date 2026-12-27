package admin

import (
	"context"
	"os"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"smusdt/app/handler/base"
	"smusdt/app/integrations/exchange"
	"smusdt/app/model"
	"smusdt/app/task"
)

type Exchange struct{}

type exchangeProviderConfig struct {
	Enabled    bool   `json:"enabled"`
	APIURL     string `json:"api_url"`
	APIKey     string `json:"api_key"`
	SecretKey  string `json:"secret_key"`
	Passphrase string `json:"passphrase"`
	UID        string `json:"uid"`
}

type exchangeSaveReq struct {
	PollInterval string                 `json:"poll_interval"`
	Timeout      string                 `json:"timeout"`
	Binance      exchangeProviderConfig `json:"binance"`
	OKX          exchangeProviderConfig `json:"okx"`
}

type exchangeTestReq struct {
	Provider   string `json:"provider" binding:"required"`
	APIURL     string `json:"api_url"`
	APIKey     string `json:"api_key"`
	SecretKey  string `json:"secret_key"`
	Passphrase string `json:"passphrase"`
	UID        string `json:"uid"`
}

type exchangeProviderView struct {
	Enabled              bool                 `json:"enabled"`
	APIURL               string               `json:"api_url"`
	UID                  string               `json:"uid"`
	APIKey               string               `json:"api_key"`
	SecretKey            string               `json:"secret_key"`
	Passphrase           string               `json:"passphrase"`
	APIKeyConfigured     bool                 `json:"api_key_configured"`
	SecretKeyConfigured  bool                 `json:"secret_key_configured"`
	PassphraseConfigured bool                 `json:"passphrase_configured"`
	Source               string               `json:"source"`
	Methods              []exchangeMethodView `json:"methods"`
}

type exchangeMethodView struct {
	ID     int64        `json:"id"`
	Crypto model.Crypto `json:"crypto"`
	Status uint8        `json:"status"`
}

func exchangeMethods(provider, uid string) ([]exchangeMethodView, error) {
	methods := make([]exchangeMethodView, 0, 2)
	if uid == "" {
		return methods, nil
	}
	trades := make([]model.TradeType, 0, 2)
	for _, asset := range model.GetExchangeAssets() {
		trades = append(trades, model.GetExchangeTradeType(provider, asset))
	}
	var wallets []model.Wallet
	if err := model.Db.Where("address = ? AND trade_type IN ?", uid, trades).Order("trade_type DESC").Find(&wallets).Error; err != nil {
		return nil, err
	}
	for _, w := range wallets {
		cfg, _ := model.GetTradeConfig(model.TradeType(w.TradeType))
		methods = append(methods, exchangeMethodView{w.ID, cfg.Crypto, w.Status})
	}
	return methods, nil
}

var exchangeEnvKeys = map[model.ConfKey]string{
	model.ExchangePollInterval:     "SMUSDT_EXCHANGE_POLL_INTERVAL",
	model.ExchangeTimeout:          "SMUSDT_EXCHANGE_TIMEOUT",
	model.ExchangeBinanceAPIKey:    "SMUSDT_BINANCE_API_KEY",
	model.ExchangeBinanceSecretKey: "SMUSDT_BINANCE_SECRET_KEY",
	model.ExchangeBinanceUID:       "SMUSDT_BINANCE_UID",
	model.ExchangeBinanceAPIURL:    "SMUSDT_BINANCE_API_URL",
	model.ExchangeOKXAPIKey:        "SMUSDT_OKX_API_KEY",
	model.ExchangeOKXSecretKey:     "SMUSDT_OKX_SECRET_KEY",
	model.ExchangeOKXPassphrase:    "SMUSDT_OKX_PASSPHRASE",
	model.ExchangeOKXUID:           "SMUSDT_OKX_UID",
	model.ExchangeOKXAPIURL:        "SMUSDT_OKX_API_URL",
}

func (Exchange) Config(ctx *gin.Context) {
	binanceAPIKey := effectiveExchangeValue(model.ExchangeBinanceAPIKey)
	binanceSecret := effectiveExchangeValue(model.ExchangeBinanceSecretKey)
	binanceUID := effectiveExchangeValue(model.ExchangeBinanceUID)
	okxAPIKey := effectiveExchangeValue(model.ExchangeOKXAPIKey)
	okxSecret := effectiveExchangeValue(model.ExchangeOKXSecretKey)
	okxPassphrase := effectiveExchangeValue(model.ExchangeOKXPassphrase)
	okxUID := effectiveExchangeValue(model.ExchangeOKXUID)

	binanceMethods, err := exchangeMethods("binance", binanceUID)
	if err != nil {
		base.Error(ctx, err)
		return
	}
	okxMethods, err := exchangeMethods("okx", okxUID)
	if err != nil {
		base.Error(ctx, err)
		return
	}
	base.Ok(ctx, gin.H{
		"poll_interval": valueOrDefault(effectiveExchangeValue(model.ExchangePollInterval), "10s"),
		"timeout":       valueOrDefault(effectiveExchangeValue(model.ExchangeTimeout), "8s"),
		"binance": exchangeProviderView{
			Methods:             binanceMethods,
			Enabled:             providerEnabled(model.ExchangeBinanceEnabled, binanceAPIKey, binanceSecret, binanceUID),
			APIURL:              valueOrDefault(effectiveExchangeValue(model.ExchangeBinanceAPIURL), "https://api-gcp.binance.com"),
			UID:                 binanceUID,
			APIKey:              binanceAPIKey,
			SecretKey:           binanceSecret,
			APIKeyConfigured:    binanceAPIKey != "",
			SecretKeyConfigured: binanceSecret != "",
			Source:              providerSource(model.ExchangeBinanceAPIKey, model.ExchangeBinanceSecretKey),
		},
		"okx": exchangeProviderView{
			Methods:              okxMethods,
			Enabled:              providerEnabled(model.ExchangeOKXEnabled, okxAPIKey, okxSecret, okxPassphrase, okxUID),
			APIURL:               valueOrDefault(effectiveExchangeValue(model.ExchangeOKXAPIURL), "https://www.okx.com"),
			UID:                  okxUID,
			APIKey:               okxAPIKey,
			SecretKey:            okxSecret,
			Passphrase:           okxPassphrase,
			APIKeyConfigured:     okxAPIKey != "",
			SecretKeyConfigured:  okxSecret != "",
			PassphraseConfigured: okxPassphrase != "",
			Source:               providerSource(model.ExchangeOKXAPIKey, model.ExchangeOKXSecretKey, model.ExchangeOKXPassphrase),
		},
	})
}

func (Exchange) Save(ctx *gin.Context) {
	var req exchangeSaveReq
	if err := ctx.ShouldBindJSON(&req); err != nil {
		base.BadRequest(ctx, err.Error())
		return
	}

	values := exchangeSaveValues(req)
	if err := validateExchangeValues(values); err != nil {
		base.BadRequest(ctx, localizedExchangeError(err))
		return
	}

	if err := model.Db.Transaction(func(tx *gorm.DB) error {
		keys := make([]model.ConfKey, 0, len(values))
		rows := make([]model.Conf, 0, len(values))
		for key, value := range values {
			keys = append(keys, key)
			rows = append(rows, model.Conf{K: key, V: value})
		}
		if err := tx.Where("k IN ?", keys).Delete(&model.Conf{}).Error; err != nil {
			return err
		}
		return tx.Create(&rows).Error
	}); err != nil {
		base.Error(ctx, err)
		return
	}

	model.RefreshC()
	if err := task.ReloadExchangePayments(); err != nil {
		base.Error(ctx, err)
		return
	}
	base.Ok(ctx, "交易所配置已保存并生效")
}

func (Exchange) Test(ctx *gin.Context) {
	var req exchangeTestReq
	if err := ctx.ShouldBindJSON(&req); err != nil {
		base.BadRequest(ctx, err.Error())
		return
	}
	testCtx, cancel := context.WithTimeout(ctx.Request.Context(), 30*time.Second)
	defer cancel()
	overrides := make(map[string]string)
	switch strings.ToLower(strings.TrimSpace(req.Provider)) {
	case "binance":
		overrides = map[string]string{
			"SMUSDT_BINANCE_API_URL":    req.APIURL,
			"SMUSDT_BINANCE_API_KEY":    req.APIKey,
			"SMUSDT_BINANCE_SECRET_KEY": req.SecretKey,
			"SMUSDT_BINANCE_UID":        req.UID,
		}
	case "okx":
		overrides = map[string]string{
			"SMUSDT_OKX_API_URL":    req.APIURL,
			"SMUSDT_OKX_API_KEY":    req.APIKey,
			"SMUSDT_OKX_SECRET_KEY": req.SecretKey,
			"SMUSDT_OKX_PASSPHRASE": req.Passphrase,
			"SMUSDT_OKX_UID":        req.UID,
		}
	}
	count, err := task.TestExchangePayment(testCtx, req.Provider, overrides)
	if err != nil {
		base.BadRequest(ctx, localizedExchangeError(err))
		return
	}
	base.Ok(ctx, gin.H{"provider": strings.ToLower(req.Provider), "transactions_24h": count})
}

func localizedExchangeError(err error) string {
	message := err.Error()
	if strings.HasPrefix(message, "invalid Binance API URL:") {
		return "币安 API 地址无效：" + strings.TrimSpace(strings.TrimPrefix(message, "invalid Binance API URL:"))
	}
	if strings.HasPrefix(message, "invalid OKX API URL:") {
		return "欧易 API 地址无效：" + strings.TrimSpace(strings.TrimPrefix(message, "invalid OKX API URL:"))
	}
	replacements := []struct {
		from string
		to   string
	}{
		{"invalid Binance exchange payment configuration", "币安交易所收款配置无效，请检查 API Key、Secret Key 和 UID"},
		{"invalid OKX exchange payment configuration", "欧易交易所收款配置无效，请检查 API Key、Secret Key、Passphrase 和 UID"},
		{"Binance exchange payments require API key, secret key, and UID", "币安交易所收款需要填写 API Key、Secret Key 和 UID"},
		{"OKX exchange payments require API key, secret key, passphrase, and UID", "欧易交易所收款需要填写 API Key、Secret Key、Passphrase 和 UID"},
		{"Binance credentials are not configured", "币安交易所凭据尚未配置"},
		{"OKX credentials are not configured", "欧易交易所凭据尚未配置"},
		{"unsupported exchange provider", "不支持的交易所类型"},
		{"Binance history range", "币安历史账单时间范围"},
		{"OKX history range", "欧易历史账单时间范围"},
		{"Binance history exceeded request limit", "币安历史账单超出单次请求限制"},
		{"Binance history window cannot be split", "币安历史账单时间范围无法拆分"},
		{"Binance Pay history rejected the request", "币安支付历史账单拒绝了请求"},
		{"Binance request failed", "币安请求失败"},
		{"Binance response read failed", "读取币安响应失败"},
		{"Binance returned invalid JSON", "币安返回的数据格式无效"},
		{"Binance time request failed", "币安时间请求失败"},
		{"Binance time response invalid", "币安时间响应无效"},
		{"OKX funding bill request rejected", "欧易资金账单请求被拒绝"},
		{"OKX funding bill cursor is invalid", "欧易资金账单游标无效"},
		{"OKX funding bill cursor did not advance", "欧易资金账单游标没有推进"},
		{"OKX account validation failed", "欧易账户校验失败"},
		{"OKX request failed", "欧易请求失败"},
		{"OKX response read failed", "读取欧易响应失败"},
		{"OKX returned invalid JSON", "欧易返回的数据格式无效"},
		{"OKX time request failed", "欧易时间请求失败"},
		{"OKX time response invalid", "欧易时间响应无效"},
		{"OKX time response rejected", "欧易时间响应被拒绝"},
		{"OKX time response timestamp invalid", "欧易时间响应中的时间戳无效"},
	}
	for _, item := range replacements {
		if strings.Contains(message, item.from) {
			return strings.Replace(message, item.from, item.to, 1)
		}
	}
	return message
}

func exchangeSaveValues(req exchangeSaveReq) map[model.ConfKey]string {
	values := map[model.ConfKey]string{
		model.ExchangePollInterval:   strings.TrimSpace(req.PollInterval),
		model.ExchangeTimeout:        strings.TrimSpace(req.Timeout),
		model.ExchangeBinanceEnabled: boolString(req.Binance.Enabled),
		model.ExchangeBinanceAPIURL:  strings.TrimRight(strings.TrimSpace(req.Binance.APIURL), "/"),
		model.ExchangeBinanceUID:     strings.TrimSpace(req.Binance.UID),
		model.ExchangeOKXEnabled:     boolString(req.OKX.Enabled),
		model.ExchangeOKXAPIURL:      strings.TrimRight(strings.TrimSpace(req.OKX.APIURL), "/"),
		model.ExchangeOKXUID:         strings.TrimSpace(req.OKX.UID),
	}
	setSecretValue(values, model.ExchangeBinanceAPIKey, req.Binance.APIKey)
	setSecretValue(values, model.ExchangeBinanceSecretKey, req.Binance.SecretKey)
	setSecretValue(values, model.ExchangeOKXAPIKey, req.OKX.APIKey)
	setSecretValue(values, model.ExchangeOKXSecretKey, req.OKX.SecretKey)
	setSecretValue(values, model.ExchangeOKXPassphrase, req.OKX.Passphrase)
	return values
}

func setSecretValue(values map[model.ConfKey]string, key model.ConfKey, submitted string) {
	if value := strings.TrimSpace(submitted); value != "" {
		values[key] = value
		return
	}
	if current := strings.TrimSpace(model.GetC(key)); current != "" {
		values[key] = current
	}
}

func validateExchangeValues(values map[model.ConfKey]string) error {
	lookup := func(envKey string) string {
		for confKey, key := range exchangeEnvKeys {
			if key != envKey {
				continue
			}
			if value, ok := values[confKey]; ok {
				return value
			}
			return effectiveExchangeValue(confKey)
		}
		return ""
	}
	if values[model.ExchangeBinanceEnabled] == "0" {
		previous := lookup
		lookup = func(key string) string {
			if strings.HasPrefix(key, "SMUSDT_BINANCE_") {
				return ""
			}
			return previous(key)
		}
	}
	if values[model.ExchangeOKXEnabled] == "0" {
		previous := lookup
		lookup = func(key string) string {
			if strings.HasPrefix(key, "SMUSDT_OKX_") {
				return ""
			}
			return previous(key)
		}
	}
	runtime, err := exchange.LoadRuntimeConfigFrom(lookup)
	if err != nil {
		return err
	}
	if runtime.Binance != nil {
		if _, err := exchange.NewBinanceClient(*runtime.Binance); err != nil {
			return err
		}
	}
	if runtime.OKX != nil {
		if _, err := exchange.NewOKXClient(*runtime.OKX); err != nil {
			return err
		}
	}
	return nil
}

func effectiveExchangeValue(key model.ConfKey) string {
	if value := strings.TrimSpace(model.GetC(key)); value != "" {
		return value
	}
	return strings.TrimSpace(os.Getenv(exchangeEnvKeys[key]))
}

func providerEnabled(key model.ConfKey, required ...string) bool {
	setting := model.GetC(key)
	if setting == "0" {
		return false
	}
	if setting == "1" {
		return true
	}
	for _, value := range required {
		if value == "" {
			return false
		}
	}
	return true
}

func providerSource(keys ...model.ConfKey) string {
	for _, key := range keys {
		if strings.TrimSpace(model.GetC(key)) != "" {
			return "database"
		}
	}
	for _, key := range keys {
		if strings.TrimSpace(os.Getenv(exchangeEnvKeys[key])) != "" {
			return "environment"
		}
	}
	return "none"
}

func boolString(value bool) string {
	if value {
		return "1"
	}
	return "0"
}

func valueOrDefault(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}
