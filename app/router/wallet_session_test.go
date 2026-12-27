package router

import (
	"encoding/json"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/v03413/go-cache"
	"smusdt/app/conf"
	"smusdt/app/log"
	"smusdt/app/model"
)

func TestWalletSaveAfterAnotherServiceSetsSessionCookie(t *testing.T) {
	token := initializeRouterTestModel(t)
	if err := log.Init(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(log.Close)
	entrance, err := model.CompleteInstall(token, "owner", "test-password-only")
	if err != nil {
		t.Fatal(err)
	}
	handler := Handler()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	const root = "http://192.0.2.1:44407"
	entry := httptest.NewRequest(http.MethodGet, root+entrance, nil)
	out := httptest.NewRecorder()
	handler.ServeHTTP(out, entry)
	if out.Code != http.StatusFound {
		t.Fatalf("enter: HTTP %d", out.Code)
	}
	jar.SetCookies(entry.URL, out.Result().Cookies())

	post := func(path, body, auth string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, root+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", auth)
		for _, cookie := range jar.Cookies(req.URL) {
			req.AddCookie(cookie)
		}
		resp := httptest.NewRecorder()
		handler.ServeHTTP(resp, req)
		jar.SetCookies(req.URL, resp.Result().Cookies())
		return resp
	}
	login := post("/api/auth/login", `{"username":"owner","password":"test-password-only"}`, "")
	t.Cleanup(func() { cache.Delete(conf.AdminTokenK) })
	var result struct{ Data struct{ Token string } }
	if err := json.Unmarshal(login.Body.Bytes(), &result); err != nil || result.Data.Token == "" {
		t.Fatalf("login: HTTP %d, %v", login.Code, err)
	}
	auth := result.Data.Token
	const list = `{"page":1,"size":10,"sort":"desc"}`
	if before := post("/api/wallet/groups", list, auth); before.Code != http.StatusOK {
		t.Fatalf("wallet list before save: HTTP %d", before.Code)
	}

	// 同一主机上另一个端口的应用写入自己的通用会话 Cookie。
	other := &url.URL{Scheme: "http", Host: "192.0.2.1:8080", Path: "/"}
	jar.SetCookies(other, []*http.Cookie{{Name: "session", Value: "other-app", Path: "/"}})
	const address = "0xabcdef1234567890123456789012345678901234"
	const payload = `{"address":"` + address + `","trade_types":["usdt.erc20"]}`
	const path = "/api/wallet/save_group"
	if unauthorized := post(path, payload, ""); unauthorized.Code != http.StatusForbidden {
		t.Fatal("wallet save must require the login token")
	}
	save := post(path, payload, auth)
	if save.Code != http.StatusOK || !strings.Contains(save.Body.String(), `"code":200`) {
		t.Fatalf("save wallet: HTTP %d, %s", save.Code, save.Body.String())
	}
	if after := post("/api/wallet/groups", list, auth); after.Code != http.StatusOK || !strings.Contains(after.Body.String(), address) {
		t.Fatalf("saved wallet missing after refresh: HTTP %d", after.Code)
	}

	noSession := httptest.NewRequest(http.MethodPost, root+path, strings.NewReader(payload))
	noSession.Header.Set("Authorization", auth)
	denied := httptest.NewRecorder()
	handler.ServeHTTP(denied, noSession)
	if denied.Code != http.StatusForbidden {
		t.Fatal("wallet save must still require the secure entrance")
	}
}
