package task

import "github.com/tidwall/gjson"

func successfulTronActivity(data gjson.Result) bool {
	tx, receipt := data.Get("transaction"), data.Get("receipt")
	if !tx.IsObject() || !receipt.IsObject() || len(receipt.Map()) == 0 {
		return false
	}
	if result := receipt.Get("result"); result.Exists() && result.Str != "SUCCESS" && result.Str != "SUCESS" {
		return false
	}
	if result := receipt.Get("receipt.result"); result.Exists() && result.Str != "SUCCESS" {
		return false
	}
	for _, status := range tx.Get("ret").Array() {
		if status.Get("contractRet").Str != "SUCCESS" {
			return false
		}
	}
	return true
}
