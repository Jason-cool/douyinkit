package douyinkit

import (
	"context"
	"errors"
	"testing"
)

func TestGetAccountRequiresLoginAndHonorsCancellation(t *testing.T) {
	c := &Client{}
	if _, err := c.GetAccount(context.Background()); err == nil {
		t.Fatal("未登录时读取了本人资料")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := c.GetAccount(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("取消后继续等待浏览器：%v", err)
	}
}
