package douyinkit

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// AccountInfo 来自当前浏览器登录者的本人资料，不使用配置名称或私信对象资料。
type AccountInfo struct {
	UserId    string `json:"uid"`
	SecUserId string `json:"sec_uid"`
	UniqueId  string `json:"unique_id"`
	ShortId   string `json:"short_id"`
	Nickname  string `json:"nickname"`
}

// GetAccount 在当前前台页面读取本人资料，不跳转页面或重建浏览器会话。
func (c *Client) GetAccount(ctx context.Context) (AccountInfo, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	if err := c.lockContext(ctx); err != nil {
		return AccountInfo{}, err
	}
	defer c.mu.Unlock()
	if c.page == nil || !c.loggedIn.Load() {
		return AccountInfo{}, fmt.Errorf("请先完成抖音前台登录")
	}
	result, err := c.page.Context(ctx).Eval(ACCOUNT_SELF_JS)
	if err != nil {
		return AccountInfo{}, fmt.Errorf("读取抖音本人资料失败：%w", err)
	}
	var account AccountInfo
	if err := result.Value.Unmarshal(&account); err != nil {
		return AccountInfo{}, fmt.Errorf("解析抖音本人资料失败：%w", err)
	}
	account.UniqueId = strings.TrimSpace(account.UniqueId)
	if account.UniqueId == "" {
		account.UniqueId = strings.TrimSpace(account.ShortId)
	}
	if account.UniqueId == "" || account.UniqueId == "0" {
		return AccountInfo{}, fmt.Errorf("抖音本人资料中缺少抖音号，请稍后重试")
	}
	account.Nickname = strings.TrimSpace(account.Nickname)
	return account, nil
}

// 只读取本人资料接口，不能从联系人、他人主页或任意页面文本推断当前登录者。
const ACCOUNT_SELF_JS = `async () => {
	const controller = new AbortController();
	const timer = setTimeout(() => controller.abort(), 10000);
	try {
		const response = await fetch('/aweme/v1/web/user/profile/self/?aid=6383&device_platform=webapp', {
			credentials: 'include', signal: controller.signal
		});
		if (!response.ok) throw new Error('本人资料接口请求失败：' + response.status);
		const data = await response.json();
		if (data.status_code !== 0 || !data.user) throw new Error('本人资料接口未返回有效账号');
		const user = data.user;
		const text = value => typeof value === 'string' ? value : typeof value === 'number' && Number.isSafeInteger(value) ? String(value) : '';
		return {uid: text(user.uid), sec_uid: text(user.sec_uid), unique_id: text(user.unique_id), short_id: text(user.short_id), nickname: text(user.nickname)};
	} finally { clearTimeout(timer); }
}`
