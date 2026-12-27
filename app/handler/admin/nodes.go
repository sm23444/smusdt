package admin

import (
	"net/url"
	"strings"

	ChainScanner "github.com/GMWalletApp/ChainScanner"
	"github.com/gin-gonic/gin"
	"smusdt/app/handler/base"
	"smusdt/app/model"
	"smusdt/app/task"
)

type Nodes struct{}

func (Nodes) List(c *gin.Context) {
	test := task.ChainScannerNodeTestProgress()
	nodes, err := task.ChainScannerAllNodes(c.Request.Context())
	if err != nil {
		base.Error(c, err)
		return
	}
	progress, err := task.ChainScannerProgress(c.Request.Context())
	if err != nil {
		base.Error(c, err)
		return
	}
	base.Ok(c, gin.H{
		"nodes": publicNodes(nodes), "progress": progress, "test": test,
		"protocols": task.ChainScannerNodeProtocols(),
	})
}

func (Nodes) Progress(c *gin.Context) {
	ctx := c.Request.Context()
	switch wait := c.Query("wait"); wait {
	case "idle", "next":
		if err := task.WaitChainScannerProgress(ctx, wait == "idle"); err != nil {
			if ctx.Err() == nil {
				base.Error(c, err)
			}
			return
		}
	case "":
	default:
		base.BadRequest(c, "无效的扫描进度请求")
		return
	}
	progress, err := task.ChainScannerProgress(ctx)
	if err != nil {
		base.Error(c, err)
		return
	}
	base.Ok(c, progress)
}

func (Nodes) Test(c *gin.Context) {
	var req struct {
		ID      int64         `json:"id" binding:"min=0"`
		Network model.Network `json:"network"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		base.BadRequest(c, "检测请求格式无效")
		return
	}
	if req.ID > 0 {
		node, err := task.ChainScannerTestNode(c.Request.Context(), req.ID)
		if err != nil {
			base.Error(c, err)
			return
		}
		base.Ok(c, publicNode(node))
		return
	}
	test, err := task.ChainScannerTestAll(c.Request.Context(), req.Network)
	if err != nil {
		base.Error(c, err)
		return
	}
	if test.Total == 0 {
		base.BadRequest(c, "没有已启用的节点可供检测")
		return
	}
	base.Ok(c, test)
}

type chainNodeAddReq struct {
	Network       model.Network `json:"network" binding:"required"`
	Protocol      string        `json:"protocol" binding:"required"`
	URL           string        `json:"url" binding:"required"`
	APIKey        string        `json:"api_key"`
	HistoryURL    string        `json:"history_url"`
	HistoryAPIKey string        `json:"history_api_key"`
	Enabled       *bool         `json:"enabled"`
	Weight        int           `json:"weight"`
	Purpose       string        `json:"purpose"`
	Fallback      bool          `json:"fallback"`
}

func (Nodes) Add(c *gin.Context) {
	configureNode(c, false)
}

func (Nodes) Probe(c *gin.Context) {
	configureNode(c, true)
}

func configureNode(c *gin.Context, probe bool) {
	var req chainNodeAddReq
	if err := c.ShouldBindJSON(&req); err != nil {
		base.BadRequest(c, "节点配置不完整")
		return
	}
	network, ok := task.ChainScannerNetworkName(req.Network)
	if !ok {
		base.BadRequest(c, "不支持的区块网络")
		return
	}
	if req.Weight == 0 {
		req.Weight = 1
	}
	if req.Purpose == "" {
		req.Purpose = "general"
	}
	options := ChainScanner.NodeOptions{
		NodeEndpoint: ChainScanner.NodeEndpoint{
			Network:  network,
			Protocol: strings.TrimSpace(req.Protocol),
			URL:      strings.TrimSpace(req.URL),
		},
		Enabled:       req.Enabled,
		Weight:        req.Weight,
		Purpose:       req.Purpose,
		APIKey:        strings.TrimSpace(req.APIKey),
		HistoryURL:    strings.TrimSpace(req.HistoryURL),
		HistoryAPIKey: strings.TrimSpace(req.HistoryAPIKey),
	}
	if options.Protocol == "" || options.URL == "" || strings.HasSuffix(options.URL, "…") {
		base.BadRequest(c, "请选择协议并填写完整节点地址")
		return
	}
	if ChainScanner.NeedsHistory(network, options.Protocol) && (options.HistoryURL == "" || strings.HasSuffix(options.HistoryURL, "…")) {
		base.BadRequest(c, "此协议需要完整的 HTTP 或 HTTPS 历史接口地址")
		return
	}
	if _, err := options.ValidatedEndpoint(); err != nil {
		base.BadRequest(c, "节点地址或历史接口与所选网络、协议不匹配")
		return
	}
	if probe {
		result, err := task.ChainScannerProbeNode(c.Request.Context(), options, req.Fallback)
		if err != nil {
			base.BadRequest(c, err.Error())
			return
		}
		base.Ok(c, result)
		return
	}
	node, err := task.ChainScannerAddNode(c.Request.Context(), options, req.Fallback)
	if err != nil {
		base.BadRequest(c, "节点地址或协议无效，或节点已存在")
		return
	}
	base.Ok(c, publicNode(node))
}

type chainNodePatchReq struct {
	ID            int64   `json:"id" binding:"required,gt=0"`
	URL           *string `json:"url"`
	APIKey        *string `json:"api_key"`
	ClearAPIKey   bool    `json:"clear_api_key"`
	HistoryURL    *string `json:"history_url"`
	HistoryAPIKey *string `json:"history_api_key"`
	Enabled       *bool   `json:"enabled"`
	Purpose       *string `json:"purpose"`
	Role          *string `json:"role"`
	Weight        *int    `json:"weight"`
}

func (Nodes) Patch(c *gin.Context) {
	var req chainNodePatchReq
	if err := c.ShouldBindJSON(&req); err != nil {
		base.BadRequest(c, "节点修改请求无效")
		return
	}
	patch := make(map[string]any)
	if req.URL != nil {
		if strings.HasSuffix(strings.TrimSpace(*req.URL), "…") {
			base.BadRequest(c, "请输入完整节点地址")
			return
		}
		patch["url"] = strings.TrimSpace(*req.URL)
	}
	if req.APIKey != nil {
		patch["api_key"] = strings.TrimSpace(*req.APIKey)
	}
	if req.ClearAPIKey {
		patch["api_key"] = ""
	}
	if req.HistoryURL != nil {
		patch["history_url"] = strings.TrimSpace(*req.HistoryURL)
	}
	if req.HistoryAPIKey != nil {
		patch["history_api_key"] = strings.TrimSpace(*req.HistoryAPIKey)
	}
	if req.Enabled != nil {
		patch["enabled"] = *req.Enabled
	}
	if req.Purpose != nil {
		patch["purpose"] = *req.Purpose
	}
	if req.Role != nil {
		patch["role"] = *req.Role
	}
	if req.Weight != nil {
		patch["weight"] = *req.Weight
	}
	if len(patch) == 0 {
		base.BadRequest(c, "没有可保存的节点修改")
		return
	}
	if _, err := task.ChainScannerPatchNode(c.Request.Context(), req.ID, patch); err != nil {
		base.BadRequest(c, "节点修改失败，请检查地址、协议及检测状态")
		return
	}
	base.Ok(c, "节点已更新")
}

func (Nodes) Delete(c *gin.Context) {
	var req struct {
		ID int64 `json:"id" binding:"required,gt=0"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		base.BadRequest(c, "请选择要删除的节点")
		return
	}
	if err := task.ChainScannerDeleteNode(c.Request.Context(), req.ID); err != nil {
		base.Error(c, err)
		return
	}
	base.Ok(c, "节点已删除")
}

// Custom paths and queries can contain provider credentials. Keep the actual
// URL in the registry and accept an omitted address when editing other fields.
func publicNode(n ChainScanner.Node) ChainScanner.Node {
	if n.Origin == "builtin" {
		return n
	}
	u, err := url.Parse(n.URL)
	if err != nil || u.Host == "" {
		n.URL = "…"
		return n
	}
	if u.RawQuery != "" || u.User != nil || strings.Trim(u.Path, "/") != "" {
		n.URL = u.Scheme + "://" + u.Host + "/…"
	}
	return n
}
func publicNodes(nodes []ChainScanner.Node) []ChainScanner.Node {
	for i, n := range nodes {
		nodes[i] = publicNode(n)
	}
	return nodes
}
