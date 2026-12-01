# l3dp

[简体中文](README.zh-CN.md) | English

`l3dp` is a 3D-printing ordering and fulfillment application built on the official [LinaPro](https://github.com/linaproai/linapro) host and [official plugins](https://github.com/linaproai/official-plugins). [需求.md](需求.md) defines the business scope. The application includes backend, platform/shop workspaces and a standalone H5 customer client. The H5 client replaces Mini Program delivery.

## Repository layout

| Path | Responsibility |
|---|---|
| `apps/lina-core/` | Official GoFrame host, authentication, permissions and shared capabilities |
| `apps/lina-vben/` | Official Vue/Vben management workspace |
| `apps/lina-plugins/linapro-*/` | Official source plugins |
| `apps/lina-plugins/l3dp/` | Application backend, management pages, manifest and business migrations |
| `.agents/` | Official engineering rules and skills |
| `UPSTREAM.md` | Pinned source revisions and ownership |

The plugin workspace is an ordinary source directory, not a Git submodule. A fresh clone already contains the official plugins. Do not replace it with a nested checkout or bootstrap another host.

## Local development

Requirements: Go `1.25+`, Node.js `20.19+`, pnpm `10.30.3` in `PATH`, and PostgreSQL `14+`. The pnpm version is pinned in `apps/lina-vben/package.json`; an older global pnpm can also break nested installation scripts.

Create `apps/lina-core/manifest/config/config.yaml` from the adjacent `config.template.yaml`. This runtime file is ignored by Git. Set the database, a private JWT secret and startup plugins for your environment.

| Setting | Local example |
|---|---|
| `database.default.link` | `pgsql:postgres:postgres@tcp(127.0.0.1:55494)/l3dp?sslmode=disable` |
| `server.address` | `:19120` |
| `scheduler.defaultTimezone` | `Asia/Shanghai` |
| `plugin.autoEnable` | `linapro-extlogin-core`, `linapro-content-notice`, `linapro-monitor-operlog`, `linapro-monitor-loginlog`, `l3dp`; each item is `{id, withMockData: false}` |

The database port separates this development environment from other local projects. Supply your own connection and credentials elsewhere. Missing WeChat, payment or logistics credentials must not report successful remote operations.

Run the official commands at the repository root:

```text
make env.check
make env.setup
make db.init confirm=init
make dev LINA_CORE_PORT=19120 LINA_VBEN_PORT=15667
```

`db.init` is non-destructive by default; never add `rebuild=1` to a database whose data must be preserved. Startup installs configured plugins and their migrations. The management workspace is at `http://127.0.0.1:15667/admin/`, backend at `http://127.0.0.1:19120`, and OpenAPI at `/api.json`.

Without Make, use the cross-platform tool entry:

```text
go -C hack/tools/linactl run . dev backend_port=19120 frontend_port=15667
```

## Plugin development and validation

```text
make plugins.check
make dao dir=apps/lina-plugins/l3dp/backend
make ctrl dir=apps/lina-plugins/l3dp/backend
make test.go plugins=1
make lint plugins=1
make i18n.check
```

The generator reads `apps/lina-plugins/l3dp/hack/config.yaml`; align its development-only database link with the installed schema. The application uses plugin ID `l3dp`, module `lina-plugin-l3dp` and table prefix `plugin_l3dp_`. Generate DAO, DO and entity files through the official tools.

The host discovers plugin modules/pages and generates the ignored `temp/go.work.plugins` and aggregate imports. No custom Go workspace or duplicate build wrapper is needed. Development PID/log files are under `temp/`; `make status LINA_CORE_PORT=19120 LINA_VBEN_PORT=15667` and `make stop LINA_CORE_PORT=19120 LINA_VBEN_PORT=15667` manage this repository's services.

## Business rules and evidence

Pay first, then human review. The first shop attribution is permanent. Refunds are full only before review or on rejection; approved orders cannot be refunded. Commission uses paid goods, excluding shipping/rush fees. Sunday `24:00` in `Asia/Shanghai` includes completed, unsettled orders; settlement generation and payout are separate. After logistics delivery, the customer or platform explicitly confirms completion.

See [数据表设计.md](数据表设计.md), [官方能力复用核对.md](官方能力复用核对.md) and [实现进度.md](实现进度.md). Host identity, files, notices, notifications, scheduling and logs are reused. Schema verification alone does not establish that all integrations or product flows are implemented.

## License

Official framework and plugin sources retain their original licenses. See [LICENSE](LICENSE) and individual package notices.

New customers confirm registration after WeChat login before uploading or placing orders. A nickname is optional and uses the host self-profile resource; phone is collected in the shipping address. Set the official runtime parameter `sys.upload.maxSize=500`; static upload configuration does not override the database parameter. The plugin enforces `500 MiB` per upload and per order's distinct model sources. See the [plugin instructions](apps/lina-plugins/l3dp/README.md).
