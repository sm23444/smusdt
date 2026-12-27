package notifier

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
	"github.com/spf13/cast"
	"github.com/tidwall/gjson"
	"smusdt/app"
	"smusdt/app/conf"
	"smusdt/app/log"
	"smusdt/app/model"
	"smusdt/app/utils"
)

type Telegram struct {
	api     *bot.Bot
	token   string
	chatID  int64
	topicID int
}

func (t *Telegram) Initialize(params string) error {
	info := gjson.Parse(params)

	t.token = info.Get("bot_token").String()
	t.chatID = info.Get("chat_id").Int()
	t.topicID = cast.ToInt(info.Get("topic_id").Int())

	b, err := bot.New(t.token)
	if err != nil {
		return err
	}

	t.api = b

	return nil
}

func (t *Telegram) Success(o model.Order) {
	if o.Status != model.OrderStatusSuccess {
		return
	}

	tradeType := string(o.TradeType)
	tokenType, err := model.GetCrypto(o.TradeType)
	if err != nil {
		t.sendMessage(&bot.SendMessageParams{Text: "❌交易类型不支持：" + tradeType})

		return
	}

	token := string(tokenType)

	text := `
\#收款成功 \#订单交易 \#` + token + `
\-\-\-
` + "```" + `
🚦商户订单：%v
💰请求金额：%v ` + string(o.Fiat) + `(%v)
💲支付数额：%v ` + tradeType + `
💎交易哈希：%s
✅收款地址：%s
⏱️创建时间：%s
️🎯️支付时间：%s
` + "```" + `
`
	text = fmt.Sprintf(text,
		o.OrderId,
		o.Money,
		o.Rate,
		o.Amount,
		utils.MaskHash(o.RefHash),
		utils.MaskAddress(o.Address),
		formatTelegramTime(o.CreatedAt.Time()),
		formatTelegramTime(o.UpdatedAt.Time()),
	)

	t.sendMessage(orderSendMessageParams(text, o, "📝查看交易明细"))
}

func (t *Telegram) NotifyFail(o model.Order, reason string) {
	tradeType := string(o.TradeType)
	text, err := notifyFailText(o, reason)
	if err != nil {
		t.sendMessage(&bot.SendMessageParams{Text: "❌交易类型不支持：" + tradeType})

		return
	}

	t.sendMessage(orderSendMessageParams(text, o, "📝查看收款详情"))
}

func orderSendMessageParams(text string, o model.Order, label string) *bot.SendMessageParams {
	params := &bot.SendMessageParams{
		Text:      text,
		ParseMode: models.ParseModeMarkdown,
	}
	if markup := orderTransactionReplyMarkup(o, label); markup != nil {
		params.ReplyMarkup = markup
	}

	return params
}

func formatTelegramTime(at time.Time) string {
	return at.In(time.Local).Format(time.DateTime)
}

func orderTransactionReplyMarkup(o model.Order, label string) *models.InlineKeyboardMarkup {
	url := o.GetTxUrl()
	if url == "" {
		return nil
	}

	return &models.InlineKeyboardMarkup{
		InlineKeyboard: [][]models.InlineKeyboardButton{
			{{Text: label, URL: url}},
		},
	}
}

func notifyFailText(o model.Order, reason string) (string, error) {
	tradeType := string(o.TradeType)
	tokenT, err := model.GetCrypto(o.TradeType)
	if err != nil {
		return "", err
	}

	token := string(tokenT)

	text := fmt.Sprintf(`
\#回调失败 \#订单交易 \#`+token+`
\-\-\-
`+"```"+`
🚦商户订单：%v
💲支付数额：%v
💰请求金额：%v `+string(o.Fiat)+`(%v)
💍交易类别：%s
⚖️️确认时间：%s
⏰下次回调：%s
🗒️失败原因：%s
`+"```"+`
`,
		utils.Ec(o.OrderId),
		o.Amount,
		o.Money, o.Rate,
		strings.ToUpper(tradeType),
		formatTelegramTime(*o.ConfirmedAt),
		formatTelegramTime(utils.CalcNextNotifyTime(*o.ConfirmedAt, o.NotifyNum)),
		reason,
	)

	return text, nil
}

func telegramWelcomeText() string {
	return `
👋 欢迎使用 smusdt，` + conf.Desc + `，如果您看到此消息，说明系统已启动成功！

📌当前版本：v` + app.Version + `
🎉开源地址：` + conf.Github + `
---
`
}

func (t *Telegram) Welcome() {
	t.sendMessage(&bot.SendMessageParams{Text: telegramWelcomeText()})
}

func (t *Telegram) Test() error {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second*10)
	defer cancel()
	_, err := t.api.SendMessage(ctx, &bot.SendMessageParams{
		ChatID:          t.chatID,
		MessageThreadID: t.topicID,
		Text:            "✅ 这是一条测试消息，Telegram 通知配置成功！\n当前系统时间：" + time.Now().Format("2006-01-02 15:04:05"),
	})

	return err
}

func (t *Telegram) sendMessage(p *bot.SendMessageParams) {
	p.ChatID = t.chatID
	p.MessageThreadID = t.topicID

	ctx, cancel := context.WithTimeout(context.Background(), time.Second*10)
	defer cancel()

	_, err := t.api.SendMessage(ctx, p)
	if err != nil {
		log.Warn("Bot Send Message Error:", err.Error())
	}
}
