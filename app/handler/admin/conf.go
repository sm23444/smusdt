package admin

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
	"gorm.io/gorm"
	"smusdt/app/handler/base"
	"smusdt/app/handler/epay"
	"smusdt/app/model"
	"smusdt/app/notifier"
	"smusdt/app/utils"
)

type Conf struct {
}

type confReq struct {
	Key   string `json:"key" binding:"required"`
	Value string `json:"value"`
}

type confGetsReq struct {
	Keys []string `json:"keys" binding:"required"`
}

type confSetsReq []confReq

const maskedConfValue = "[已配置]"

var editableConfKeys = map[model.ConfKey]struct{}{
	model.AdminUsername: {}, model.AdminSecure: {}, model.ApiAppUri: {},
	model.AtomUSDT: {}, model.AtomUSDC: {}, model.AtomTRX: {}, model.AtomBNB: {}, model.AtomETH: {}, model.AtomGRAM: {}, model.AtomExchangeUSDT: {}, model.AtomExchangeUSDC: {},
	model.PaymentMinAmount: {}, model.PaymentMaxAmount: {}, model.PaymentTimeout: {}, model.PaymentCheckout: {}, model.PaymentMatchMode: {}, model.PaymentSupportUrl: {}, model.PaymentLookbackHour: {}, model.PaymentNetworkSort: {},
	model.RateSyncCoingeckoApiUrl: {}, model.RateSyncCoingeckoApiKey: {}, model.RateSyncInterval: {}, model.RateSyncHistoryDays: {},
	model.NotifyMaxRetry: {}, model.HomeRedirectUrl: {},
}

func isEditableConfKey(key model.ConfKey) bool {
	_, ok := editableConfKeys[key]
	return ok
}

func validPublicURLSetting(key model.ConfKey, value string) bool {
	return key != model.PaymentSupportUrl || value == "" || utils.IsAllowedHTTPSURL(value)
}

func validateConfValue(key model.ConfKey, value string) error {
	if key != model.PaymentTimeout || value == "" {
		return nil
	}

	seconds, err := strconv.ParseInt(value, 10, 64)
	if err != nil || seconds < 180 || seconds > model.MaxTradeTimeoutSeconds {
		return fmt.Errorf("订单默认超时必须在 180 到 %d 秒之间", model.MaxTradeTimeoutSeconds)
	}
	return nil
}

type notifierConf struct {
	Channel string          `json:"channel" binding:"required"`
	Params  json.RawMessage `json:"params" binding:"required"`
}

func (Conf) Set(ctx *gin.Context) {
	var req confReq
	if err := ctx.ShouldBindJSON(&req); err != nil {
		base.BadRequest(ctx, err.Error())

		return
	}

	key := model.ConfKey(strings.TrimSpace(req.Key))
	if !isEditableConfKey(key) {
		base.BadRequest(ctx, "该配置项不能通过通用配置接口修改")
		return
	}
	value := strings.TrimSpace(req.Value)
	value = preserveMaskedConfValue(key, value)
	if !validPublicURLSetting(key, value) {
		base.BadRequest(ctx, "客服支持地址必须是有效的 HTTPS 地址")
		return
	}
	if err := validateConfValue(key, value); err != nil {
		base.BadRequest(ctx, err.Error())
		return
	}

	if err := model.SetK(key, value); err != nil {
		base.Error(ctx, err)
		return
	}

	base.Ok(ctx, "配置成功")
}

func (Conf) Get(ctx *gin.Context) {
	var req confReq
	if err := ctx.ShouldBindJSON(&req); err != nil {
		base.BadRequest(ctx, err.Error())

		return
	}

	key := model.ConfKey(strings.TrimSpace(req.Key))
	base.Ok(ctx, gin.H{"key": key, "value": safeConfValue(key, model.GetK(key))})
}

func (Conf) Del(ctx *gin.Context) {
	var req confReq
	if err := ctx.ShouldBindJSON(&req); err != nil {
		base.BadRequest(ctx, err.Error())

		return
	}

	base.BadRequest(ctx, "通用配置删除接口已禁用")
}

func (Conf) Gets(ctx *gin.Context) {
	var req confGetsReq
	if err := ctx.ShouldBindJSON(&req); err != nil {
		base.BadRequest(ctx, err.Error())

		return
	}

	var items = make([]model.Conf, 0)
	if err := model.Db.Where("k IN ?", req.Keys).Find(&items).Error; err != nil {
		base.Error(ctx, err)
		return
	}

	var data = gin.H{}
	for _, item := range items {
		data[string(item.K)] = safeConfValue(item.K, item.V)
	}

	base.Ok(ctx, data)
}

func (Conf) Sets(ctx *gin.Context) {
	var req confSetsReq
	if err := ctx.ShouldBindJSON(&req); err != nil {
		base.BadRequest(ctx, err.Error())

		return
	}
	if len(req) == 0 {
		base.Ok(ctx, "配置成功")
		return
	}

	keys := make([]string, 0)
	data := make([]model.Conf, 0)
	for _, item := range req {
		key := model.ConfKey(strings.TrimSpace(item.Key))
		if !isEditableConfKey(key) {
			base.BadRequest(ctx, "该配置项不能通过通用配置接口修改")
			return
		}
		value := strings.TrimSpace(item.Value)
		value = preserveMaskedConfValue(key, value)
		if !validPublicURLSetting(key, value) {
			base.BadRequest(ctx, "客服支持地址必须是有效的 HTTPS 地址")
			return
		}
		if err := validateConfValue(key, value); err != nil {
			base.BadRequest(ctx, err.Error())
			return
		}

		keys = append(keys, string(key))
		data = append(data, model.Conf{K: key, V: value})
	}

	if err := model.Db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("k IN ?", keys).Delete(&model.Conf{}).Error; err != nil {
			return err
		}
		return tx.Create(&data).Error
	}); err != nil {
		base.Error(ctx, err)
		return
	}
	if err := model.RefreshC(); err != nil {
		base.Error(ctx, err)
		return
	}

	base.Ok(ctx, "配置成功")
}

func safeConfValue(key model.ConfKey, value string) string {
	if model.IsSensitiveConfKey(key) && strings.TrimSpace(value) != "" {
		return maskedConfValue
	}
	return value
}

func preserveMaskedConfValue(key model.ConfKey, value string) string {
	if model.IsSensitiveConfKey(key) && value == maskedConfValue {
		return model.GetK(key)
	}
	return value
}

var notifierKeys = []model.ConfKey{model.NotifierChannel, model.NotifierParams}

func loadNotifierConfig(db *gorm.DB) (channel, params string, err error) {
	var rows []model.Conf
	if err := db.Where("k IN ?", notifierKeys).Find(&rows).Error; err != nil {
		return "", "", err
	}
	for _, row := range rows {
		switch row.K {
		case model.NotifierChannel:
			channel = row.V
		case model.NotifierParams:
			params = row.V
		}
	}
	return channel, params, nil
}

func (Conf) NotifierConfig(ctx *gin.Context) {
	ctx.Header("Cache-Control", "no-store")
	channel, params, err := loadNotifierConfig(model.Db)
	if err != nil {
		base.Error(ctx, err)
		return
	}
	data := gin.H{"notifier_channel": channel}
	if channel == notifier.ChannelTelegram {
		// 与 Telegram 初始化保持一致，兼容早期以数字保存的 Chat ID 和 Topic ID。
		info := gjson.Parse(params)
		for _, key := range []string{"bot_token", "chat_id", "topic_id"} {
			data[key] = info.Get(key).String()
		}
	}
	base.Ok(ctx, data)
}

func (Conf) Notifier(ctx *gin.Context) {
	var req notifierConf
	if err := ctx.ShouldBindJSON(&req); err != nil {
		base.BadRequest(ctx, err.Error())

		return
	}

	if err := model.Db.Transaction(func(tx *gorm.DB) error {
		channel, current, err := loadNotifierConfig(tx)
		if err != nil {
			return err
		}
		params := req.Params
		if req.Channel == channel && current != "" {
			var submitted map[string]string
			if err := json.Unmarshal(req.Params, &submitted); err != nil {
				return err
			}
			var stored map[string]json.RawMessage
			if err := json.Unmarshal([]byte(current), &stored); err == nil {
				if stored == nil {
					stored = make(map[string]json.RawMessage)
				}
				for key, value := range submitted {
					value = strings.TrimSpace(value)
					if req.Channel == notifier.ChannelTelegram && key == "topic_id" && value == "" {
						delete(stored, key)
					} else if value != "" && value != maskedConfValue {
						stored[key] = mustJSON(value)
					}
				}
				params = mustJSON(stored)
			}
		}
		if err := tx.Where("k IN ?", notifierKeys).Delete(&model.Conf{}).Error; err != nil {
			return err
		}
		return tx.Create(&[]model.Conf{
			{K: model.NotifierChannel, V: req.Channel},
			{K: model.NotifierParams, V: string(mustJSON(params))},
		}).Error
	}); err != nil {
		base.Error(ctx, err)
		return
	}
	if err := model.RefreshC(); err != nil {
		base.Error(ctx, err)
		return
	}

	base.Ok(ctx, "配置成功")
}

func mustJSON(value any) json.RawMessage {
	data, err := json.Marshal(value)
	if err != nil {
		return json.RawMessage("{}")
	}
	return json.RawMessage(data)
}

func (Conf) NotifierTest(ctx *gin.Context) {
	err := notifier.Test()
	if err != nil {
		base.Ok(ctx, "发送测试失败："+err.Error())

		return
	}

	base.Ok(ctx, "发送测试成功")
}

func (Conf) CheckoutList(ctx *gin.Context) {
	base.Ok(ctx, model.CheckoutList())
}

func (Conf) ApiAuthToken(ctx *gin.Context) {
	ctx.Header("Cache-Control", "no-store")
	var item model.Conf
	if err := model.Db.Where("k = ?", model.ApiAuthToken).Limit(1).Find(&item).Error; err != nil {
		base.Error(ctx, err)
		return
	}
	base.Ok(ctx, gin.H{"token": item.V, "pid": epay.Pid})
}

func (Conf) ResetApiAuthToken(ctx *gin.Context) {
	ctx.Header("Cache-Control", "no-store")
	tokenBytes := make([]byte, 32)
	if _, err := rand.Read(tokenBytes); err != nil {
		base.Error(ctx, err)
		return
	}
	token := strings.ToUpper(hex.EncodeToString(tokenBytes))
	clear(tokenBytes)

	if err := model.SetK(model.ApiAuthToken, token); err != nil {
		base.Error(ctx, err)
		return
	}

	base.Ok(ctx, gin.H{"token": token, "pid": epay.Pid})
}
