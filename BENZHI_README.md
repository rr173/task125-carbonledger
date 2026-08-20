# task125-carbonledger

碳排放核算与配额交易引擎，提供设施与排放源登记、活动数据核算、配额分配与清缴、银行/借用、交易、抵消额度和合规结算能力，并通过 HTTP API 提供查询与操作入口。

## 构建、运行和测试

```bash
go build ./...
go run . --db carbonledger.db --addr :8080
go run . --smoke-test
go test ./...
go vet ./...
```

`--smoke-test` 使用内存 SQLite 执行完整业务闭环和 HTTP 自检后退出；服务模式默认监听 `:8080`，数据库默认为当前目录的 `carbonledger.db`。

## Docker

`build_benzhi_docker.sh` 使用 `benzhi.Dockerfile` 构建镜像，参数依次为镜像名和平台，例如：

```bash
bash build_benzhi_docker.sh task125-carbonledger linux/amd64
docker run -it task125-carbonledger:latest
```

容器默认进入 shell，便于执行上述构建、测试和 smoke 命令。
