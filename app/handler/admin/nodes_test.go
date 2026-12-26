package admin

import (
	ChainScanner "github.com/GMWalletApp/ChainScanner"
	"strings"
	"testing"
)

func TestNodeResponseRedactsPrivateURLs(t *testing.T) {
	for _, raw := range []string{"https://rpc.example/v2/private-key", "https://rpc.example?apikey=private-key", "https://private-key@rpc.example"} {
		n := ChainScanner.Node{NodeEndpoint: ChainScanner.NodeEndpoint{Network: "ethereum", URL: raw}, Origin: "custom"}
		if got := publicNode(n); strings.Contains(got.URL, "private-key") || n.URL != raw {
			t.Fatal("private URL disclosed or modified")
		}
	}
}
