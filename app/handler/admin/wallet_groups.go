package admin

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	ChainScanner "github.com/GMWalletApp/ChainScanner"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"smusdt/app/conf"
	"smusdt/app/handler/base"
	"smusdt/app/model"
	"smusdt/app/task"
)

type walletMethod struct {
	Network model.Network `json:"network"`
	Crypto  model.Crypto  `json:"crypto"`
	Family  string        `json:"family"`
}

func walletMethods() map[string]walletMethod {
	methods := make(map[string]walletMethod)
	for trade, c := range model.GetAllTradeConfig() {
		if c.ExchangeProvider != "" {
			continue
		}
		network, ok := task.ChainScannerNetworkName(c.Network)
		if !ok {
			continue
		}
		family := string(c.Network)
		if ChainScanner.IsEVM(network) {
			family = "evm"
		}
		methods[trade] = walletMethod{c.Network, c.Crypto, family}
	}
	return methods
}

// Group the owner's address, not a TON Jetton wallet. Only hex addresses
// are case-insensitive. Legacy Aptos addresses may lack the 0x prefix.
const walletKeySQL = `CASE
    WHEN length(address) = 64 THEN '0x' || lower(address)
    WHEN lower(substr(address, 1, 2)) = '0x' THEN lower(address)
    ELSE address END`

func chainWallets(db *gorm.DB, methods map[string]walletMethod) *gorm.DB {
	trades := make([]string, 0, len(methods))
	for trade := range methods {
		trades = append(trades, trade)
	}
	return db.Model(&model.Wallet{}).Where("trade_type IN ?", trades)
}

type walletTarget struct {
	Key      string `json:"key" binding:"required,max=128"`
	Revision string `json:"revision" binding:"required,len=64"`
}

type walletGroup struct {
	walletTarget
	Items []model.Wallet `json:"items"`
}

func walletRevision(items []model.Wallet) string {
	data, _ := json.Marshal(items)
	return fmt.Sprintf("%x", sha256.Sum256(data))
}

func (Wallet) Groups(ctx *gin.Context) {
	var req struct {
		base.ListRequest
		Name    string        `json:"name"`
		Address string        `json:"address"`
		Network model.Network `json:"network"`
		Crypto  model.Crypto  `json:"crypto"`
	}
	if err := ctx.ShouldBindJSON(&req); err != nil || req.Size > 100 {
		base.BadRequest(ctx, "钱包查询参数无效")
		return
	}
	methods := walletMethods()
	matching := make(map[string]walletMethod)
	for t, method := range methods {
		if (req.Network == "" || method.Network == req.Network) && (req.Crypto == "" || method.Crypto == req.Crypto) {
			matching[t] = method
		}
	}
	db := model.Db.WithContext(ctx.Request.Context())
	query := chainWallets(db, matching)
	if name := strings.TrimSpace(req.Name); name != "" {
		query = query.Where("name LIKE ?", "%"+name+"%")
	}
	if address := strings.TrimSpace(req.Address); address != "" {
		query = query.Where("lower(address) LIKE ?", "%"+strings.ToLower(address)+"%")
	}
	// Page matching addresses first. Editing a filtered result still needs
	// all of its methods, including the ones hidden by the filter.
	keys := query.Select(walletKeySQL + " AS wallet_key, MAX(id) AS last_id").Group("wallet_key")
	var total int64
	if err := db.Table("(?) AS matches", keys).Count(&total).Error; err != nil {
		base.Error(ctx, err)
		return
	}
	page := keys.Order("last_id " + req.Sort).Limit(req.Size).Offset((req.Page - 1) * req.Size)
	var rows []struct {
		model.Wallet
		WalletKey string
	}
	err := chainWallets(db, methods).Select("sm_wallet.*, page.wallet_key").
		Joins("JOIN (?) AS page ON page.wallet_key = "+walletKeySQL, page).
		Order("page.last_id " + req.Sort + ", sm_wallet.id ASC").Find(&rows).Error
	if err != nil {
		base.Error(ctx, err)
		return
	}
	groups := make([]walletGroup, 0, req.Size)
	for _, row := range rows {
		if len(groups) == 0 || groups[len(groups)-1].Key != row.WalletKey {
			groups = append(groups, walletGroup{walletTarget: walletTarget{Key: row.WalletKey}})
		}
		group := &groups[len(groups)-1]
		group.Items = append(group.Items, row.Wallet)
	}
	for i := range groups {
		groups[i].Revision = walletRevision(groups[i].Items)
	}
	base.Ok(ctx, gin.H{"groups": groups, "methods": methods}, total)
}

type walletSave struct {
	Target  *walletTarget `json:"target"`
	Address string        `json:"address" binding:"required,max=128"`
	Name    *string       `json:"name" binding:"omitempty,max=32"`
	Remark  *string       `json:"remark" binding:"omitempty,max=255"`
	Trades  []string      `json:"trade_types" binding:"required,max=32"`
}

var (
	errWalletStale  = errors.New("钱包已发生变化，请刷新后重试")
	errWalletExists = errors.New("该地址已存在，请编辑已有钱包添加网络和币种")
)

func walletResult(ctx *gin.Context, err error) {
	switch {
	case err == nil:
		base.Ok(ctx, "success")
	case errors.Is(err, errWalletStale), errors.Is(err, errWalletExists):
		base.BadRequest(ctx, err.Error())
	default:
		base.Error(ctx, err)
	}
}

func (target walletTarget) load(db *gorm.DB, methods map[string]walletMethod) ([]model.Wallet, error) {
	var items []model.Wallet
	if err := chainWallets(db, methods).Where(walletKeySQL+" = ?", target.Key).Order("id ASC").Find(&items).Error; err != nil {
		return nil, err
	}
	if len(items) == 0 || walletRevision(items) != target.Revision {
		return nil, errWalletStale
	}
	return items, nil
}

func (Wallet) DeleteGroup(ctx *gin.Context) {
	var target walletTarget
	if err := ctx.ShouldBindJSON(&target); err != nil {
		base.BadRequest(ctx, "请指定要删除的钱包")
		return
	}
	walletResult(ctx, model.Db.WithContext(ctx.Request.Context()).Transaction(func(tx *gorm.DB) error {
		items, err := target.load(tx.Clauses(clause.Locking{Strength: "UPDATE"}), walletMethods())
		if err != nil {
			return err
		}
		return tx.Delete(&items).Error
	}))
}

func (Wallet) SaveGroup(ctx *gin.Context) {
	var req walletSave
	if err := ctx.ShouldBindJSON(&req); err != nil || (req.Target == nil && len(req.Trades) == 0) {
		base.BadRequest(ctx, "请填写有效的钱包地址并选择收款币种")
		return
	}
	db := model.Db.WithContext(ctx.Request.Context())
	methods := walletMethods()
	var current []model.Wallet
	if req.Target != nil {
		var err error
		current, err = req.Target.load(db, methods)
		if err != nil {
			walletResult(ctx, err)
			return
		}
	}
	// TON may need a node lookup. Validate before taking any write locks.
	items, key, err := req.prepare(current, methods)
	if err != nil {
		base.BadRequest(ctx, err.Error())
		return
	}
	walletResult(ctx, db.Transaction(func(tx *gorm.DB) error {
		if req.Target != nil {
			if _, err := req.Target.load(tx.Clauses(clause.Locking{Strength: "UPDATE"}), methods); err != nil {
				return err
			}
		}
		if req.Target == nil || req.Target.Key != key {
			var count int64
			if err := chainWallets(tx, methods).Where(walletKeySQL+" = ?", key).Count(&count).Error; err != nil {
				return err
			}
			if count != 0 {
				return errWalletExists
			}
		}
		for i := range items {
			w := &items[i]
			if w.ID == 0 {
				result := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(w)
				if result.Error != nil {
					return result.Error
				}
				if result.RowsAffected != 1 {
					return errWalletExists
				}
			} else if *w != current[i] {
				result := tx.Model(w).Select("address", "match_addr", "name", "remark", "status").Updates(w)
				if result.Error != nil {
					return result.Error
				}
				if result.RowsAffected != 1 {
					return errWalletStale
				}
			}
		}
		return nil
	}))
}

func (req walletSave) prepare(current []model.Wallet, methods map[string]walletMethod) ([]model.Wallet, string, error) {
	address := strings.TrimSpace(req.Address)
	enabled := make(map[string]bool)
	for _, t := range req.Trades {
		if _, ok := methods[t]; !ok || enabled[t] {
			return nil, "", errors.New("收款方式重复或不受支持")
		}
		enabled[t] = true
	}
	items := append([]model.Wallet(nil), current...)
	existing := make(map[string]bool)
	for _, w := range current {
		existing[w.TradeType] = true
	}
	for _, t := range req.Trades {
		if !existing[t] {
			items = append(items, model.Wallet{TradeType: t})
		}
	}

	var key, family string
	for i := range items {
		w := &items[i]
		method := methods[w.TradeType]
		if family != "" && family != method.Family {
			return nil, "", errors.New("所选网络与钱包地址类型不一致")
		}
		family = method.Family
		if method.Network == conf.Aptos && len(address) == 64 {
			address = "0x" + address
		}
		if family == "evm" || method.Network == conf.Aptos {
			key = strings.ToLower(address)
		} else {
			key = address
		}
		if w.Address != address || w.MatchAddr == "" || method.Network == conf.Aptos && w.MatchAddr != key {
			w.Address = address
			if err := w.Validate(); err != nil {
				return nil, "", fmt.Errorf("%s · %s：%w", method.Network, method.Crypto, err)
			}
		}
		network, _ := task.ChainScannerNetworkName(method.Network)
		if _, err := ChainScanner.Canonical(network, w.MatchAddr); err != nil && enabled[w.TradeType] {
			return nil, "", fmt.Errorf("%s 收款地址未通过节点地址校验", method.Network)
		}
		if req.Name != nil {
			w.Name = strings.TrimSpace(*req.Name)
		}
		if req.Remark != nil {
			w.Remark = *req.Remark
		}
		w.Status = model.WaStatusDisable
		if enabled[w.TradeType] {
			w.Status = model.WaStatusEnable
		}
	}
	return items, key, nil
}
