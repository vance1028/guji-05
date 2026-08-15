# guji

古籍修复工作台。册子进馆、开工单、按固定六道工序走修、领补纸、占工位、修完回库,
全流程记在一个进程内。零第三方依赖,只用标准库。

## 领域模型

- **册(volume)**:一件待修古籍,带朝代、叶数、破损等级(轻度/中度/重度)、所在库房。
  封存的册子不允许开工单。
- **工单(ticket)**:一件册子的一次修复作业,状态为 `open` / `on_hold` / `closed`。
- **工序(step)**:固定六道,顺序为检视 → 清理 → 脱酸 → 补纸 → 压平 → 装帧。
  工单只能按顺序往下走。
- **工位(bench)**:一张工作台,只适配部分工序,同一时刻只能压一件册子。
- **补纸(paper)**:库房里的补纸,按纤维(麻/皮/竹)、克重、厚度配纸。
- **库房(vault)**:存册的房间,有温湿度范围,超范围要报出来。
- **领用(draw)**:一次补纸出库记录,台账按纸种和按工序两个口径汇总。

## 包结构

| 包 | 职责 |
|---|---|
| `internal/errs` | 带错误码的失败类型,`errors.Is` / `errors.As` 友好 |
| `internal/model` | 册、工单、工序、工位、补纸、库房等实体 |
| `internal/store` | 内存存储,带过滤查询与工单号发号 |
| `internal/paper` | 按叶面参数给册子配补纸 |
| `internal/plan` | 生成工单的工序单(用纸量、工时) |
| `internal/ledger` | 补纸领用台账,按纸种/按工序/按货架汇总 |
| `internal/workflow` | 走工序:开单、单步推进、多步连走、批量推进、挂起恢复 |
| `internal/report` | 总览、等级分布、工位负载、库房状况、在修队列 |
| `internal/api` | HTTP 接口与错误码到状态码的映射 |
| `internal/seed` | 演示数据集 |
| `cmd/guji` | 命令行与 HTTP 服务入口 |

## 命令行

```
guji <command> [flags]

serve       启动 HTTP 服务(默认 127.0.0.1:8760)
overview    打印工作台总体状况
volumes     打印在册古籍,支持 -grade / -vault
papers      打印库房补纸与告急情况
benches     打印工位及其负载
vaults      打印库房温湿度
tickets     打印工单,支持 -state
plan        打印某张工单的工序单,-ticket 指定
queue       打印在修工单的作业顺序
ledger      打印补纸领用台账,-ticket 指定
version     打印版本
```

例:

```sh
go run ./cmd/guji overview
go run ./cmd/guji plan -ticket TK-0002
go run ./cmd/guji ledger -ticket TK-0003
```

## HTTP 接口

| 方法与路径 | 说明 |
|---|---|
| `GET /healthz` | 存活探针 |
| `GET /api/volumes` | 在册古籍,支持 `grade` / `vault_id` / `dynasty` |
| `GET /api/volumes/{id}` | 单册详情 |
| `GET /api/volumes/{id}/papers` | 该册的配纸候选 |
| `POST /api/volumes/{id}/tickets` | 为该册开工单 |
| `GET /api/papers` `/api/benches` `/api/vaults` | 补纸、工位、库房 |
| `GET /api/tickets` | 工单,支持 `volume_id` / `state` |
| `GET /api/tickets/{id}` | 单张工单 |
| `GET /api/tickets/{id}/plan` | 工序单 |
| `GET /api/tickets/{id}/draws` | 该工单的领用记录 |
| `POST /api/tickets/{id}/advance` | 往下走一道工序 |
| `POST /api/tickets/{id}/run` | 连走多道,请求体 `{"steps":n}` |
| `POST /api/tickets/{id}/hold` `/resume` | 挂起与恢复 |
| `POST /api/tickets/advance` | 批量推进,请求体 `{"tickets":[...]}` |
| `GET /api/ledger/papers` `/steps` `/shelves` | 台账三个口径 |
| `GET /api/report/overview` `/grades` `/benches` `/vaults` `/queue` | 报表 |

失败统一返回 `{"code":"...","detail":"..."}`。状态码由 `api.StatusFor` 映射:
未找到 404,冲突 409,不符合业务前提 422,请求有误 400,忙 503。

## 本地构建与检查

```sh
gofmt -l .
go vet ./...
go test ./... -count=1
go build ./...
```

## 容器

```sh
docker build --target verify -t guji-verify .
docker build --target runtime -t guji .
docker run --rm -p 8760:8760 guji
docker run --rm guji overview
```

`verify` 阶段在构建镜像里跑 `go vet` 和 `go test`,`runtime` 阶段是 `scratch` 上的
静态二进制,以非 root 用户 `65532:65532` 运行。
