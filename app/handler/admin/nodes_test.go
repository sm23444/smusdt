package admin

import (
	"net/http/httptest"
	"strings"
	"testing"

	ChainScanner "github.com/GMWalletApp/ChainScanner"
	"github.com/gin-gonic/gin"
)

func TestNodeProbeAndAddValidateSameFields(t *testing.T) {
	for _, tc := range []struct{ body, want string }{
		{`{"network":"binance","protocol":"ws","url":"https://example.org/test-key"}`, "不匹配"},
		{`{"network":"binance","protocol":"http","url":"https://example.org/…"}`, "完整节点地址"},
		{`{"network":"ton","protocol":"http","url":"https://example.org"}`, "不匹配"},
		{`{"network":"solana","protocol":"ws","url":"wss://example.org","api_key":"test-key"}`, "历史接口地址"},
		{`{"network":"solana","protocol":"ws","url":"wss://example.org","history_url":"https://example.org/…"}`, "历史接口地址"},
		{`{"network":"aptos","protocol":"graphql","url":"https://example.org","history_url":"wss://example.org"}`, "不匹配"},
		{`{"network":"binance","protocol":"http","url":"https://example.org","history_api_key":"test-key"}`, "不匹配"},
	} {
		for _, action := range []gin.HandlerFunc{Nodes{}.Probe, Nodes{}.Add} {
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Request = httptest.NewRequest("POST", "/", strings.NewReader(tc.body))
			action(c)
			body := w.Body.String()
			if !strings.Contains(body, `"code":400`) || !strings.Contains(body, tc.want) || strings.Contains(body, "test-key") {
				t.Fatalf("expected %s, got %s", tc.want, body)
			}
		}
	}
}

func TestNodeResponseRedactsPrivateURLs(t *testing.T) {
	for _, raw := range []string{"https://rpc.example/v2/private-key", "https://rpc.example?apikey=private-key", "https://private-key@rpc.example"} {
		n := ChainScanner.Node{NodeEndpoint: ChainScanner.NodeEndpoint{Network: "ethereum", URL: raw}, Origin: "custom"}
		if got := publicNode(n); strings.Contains(got.URL, "private-key") || n.URL != raw {
			t.Fatal("private URL disclosed or modified")
		}
	}
}
