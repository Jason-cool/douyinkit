package douyinkit

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-rod/rod/lib/proto"
)

func TestImportCreatorSessionValidatesAndOwnsData(t *testing.T) {
	client := &Client{}
	for _, data := range [][]byte{[]byte(`not-json`), []byte(`{"cookies":[]}`), []byte(`{"cookies":[null]}`)} {
		if err := client.ImportSession(context.Background(), data); err == nil {
			t.Fatal("接受了无效会话")
		}
	}
	data := []byte(`{"cookies":[{"name":"sessionid","value":"fixture-session-value","domain":".douyin.com","path":"/","expires":-1,"httpOnly":true,"secure":true,"sameSite":"Lax"}],"origins":[]}`)
	if err := client.ImportSession(context.Background(), data); err != nil {
		t.Fatal(err)
	}
	for index := range data {
		data[index] = 'x'
	}
	if client.pendingSession.Cookies[0].Value != "fixture-session-value" || client.pendingSession.Cookies[0].Expires != 0 || !client.pendingSession.Cookies[0].HTTPOnly {
		t.Fatal("会话属性或数据所有权不正确")
	}
	if err := client.ImportSession(context.Background(), []byte(`[{"name":"sessionid","value":"legacy-session-value","domain":".douyin.com","path":"/"}]`)); err != nil {
		t.Fatal("不能读取旧版 Cookie 数组", err)
	}
}

// 只访问本地测试页，验证首个请求前导入会话，且前台身份验证不会自动发短信或生成二维码。
func TestBrowserCreatorSessionRestoresWithoutFrontendScan(t *testing.T) {
	if os.Getenv("DOUYINKIT_BROWSER_TEST") != "1" {
		t.Skip("按需启用本地浏览器测试")
	}
	var importedBeforeRequest atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if cookie, err := request.Cookie("initial"); err == nil && cookie.Value == "before-navigation" {
			importedBeforeRequest.Store(true)
		}
		if request.URL.Path == "/challenge" {
			_, _ = w.Write([]byte(`<div class="conversationConversationItemwrapper" style="width:220px;height:80px">客户</div><section><h2>身份验证</h2><p>为保障账号安全，请先完成身份验证，以确保为本人操作</p><button onclick="document.documentElement.dataset.sent='yes'">接收短信验证码</button><button>发送短信验证</button></section>`))
			return
		}
		_, _ = w.Write([]byte(`<main class="conversationList" style="width:220px;height:80px">暂无会话</main><script>document.documentElement.dataset.initialStorage=localStorage.getItem('fixture');document.documentElement.dataset.marker='original'</script>`))
	}))
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	base := t.TempDir()
	if err := os.MkdirAll(filepath.Join(base, "logs"), 0o700); err != nil {
		t.Fatal(err)
	}
	client := &Client{base: base, lg: &Logger{}, cfg: DefaultConfig(), opt: Options{AutoReceiveSMS: true}}
	state := SessionState{Cookies: []*proto.NetworkCookieParam{{Name: "initial", Value: "before-navigation", Domain: "127.0.0.1", Path: "/", HTTPOnly: true}, {Name: "sessionid", Value: "fixture-session-value", Domain: ".douyin.com", Path: "/"}}, Origins: []SessionOrigin{{Origin: server.URL, LocalStorage: []SessionStorageItem{{Name: "fixture", Value: "restored"}}}}}
	data, _ := json.Marshal(state)
	if err := client.ImportSession(ctx, data); err != nil {
		t.Fatal(err)
	}
	browser, page, cleanup, err := openPageAtURLWithSession(ctx, "auto", base, true, server.URL+"/chat", client.pendingSession, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	client.browser, client.page, client.closeFn = browser, page, cleanup
	if err := page.Context(ctx).WaitLoad(); err != nil {
		t.Fatal(err)
	}
	value, err := page.Context(ctx).Eval(`() => document.documentElement.dataset.initialStorage`)
	if err != nil || value.Value.Str() != "restored" || !importedBeforeRequest.Load() {
		t.Fatal("首次导航前未恢复 Cookie 或存储", err)
	}
	if err := client.VerifySession(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := page.Context(ctx).Eval(`() => localStorage.setItem('fixture','frontend-refreshed')`); err != nil {
		t.Fatal(err)
	}
	if err := page.Context(ctx).Navigate(server.URL + "/chat"); err != nil {
		t.Fatal(err)
	}
	if err := page.Context(ctx).WaitLoad(); err != nil {
		t.Fatal(err)
	}
	value, err = page.Context(ctx).Eval(`() => document.documentElement.dataset.initialStorage`)
	if err != nil || value.Value.Str() != "frontend-refreshed" {
		t.Fatal("页面刷新覆盖了前台更新的存储", err)
	}
	if err := client.ImportSession(ctx, data); err != nil {
		t.Fatal(err)
	}
	value, err = page.Context(ctx).Eval(`() => document.documentElement.dataset.marker`)
	if err != nil || value.Value.Str() != "original" {
		t.Fatal("运行中的前台页面被重新加载", err)
	}
	if err := page.Context(ctx).Navigate(server.URL + "/challenge"); err != nil {
		t.Fatal(err)
	}
	if err := page.Context(ctx).WaitLoad(); err != nil {
		t.Fatal(err)
	}
	if err := client.VerifySession(ctx); !errors.Is(err, ErrCreatorLoginRequired) {
		t.Fatal("需要额外验证时未要求后台重登", err)
	}
	value, err = page.Context(ctx).Eval(`() => document.documentElement.dataset.sent || ''`)
	if err != nil || value.Value.Str() != "" {
		t.Fatal("前台自动发送了短信", err)
	}
	if _, ok := client.LatestQR(); ok {
		t.Fatal("前台生成了独立二维码")
	}
}
