package admin

import (
	"fmt"
	"regexp"

	"github.com/gin-gonic/gin"
	"smusdt/app/handler/base"
	"smusdt/app/model"
)

type Rate struct {
}

type rateListReq struct {
	base.ListRequest
	Fiat              string   `json:"fiat"`
	Crypto            string   `json:"crypto"`
	Datetime          []string `json:"datetime"`
	CollapseUnchanged bool     `json:"collapse_unchanged"`
}

type rateSetSyntaxReq struct {
	Fiat   string `json:"fiat"`
	Crypto string `json:"crypto"`
	Syntax string `json:"syntax"`
}

func (Rate) List(ctx *gin.Context) {
	var req rateListReq
	if err := ctx.ShouldBind(&req); err != nil {
		base.Response(ctx, 400, err.Error())

		return
	}

	data := make([]model.Rate, 0)
	db := model.Db.Model(&model.Rate{})
	fiats := make([]model.Fiat, 0, len(model.GetSupportFiat()))
	for fiat := range model.GetSupportFiat() {
		fiats = append(fiats, fiat)
	}
	db = db.Where("fiat IN ?", fiats)
	if req.Fiat != "" {
		db = db.Where("fiat = ?", req.Fiat)
	}
	if req.Crypto != "" {
		db = db.Where("crypto = ?", req.Crypto)
	}
	if len(req.Datetime) == 2 {
		db = db.Where("created_at BETWEEN ? AND ?", req.Datetime[0], req.Datetime[1])
	}

	if req.CollapseUnchanged {
		// Keep the newest sample in each unchanged run within the requested range.
		const nextSample = " OVER (PARTITION BY fiat, crypto ORDER BY id)"
		samples := db.Select("sm_rate.*, " +
			"LEAD(id)" + nextSample + " AS next_id, " +
			"LEAD(rate)" + nextSample + " AS next_rate, " +
			"LEAD(raw_rate)" + nextSample + " AS next_raw_rate, " +
			"LEAD(syntax)" + nextSample + " AS next_syntax")
		db = model.Db.Table("(?) AS samples", samples).
			Where("next_id IS NULL OR rate <> next_rate OR raw_rate <> next_raw_rate OR syntax <> next_syntax")
	}

	var total int64

	if err := db.Count(&total).Error; err != nil {
		base.Response(ctx, 400, err.Error())
		return
	}

	err := db.Limit(req.Size).Offset((req.Page - 1) * req.Size).Order("id " + req.Sort).Find(&data).Error
	if err != nil {
		base.Response(ctx, 400, err.Error())

		return
	}

	base.Response(ctx, 200, data, total)
}

func (Rate) Syntax(ctx *gin.Context) {
	type Syntax struct {
		Key    string `json:"key"`
		Fiat   string `json:"fiat"`
		Crypto string `json:"crypto"`
		Syntax string `json:"syntax"`
	}

	var data = make([]Syntax, 0)

	for fiat := range model.GetSupportFiat() {
		for token := range model.GetSupportCrypto() {
			var k = fmt.Sprintf("rate_float_%s_%s", token, fiat)
			data = append(data, Syntax{
				Key:    k,
				Fiat:   string(fiat),
				Crypto: string(token),
				Syntax: model.GetK(model.ConfKey(k)),
			})
		}
	}

	base.Ok(ctx, data)
}

func (Rate) SetSyntax(ctx *gin.Context) {
	var req rateSetSyntaxReq
	if err := ctx.ShouldBindJSON(&req); err != nil {
		base.BadRequest(ctx, err.Error())

		return
	}
	if _, ok := model.GetSupportFiat()[model.Fiat(req.Fiat)]; !ok {
		base.BadRequest(ctx, "不支持的法币类型："+req.Fiat)
		return
	}
	if _, ok := model.GetSupportCrypto()[model.Crypto(req.Crypto)]; !ok {
		base.BadRequest(ctx, "不支持的加密货币类型："+req.Crypto)
		return
	}
	if req.Syntax != "" {
		valid, err := regexp.MatchString(`^(?:\d+(?:\.\d+)?|[~+-]\d+(?:\.\d+)?)$`, req.Syntax)
		if err != nil || !valid {
			base.BadRequest(ctx, fmt.Sprintf("汇率语法无效：%s", req.Syntax))
			return
		}
	}

	if err := model.SetK(model.ConfKey("rate_float_"+req.Crypto+"_"+req.Fiat), req.Syntax); err != nil {
		base.Error(ctx, err)
		return
	}

	base.Ok(ctx, "设置成功")
}

func (Rate) Sync(ctx *gin.Context) {
	err := model.CoingeckoRate()
	if err != nil {
		base.BadRequest(ctx, "同步异常: "+err.Error())

		return
	}

	base.Ok(ctx, "同步完成。")
}
