package admin

import (
	"errors"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"smusdt/app/handler/base"
	"smusdt/app/model"
	"smusdt/app/task/notify"
	"smusdt/app/utils"
)

type Order struct {
}

var errMarkOrderNotUpdated = errors.New("订单状态已变化")

type oListReq struct {
	base.ListRequest
	Name      string `json:"name"`
	Money     string `json:"money"`
	Amount    string `json:"amount"`
	OrderId   string `json:"order_id"`
	TradeId   string `json:"trade_id"`
	Status    *uint8 `json:"status"`
	Address   string `json:"address"`
	TradeType string `json:"trade_type"`
	StartAt   string `json:"start_at"`
	EndAt     string `json:"end_at"`
}

type paidReq struct {
	base.IDRequest
	RefHash string `json:"ref_hash"`
}

type createReq struct {
	Amount     float64    `json:"amount" binding:"required"`
	OrderID    string     `json:"order_id" binding:"required"`
	Name       string     `json:"name"`
	Fiat       model.Fiat `json:"fiat"`
	Currencies string     `json:"currencies"`
	Timeout    int64      `json:"timeout"`
}

func (Order) Create(ctx *gin.Context) {
	var req createReq
	if err := ctx.ShouldBindJSON(&req); err != nil {
		base.Response(ctx, 400, err.Error())

		return
	}

	host := utils.GetRequestHost(ctx.Request)
	if err := model.ValidateTradeTimeout(req.Timeout, 180); err != nil {
		base.Response(ctx, 400, gin.H{"status": "failed", "message": err.Error()})
		return
	}
	if req.Fiat == "" {
		req.Fiat = model.CNY
	}
	if err := model.ValidateFiat(req.Fiat); err != nil {
		base.Response(ctx, 400, gin.H{"status": "failed", "message": err.Error()})
		return
	}

	// 创建待付款订单
	order, err := model.BuildPendingOrder(model.OrderParams{
		Money:         decimal.NewFromFloat(req.Amount),
		ApiType:       model.OrderApiTypeAdmin, // 使用 Admin 类型
		OrderId:       req.OrderID,
		Name:          req.Name,
		Timeout:       req.Timeout,
		Fiat:          req.Fiat,
		CurrencyLimit: req.Currencies,
	})
	if err != nil {
		base.Response(ctx, 400, gin.H{
			"status":  "failed",
			"message": "创建订单失败：" + err.Error(),
		})
		return
	}

	url := model.CheckoutUrl(host, order.TradeId)

	// 后台创建的订单没有商户回调地址，只用于后台收款链接。
	order.NotifyUrl = ""
	order.ReturnUrl = url

	if err := updateOrderURLs(&order); err != nil {
		base.Response(ctx, 400, gin.H{
			"status":  "failed",
			"message": "更新订单地址失败：" + err.Error(),
		})
		return
	}

	// 返回响应数据
	base.Response(ctx, 200, gin.H{
		"status":      "success",
		"message":     "订单已创建",
		"payment_url": url,
	})
}

func updateOrderURLs(order *model.Order) error {
	return model.Db.Model(&model.Order{}).
		Where("id = ?", order.ID).
		Updates(map[string]any{
			"notify_url": order.NotifyUrl,
			"return_url": order.ReturnUrl,
		}).Error
}

func (Order) List(ctx *gin.Context) {
	var req oListReq
	if err := ctx.ShouldBindJSON(&req); err != nil {
		base.Response(ctx, 400, err.Error())

		return
	}

	type order struct {
		model.Order
		Wallet model.Wallet `gorm:"foreignKey:MatchAddr,TradeType;references:Address,TradeType" json:"wallet"`
	}

	var data []order
	var db = model.Db

	if req.Name != "" {
		db = db.Where("name LIKE ?", "%"+req.Name+"%")
	}
	if req.Money != "" {
		db = db.Where("money = ?", req.Money)
	}
	if req.Amount != "" {
		db = db.Where("amount = ?", req.Amount)
	}
	if req.OrderId != "" {
		db = db.Where("order_id like ?", "%"+req.OrderId+"%")
	}
	if req.TradeId != "" {
		db = db.Where("trade_id like ?", "%"+req.TradeId+"%")
	}
	if req.Status != nil {
		db = db.Where("status = ?", *req.Status)
	}
	if req.Address != "" {
		db = db.Where("address like ?", "%"+req.Address+"%")
	}
	if req.TradeType != "" {
		db = db.Where("trade_type = ?", req.TradeType)
	}
	if req.StartAt != "" {
		db = db.Where("created_at >= ?", req.StartAt)
	}
	if req.EndAt != "" {
		db = db.Where("created_at <= ?", req.EndAt)
	}

	var total int64

	db.Model(&model.Order{}).Count(&total)

	err := db.Preload("Wallet").Limit(req.Size).Offset((req.Page - 1) * req.Size).Order("id " + req.Sort).Find(&data).Error
	if err != nil {
		base.Response(ctx, 400, err.Error())

		return
	}

	base.Response(ctx, 200, data, total)
}

func (Order) Detail(ctx *gin.Context) {
	var req base.IDRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		base.BadRequest(ctx, err.Error())

		return
	}

	type detail struct {
		model.Order
		TxUrl string `gorm:"-" json:"tx_url"`
	}

	var o model.Order
	model.Db.Where("id = ?", req.ID).Find(&o)
	if o.ID == 0 {
		base.BadRequest(ctx, "订单不存在")

		return
	}

	base.Ok(ctx, detail{
		Order: o,
		TxUrl: orderTransactionURL(o),
	})
}

func orderTransactionURL(order model.Order) string {
	if order.Status != model.OrderStatusSuccess && order.Status != model.OrderStatusConfirming && order.Status != model.OrderStatusFailed {
		return ""
	}
	return order.GetTxUrl()
}

func (Order) Paid(ctx *gin.Context) {
	var req paidReq
	if err := ctx.ShouldBindJSON(&req); err != nil {
		base.BadRequest(ctx, err.Error())

		return
	}

	var order model.Order
	model.Db.Where("id = ?", req.ID).Find(&order)
	if order.ID == 0 {
		base.BadRequest(ctx, "订单不存在")

		return
	}

	confirmedAt := time.Now()
	updated, err := markOrderPaid(&order, req.RefHash, confirmedAt)
	if err != nil {
		if errors.Is(err, model.ErrPaymentTransactionAlreadyClaimed) {
			base.BadRequest(ctx, "交易哈希已被其他订单认领")
			return
		}
		if errors.Is(err, model.ErrPaymentTransactionInvalid) {
			base.BadRequest(ctx, "交易哈希无效")
			return
		}
		base.Error(ctx, err)

		return
	}
	if !updated {
		base.BadRequest(ctx, "订单状态已变化或不允许补单，请刷新后重试")

		return
	}

	if order.ApiType != model.OrderApiTypeAdmin {
		go notify.Handle(order)
	}

	base.Ok(ctx, "操作成功")
}

func markOrderPaid(order *model.Order, refHash string, confirmedAt time.Time) (bool, error) {
	refHash = strings.TrimSpace(refHash)
	if refHash == "" || refHash == order.TradeId {
		return false, model.ErrPaymentTransactionInvalid
	}
	if order.Status == model.OrderStatusSuccess || order.Status == model.OrderStatusCanceled {
		return false, nil
	}

	update := map[string]interface{}{
		"ref_hash":     refHash,
		"status":       model.OrderStatusSuccess,
		"confirmed_at": model.Datetime(confirmedAt),
	}
	if order.ApiType == model.OrderApiTypeAdmin {
		update["notify_state"] = model.OrderNotifyStateSucc
	}

	var updated bool
	err := model.Db.Transaction(func(tx *gorm.DB) error {
		trade, ok := model.GetTradeConfig(order.TradeType)
		if !ok {
			return model.ErrPaymentTransactionInvalid
		}
		if tx.Migrator().HasTable((&model.PaymentTransactionClaim{}).TableName()) {
			if err := model.ClaimPaymentTransactionTx(tx, order, string(trade.Network), refHash); err != nil {
				return err
			}
		}
		result := tx.Model(&model.Order{}).
			Where("id = ? AND status = ? AND ref_hash = ?", order.ID, order.Status, order.RefHash).
			Updates(update)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return errMarkOrderNotUpdated
		}
		updated = true
		return nil
	})
	if err != nil {
		if errors.Is(err, errMarkOrderNotUpdated) {
			return false, nil
		}
		return false, err
	}
	if !updated {
		return false, nil
	}

	order.RefHash = refHash
	order.Status = model.OrderStatusSuccess
	order.ConfirmedAt = &confirmedAt

	return true, nil
}

func (Order) ManualNotify(ctx *gin.Context) {
	var req base.IDRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		base.BadRequest(ctx, err.Error())

		return
	}

	var order model.Order
	model.Db.Where("id = ?", req.ID).Find(&order)
	if order.ID == 0 {
		base.BadRequest(ctx, "订单不存在")

		return
	}

	if order.Status != model.OrderStatusSuccess {
		base.BadRequest(ctx, "订单状态不是交易成功,无法手动回调")

		return
	}
	if order.ApiType == model.OrderApiTypeAdmin {
		base.BadRequest(ctx, "后台自建订单无需回调")

		return
	}

	if err := notify.HandleManual(order); err != nil {
		base.BadRequest(ctx, err.Error())

		return
	}

	base.Ok(ctx, "订单回调成功！")
}

func (Order) Cancel(ctx *gin.Context) {
	var req base.IDRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		base.BadRequest(ctx, err.Error())

		return
	}

	var order model.Order
	model.Db.Where("id = ?", req.ID).Find(&order)
	if order.ID == 0 {
		base.BadRequest(ctx, "订单不存在")

		return
	}

	if order.Status != model.OrderStatusWaiting {
		base.BadRequest(ctx, "仅允许取消未支付订单")

		return
	}

	if err := order.SetCanceled(); err != nil {
		base.Error(ctx, err)

		return
	}

	base.Ok(ctx, "订单取消成功")
}

func (Order) Del(ctx *gin.Context) {
	var req base.IDListRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		base.BadRequest(ctx, err.Error())

		return
	}

	err := model.Db.Delete(&model.Order{}, req.IDList).Error
	if err != nil {
		base.Error(ctx, err)

		return
	}

	base.Ok(ctx, "删除成功")
}
