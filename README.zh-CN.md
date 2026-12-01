# l3dp

简体中文 | [English](README.md)

`l3dp`是基于官方[LinaPro](https://github.com/linaproai/linapro)宿主和[官方插件](https://github.com/linaproai/official-plugins)构建的3D打印下单与履约应用，业务以[需求.md](需求.md)为准。包含后端、平台和商户管理页面及独立H5客户端；用户端已改为手机网页。

## 仓库结构

| 路径 | 职责 |
|---|---|
| `apps/lina-core/` | 官方GoFrame宿主、认证、权限与通用能力 |
| `apps/lina-vben/` | 官方Vue/Vben管理工作区 |
| `apps/lina-plugins/linapro-*/` | 官方源码插件 |
| `apps/lina-plugins/l3dp/` | 应用后端、管理页面、清单和业务迁移 |
| `.agents/` | 官方工程规则与技能 |
| `UPSTREAM.md` | 固定上游版本与源码归属 |

插件工作区是普通源码目录，不是Git子模块，新克隆已包含官方插件。不要将其替换成嵌套克隆，也无需引导另一份宿主。

## 本地开发

环境要求：Go`1.25+`、Node.js`20.19+`、`PATH`中的pnpm`10.30.3`及PostgreSQL`14+`。pnpm版本由`apps/lina-vben/package.json`固定，旧版全局pnpm还可能导致安装脚本中的递归调用失败。

从相邻的`config.template.yaml`创建`apps/lina-core/manifest/config/config.yaml`。该运行配置已被Git忽略，按目标环境填写数据库、私有JWT密钥和启动插件清单。

| 配置项 | 本地示例 |
|---|---|
| `database.default.link` | `pgsql:postgres:postgres@tcp(127.0.0.1:55494)/l3dp?sslmode=disable` |
| `server.address` | `:19120` |
| `scheduler.defaultTimezone` | `Asia/Shanghai` |
| `plugin.autoEnable` | `linapro-extlogin-core`、`linapro-content-notice`、`linapro-monitor-operlog`、`linapro-monitor-loginlog`、`l3dp`，各项为`{id, withMockData: false}` |

示例数据库端口用于与其他本地项目隔离，其他环境使用自己的连接和凭证。缺少微信、支付或物流凭证时不能返回远端操作成功。

在仓库根目录运行官方指令：

```text
make env.check
make env.setup
make db.init confirm=init
make dev LINA_CORE_PORT=19120 LINA_VBEN_PORT=15667
```

`db.init`默认不重建数据库，包含需保留数据的库不要加`rebuild=1`。启动时安装配置插件并执行迁移。管理端为`http://127.0.0.1:15667/admin/`，后端为`http://127.0.0.1:19120`，OpenAPI路径为`/api.json`。

没有Make的环境使用同等的跨平台工具入口：

```text
go -C hack/tools/linactl run . dev backend_port=19120 frontend_port=15667
```

## 插件开发与验证

```text
make plugins.check
make dao dir=apps/lina-plugins/l3dp/backend
make ctrl dir=apps/lina-plugins/l3dp/backend
make test.go plugins=1
make lint plugins=1
make i18n.check
```

生成器读取`apps/lina-plugins/l3dp/hack/config.yaml`，其中开发数据库连接需对齐到已安装结构。本应用插件ID为`l3dp`、模块为`lina-plugin-l3dp`、表前缀为`plugin_l3dp_`，DAO、DO和Entity通过官方工具生成。

宿主自动发现插件模块和页面，并生成被忽略的`temp/go.work.plugins`及聚合导入，不需要自建Go工作区或另一套构建包装器。开发PID和日志位于`temp/`，`make status LINA_CORE_PORT=19120 LINA_VBEN_PORT=15667`和`make stop LINA_CORE_PORT=19120 LINA_VBEN_PORT=15667`管理本仓库服务。

## 业务规则与实施证据

先付款后人工审图，首次商户归属永久保留。仅审核前或审核驳回时全额退款，审核通过后不能退款。佣金基数为商品实付，不含运费和加急费。北京时间周日24点结算已完成、未结算订单，结算生成与打款分开。物流签收后由客户或平台明确确认完成。

参见[数据表设计.md](数据表设计.md)、[官方能力复用核对.md](官方能力复用核对.md)及[实现进度.md](实现进度.md)。身份、文件、公告、通知、调度和日志复用宿主，结构验证通过不等同于全部集成和业务流程已经实现。

## 许可证

官方框架和插件保留原有许可证，参见[LICENSE](LICENSE)及各包说明。

新客户在微信登录后主动确认注册，才允许上传或下单。昵称可选并复用宿主本人资料，手机号在收货地址填写。官方运行参数需设置`sys.upload.maxSize=500`，静态上传配置不会覆盖数据库参数。插件强制每次上传、每单不同模型原件合计不超过`500MiB`，详见[插件说明](apps/lina-plugins/l3dp/README.zh-CN.md)。
