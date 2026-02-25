# Todo Service (Go)

独立的 Todo API 服务（已从 UMS 拆分）。

## Run

```bash
cd todo-service
cp .env.example .env
go mod tidy
go run ./cmd/server
```

默认端口：`8081`

配合 gateway 时，外部访问走：`http://localhost:8080/todo/*`

## Endpoints

- `GET /healthz`
- `GET /`（接口索引）
- `POST /v1/todos/items` (`todo:item:create`)
- `GET /v1/todos/items` (`todo:item:read`)
- `PATCH /v1/todos/items/{itemID}` (`todo:item:update`)
- `POST /v1/todos/items/{itemID}/complete` (`todo:item:update`)
- `POST /v1/todos/items/{itemID}/reopen` (`todo:item:update`)
- `DELETE /v1/todos/items/{itemID}` (`todo:item:delete`)
- `GET /v1/todos/heatmap?month=YYYY-MM` (`todo:heatmap:read`)
- `GET /v1/todos/summary` (`todo:item:read`)

## Notes

- JWT 验签依赖与 UMS 一致的 `JWT_ISSUER` / `JWT_AUDIENCE` / `JWT_SIGNING_SECRET`（三者必须一致，尤其 `JWT_SIGNING_SECRET` 必填）。
- 默认连接同一个 Postgres（与 UMS 共享 users/roles/scopes）。
