package douyinkit

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/proto"
	"time"
)

// SessionState 兼容创作者中心保存的 storage_state JSON，不共享运行中的浏览器目录。
type SessionState struct {
	Cookies []*proto.NetworkCookieParam `json:"cookies"`
	Origins []SessionOrigin             `json:"origins"`
}
type SessionOrigin struct {
	Origin       string               `json:"origin"`
	LocalStorage []SessionStorageItem `json:"localStorage"`
}
type SessionStorageItem struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

var ErrCreatorLoginRequired = errors.New("前台会话不可用，请重新登录创作者中心")

func installSessionStorage(page *rod.Page, state *SessionState) error {
	if len(state.Origins) == 0 {
		return nil
	}
	data, err := json.Marshal(state.Origins)
	if err != nil {
		return err
	}
	// 同一份存储每个域只恢复一次，后续页面刷新保留前台自行更新的值。
	digest := sha256.Sum256(data)
	script := fmt.Sprintf(`(() => { const origins=%s;const current=origins.find(o=>o.origin===location.origin);if(!current)return;const marker='__douyinkit_session_%x';if(sessionStorage.getItem(marker))return;for(const item of current.localStorage||[])localStorage.setItem(item.name,item.value);sessionStorage.setItem(marker,'1') })()`, data, digest[:8])
	_, err = proto.PageAddScriptToEvaluateOnNewDocument{Source: script}.Call(page)
	return err
}

// ImportSession 导入后端已确认登录的会话。已登录页面原地更新，不打断正在进行的私信操作。
func (c *Client) ImportSession(ctx context.Context, data []byte) error {
	if len(data) > 4<<20 {
		return errors.New("会话文件过大")
	}
	var state SessionState
	if err := json.Unmarshal(data, &state); err != nil {
		if json.Unmarshal(data, &state.Cookies) != nil {
			return errors.New("创作者中心会话格式无效")
		}
	}
	if len(state.Cookies) == 0 {
		return errors.New("创作者中心会话格式无效")
	}
	for _, cookie := range state.Cookies {
		if cookie == nil || cookie.Name == "" || cookie.Domain == "" {
			return errors.New("创作者中心 Cookie 格式无效")
		}
		if cookie.Expires < 0 {
			cookie.Expires = 0
		}
	}
	if err := c.lockContext(ctx); err != nil {
		return err
	}
	defer c.mu.Unlock()
	if c.browser == nil || c.page == nil || !pageAlive(c.page) {
		c.pendingSession = &state
		return nil
	}
	if err := c.browser.Context(ctx).SetCookies(state.Cookies); err != nil {
		return errors.New("恢复创作者中心 Cookie 失败")
	}
	c.pendingSession = nil
	if len(state.Origins) > 0 {
		if _, err := c.page.Context(ctx).Eval(`origins => {const current=origins.find(o=>o.origin===location.origin);if(current)for(const item of current.localStorage||[])localStorage.setItem(item.name,item.value)}`, state.Origins); err != nil {
			return errors.New("恢复创作者中心页面存储失败")
		}
	}
	c.clearVerificationLocked()
	if !c.loggedIn.Load() {
		if err := installSessionStorage(c.page.Context(ctx), &state); err != nil {
			return err
		}
		return c.page.Context(ctx).Navigate(chatURL)
	}
	return nil
}

// VerifySession 只确认 Cookie 和私信页面，不生成二维码，不选择或发送短信。
func (c *Client) VerifySession(ctx context.Context) error {
	if err := c.connectContext(ctx); err != nil {
		return err
	}
	deadline := time.Now().Add(10 * time.Second)
	for {
		if err := c.lockContext(ctx); err != nil {
			return err
		}
		state, err := c.observeLoginLocked(ctx)
		c.mu.Unlock()
		if err != nil {
			return err
		}
		if state.ready() {
			return nil
		}
		if state.VerificationRequired || time.Now().After(deadline) {
			return ErrCreatorLoginRequired
		}
		if err := waitContext(ctx, 300*time.Millisecond); err != nil {
			return err
		}
	}
}
