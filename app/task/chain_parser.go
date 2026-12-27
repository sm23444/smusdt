package task

import (
	"fmt"
	"math/big"
	"strings"
)

const evmTransferEvent = "0xddf252ad1be2c89b69c2b068fc378daa952ba7f163c4a11628f55a4df523b3ef"

func parseHexBigInt(value string) (*big.Int, error) {
	value = strings.TrimSpace(value)
	value = strings.TrimPrefix(strings.TrimPrefix(value, "0x"), "0X")
	if value == "" {
		return nil, fmt.Errorf("十六进制数量为空")
	}
	n, ok := new(big.Int).SetString(value, 16)
	if !ok || n.Sign() < 0 {
		return nil, fmt.Errorf("十六进制数量无效：%q", value)
	}
	return n, nil
}

func parseEVMQuantity(value string) (int64, error) {
	if len(value) < 3 || !strings.EqualFold(value[:2], "0x") {
		return 0, fmt.Errorf("EVM 数量无效：%q", value)
	}
	n, ok := new(big.Int).SetString(value[2:], 16)
	if !ok || n.Sign() < 0 || !n.IsInt64() {
		return 0, fmt.Errorf("EVM 数量无效：%q", value)
	}
	return n.Int64(), nil
}

func parseEVMTopicAddress(value string) (string, error) {
	if len(value) != 66 || !strings.EqualFold(value[:26], "0x000000000000000000000000") {
		return "", fmt.Errorf("EVM 地址主题无效：%q", value)
	}
	if _, ok := new(big.Int).SetString(value[2:], 16); !ok {
		return "", fmt.Errorf("EVM 地址主题无效：%q", value)
	}
	return "0x" + strings.ToLower(value[26:]), nil
}

func parseEVMAmount(value string) (*big.Int, error) {
	if len(value) != 66 || !strings.EqualFold(value[:2], "0x") {
		return nil, fmt.Errorf("EVM 金额无效：%q", value)
	}
	amount, ok := new(big.Int).SetString(value[2:], 16)
	if !ok || amount.Sign() < 0 {
		return nil, fmt.Errorf("EVM 金额无效：%q", value)
	}
	return amount, nil
}
