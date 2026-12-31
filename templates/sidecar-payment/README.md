# __PLUGIN_NAME__

Sidecar JSON RPC 示例，演示 `Health`、`InvokeHook(payment.filter)` 和 `Shutdown`，监听 `PORT`（默认 8080）。

```sh
go run main.go
```

也可使用随附 Dockerfile 构建隔离镜像。示例不包含数据库连接或核心表访问；实际项目应复用 `sdk/sidecar-go` 并校验 Supervisor 签发的短期 scope token。
