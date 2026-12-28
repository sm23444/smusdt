package notifier

import (
	"strings"
	"testing"
	"time"

	"smusdt/app/model"
	"smusdt/app/utils"
)

func TestTelegramWelcomeIdentifiesSmusdt(t *testing.T) {
	text := telegramWelcomeText()
	if !strings.Contains(text, "欢迎使用 smusdt，") || !strings.Contains(text, "开源地址：https://github.com/sm23444/smusdt\n") {
		t.Fatalf("unexpected Telegram welcome message: %s", text)
	}
}

func TestNotifyFailTextUsesClaimedAttemptNumber(t *testing.T) {
	previousLocal := time.Local
	time.Local = time.FixedZone("UTC+8", 8*60*60)
	t.Cleanup(func() { time.Local = previousLocal })

	confirmedAt := time.Date(2026, 7, 28, 12, 0, 0, 0, time.UTC)
	order := model.Order{
		OrderId:     "merchant-order-1",
		TradeType:   model.UsdtTrc20,
		Fiat:        model.CNY,
		Amount:      "1.25",
		Money:       "8.75",
		Rate:        "7",
		NotifyNum:   2,
		ConfirmedAt: &confirmedAt,
	}

	text, err := notifyFailText(order, "merchant unavailable")
	if err != nil {
		t.Fatalf("build notify failure text: %v", err)
	}
	wantConfirmed := "2026-07-28 20:00:00"
	wantNext := "2026-07-28 20:04:00"
	wrong := formatTelegramTime(utils.CalcNextNotifyTime(confirmedAt, order.NotifyNum+1))
	if !strings.Contains(text, wantConfirmed) || !strings.Contains(text, wantNext) {
		t.Fatalf("notification text does not contain local confirmation %q and next retry %q: %s", wantConfirmed, wantNext, text)
	}
	if strings.Contains(text, wrong) {
		t.Fatalf("notification text still uses incremented retry time %q", wrong)
	}
}

func TestFormatTelegramTimeUsesLocalTimezone(t *testing.T) {
	previousLocal := time.Local
	time.Local = time.FixedZone("UTC+8", 8*60*60)
	t.Cleanup(func() { time.Local = previousLocal })

	utc := time.Date(2026, 9, 24, 20, 0, 43, 0, time.UTC)
	if got, want := formatTelegramTime(utc), "2026-09-25 04:00:43"; got != want {
		t.Fatalf("Telegram time = %q, want %q", got, want)
	}
}

func TestOrderTransactionReplyMarkupOmitsExchangeButton(t *testing.T) {
	for _, tradeType := range []model.TradeType{model.UsdtOKX, model.UsdtBinance, model.UsdcOKX, model.UsdcBinance} {
		order := model.Order{TradeType: tradeType, RefHash: "exchange-transaction-id"}
		if markup := orderTransactionReplyMarkup(order, "details"); markup != nil {
			t.Fatalf("trade type %s unexpectedly produced reply markup: %+v", tradeType, markup)
		}
		if params := orderSendMessageParams("payment received", order, "details"); params.ReplyMarkup != nil {
			t.Fatalf("trade type %s unexpectedly set reply markup interface: %#v", tradeType, params.ReplyMarkup)
		}
	}
}

func TestOrderTransactionReplyMarkupUsesExplorerURL(t *testing.T) {
	order := model.Order{TradeType: model.UsdtPolygon, RefHash: "0xabc123", Status: model.OrderStatusSuccess}
	markup := orderTransactionReplyMarkup(order, "details")
	if markup == nil || len(markup.InlineKeyboard) != 1 || len(markup.InlineKeyboard[0]) != 1 {
		t.Fatalf("unexpected reply markup: %+v", markup)
	}
	button := markup.InlineKeyboard[0][0]
	if got, want := button.URL, "https://polygonscan.com/tx/0xabc123"; got != want {
		t.Fatalf("button URL = %q, want %q", got, want)
	}
	if button.CallbackData != "" {
		t.Fatalf("button callback data = %q, want empty", button.CallbackData)
	}
}
