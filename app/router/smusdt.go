package router

import (
	"github.com/gin-gonic/gin"
	"smusdt/app/handler/smusdt"
)

func smusdtInit(engine *gin.Engine) {
	smGrp := engine.Group("/pay")
	smHandler := new(smusdt.Smusdt)
	{
		smGrp.GET("/checkout/:trade_id", smHandler.Checkout)
	}

	orderGrp := engine.Group("/api/v1/order")
	{
		orderGrp.Use(smHandler.SignVerify)
		orderGrp.POST("/create-transaction", smHandler.CreateTransaction)
		orderGrp.POST("/cancel-transaction", smHandler.CancelTransaction)
		orderGrp.POST("/create-order", smHandler.CreateOrder)
	}

	payGrp := engine.Group("/api/v1/pay")
	{
		payGrp.POST("/info", smHandler.Info)
		payGrp.POST("/notify", smHandler.Notify)
		payGrp.POST("/methods", smHandler.GetMethods)
		payGrp.POST("/update-order", smHandler.UpdateOrder)
		payGrp.POST("/submit-tx-hash", smHandler.SubmitTxHash)
	}
}
