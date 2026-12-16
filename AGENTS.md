# 共享库同步约定

本项目与 `E:\soft\gowork\src\chaoniu-code\http\tool-backend\third_party\douyinkit` 的共享库根目录 Go 源码、测试、`go.mod` 和 `go.sum` 必须保持一致。任意一边修改时都要先核对另一边的差异，同步新增、修改或删除内容，再执行相关测试，不能只改其中一份。

同步工具位于 `E:\soft\gowork\src\chaoniu-code\http\tool-backend\scripts\sync_douyinkit.ps1`，默认 `-Direction Check` 只检查；`ToStandalone` 表示嵌入版同步到本项目，`ToEmbedded` 表示本项目同步到嵌入版。同步前确认方向，保留未经核对的改动。

命令行、部署文件及各项目的说明文件分别维护。新增或修改的说明性代码注释使用中文，保留代码标识、协议字段和示例代码原文。
