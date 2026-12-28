package model

import (
	"testing"

	"github.com/shopspring/decimal"
)

func TestValidateFiat(t *testing.T) {
	for _, fiat := range []Fiat{CNY, USD} {
		if err := ValidateFiat(fiat); err != nil {
			t.Fatalf("ValidateFiat(%q) returned error: %v", fiat, err)
		}
	}

	if err := ValidateFiat(Fiat("EUR")); err == nil {
		t.Fatal("ValidateFiat(EUR) should reject unsupported fiat")
	}
}

func TestBuildPendingOrderRejectsUnsupportedFiat(t *testing.T) {
	newBuildPendingOrderTestDB(t)

	_, err := BuildPendingOrder(OrderParams{
		Money:   decimal.NewFromInt(10),
		ApiType: OrderApiTypeAdmin,
		OrderId: "unsupported-fiat-order",
		Fiat:    Fiat("EUR"),
		Timeout: 1200,
	})
	if err == nil {
		t.Fatal("BuildPendingOrder should reject unsupported fiat")
	}
}
