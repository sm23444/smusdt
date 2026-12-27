package chains

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/GMWalletApp/ChainScanner/internal/testutil"
)

func TestProbeEndpointRejectsOtherNetworks(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1":
			fmt.Fprint(w, `{"chain_id":2,"ledger_version":"42"}`)
		case "/wallet/getblockbynum":
			fmt.Fprint(w, `{"blockID":"testnet"}`)
		case "/wallet/getnowblock":
			fmt.Fprint(w, `{"block_header":{"raw_data":{"number":42}}}`)
		case "/masterchainInfo":
			fmt.Fprint(w, `{"last":{"workchain":-1,"global_id":-3,"seqno":42}}`)
		default:
			t.Error("unexpected endpoint", r.URL.Path)
		}
	}))
	defer s.Close()
	for _, n := range []Network{
		{Name: "aptos", Protocol: "rest", URL: s.URL},
		{Name: "tron", Protocol: "http", URL: s.URL},
		{Name: "ton", Protocol: "toncenter-v3", URL: s.URL},
	} {
		if _, err := ProbeEndpoint(t.Context(), n); err == nil {
			t.Fatal("accepted wrong network", n.Name)
		}
	}
}

func TestProbeEndpointChecksTronHistory(t *testing.T) {
	rpc := testutil.RPCServer(t, func(r testutil.RPCRequest) (any, error) {
		switch r.Method {
		case "eth_chainId":
			return "0x2b6653dc", nil
		case "eth_blockNumber":
			return "0x2a", nil
		}
		return nil, fmt.Errorf("unexpected method %s", r.Method)
	})
	defer rpc.Close()
	history := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("TRON-PRO-API-KEY") != "history-key" {
			t.Error("missing history key")
		}
		genesis := tronMainnetGenesis
		if r.URL.Path != "/wallet/getblockbynum" {
			genesis = "other-chain"
		}
		fmt.Fprintf(w, `{"blockID":%q}`, genesis)
	}))
	defer history.Close()
	n := Network{Name: "tron", Protocol: "jsonrpc", URL: rpc.URL, HistoryURL: history.URL, APIKey: "primary-key", HistoryAPIKey: "history-key"}
	if height, err := ProbeEndpoint(t.Context(), n); err != nil || height != 42 {
		t.Fatal("paired probe", height, err)
	}
	n.HistoryURL += "/testnet"
	if _, err := ProbeEndpoint(t.Context(), n); err == nil {
		t.Fatal("accepted history from another network")
	}
}
