# 速立印 — 成都本地3D打印产能聚合平台数字化管理系统
# Claude Code 开发规范文档 v1.1

**文档版本**: v1.1
**创建日期**: 2026-11-29
**修订日期**: 2026-11-30
**项目代号**: SuLiYin（速立印）
**状态**: 本次业务规则已确认（见0.2节）；其余明示假设见0.3节，上线前确认
**开发工具**: Claude Code
**PRD Generator版本**: v4.0

> 本文档为开发细化规范，已确认业务规则以《需求.md》及本文0.2节为准；默认假设不得覆盖已确认规则。出现不一致时须先修正文档。未覆盖的工程细节按第28章附录的默认方案执行，不得擅自扩展业务范围。

---

## 0. 阅读须知与关键假设

### 0.1 一句话定位

速立印是一个连接「3D打印工厂（闲置产能）— 传统图文打印店（线下接单窗口）— 终端客户（高校学生/硬件创业公司/个人创客）」的产能聚合平台。客户在图文店扫码进入微信小程序，上传3D模型即时报价下单，平台派单给合作工厂生产，成品当天/次日送达图文店或客户指定地址。**核心卖点：成都本地，当天/次日交付。**

### 0.2 已确认的关键需求（用户原话确认）

| 项 | 确认内容 |
|---|---|
| 小程序名称 | 速立印 |
| 视觉风格 | 科技蓝（主色 #1E6FFF，深空蓝 #0B1F3A，辅助青色 #00C8FF） |
| 计价口径 | **按克计价：FDM工艺 0.2元/克，光固化（SLA）工艺 0.4元/克**（用户已在澄清中确认） |
| 支持格式 | stl / stp / step / obj / 3mf，共5种 |
| 上传限制 | 单次上传文件数 ≤ 20，单个文件 ≤ 100MB |
| 模型预览 | 上传后实时3D预览，供客户检查模型是否上传错误 |
| 参考产品 | 嘉立创3D打印在线报价系统（jlc-3dp.cn 及其微信小程序） |
| 系统构成 | ① 客户端小程序 ② 平台后台（客户信息+订单管理） ③ 图文店管理端（本店接单情况） |
| 业务区域 | 成都市（V1） |
| 交付承诺 | 当天或次日交付 |
| 支付与审图 | 用户确认报价并支付后，平台人工审核；付款前不审图，不设置老客免审 |
| 退款边界 | 审核前可全额退款；审核不通过全额退款；审核通过后不能退款，不做审核后退差价 |
| 商户归属 | 用户首次有效扫码绑定商户，永久有效；再次扫码、更换自提门店、商户停用均不改变绑定，不提供切换、解绑或到期机制 |
| 商户结算 | 北京时间每周日24:00（即下周一00:00）结算本周已完成且尚未结算的订单；漏结订单在后续周期补结，禁止重复结算 |
| 分佣基数 | 商品实付金额，不含运费和加急费；分佣比例后台可配置，初始10%仍按默认参数管理 |
| 物流下单 | V1由平台系统对接顺丰下单、预约工厂上门取件并获取物流单号；工厂确认交接，不自行创建物流订单 |

### 0.3 明示假设（开发按此执行，业务方可在后台调整或提出修订）

以下价格、容量等参数采用初始默认值，**做成后台可配置项**，上线前由业务方最终确认。0.2节已确认的付款、退款、永久绑定、周结及物流下单规则不属于可被默认配置覆盖的假设：

| 编号 | 假设项 | 默认值 | 说明 |
|---|---|---|---|
| A1 | 单模型最低消费 | FDM ¥5/模型，SLA ¥10/模型 | 材料费不足最低消费按最低消费收 |
| A2 | FDM估重系数 | 填充率20%、3层壁厚的经验折算系数 k=0.35，支撑系数1.10 | 详见5.2报价引擎 |
| A3 | SLA估重系数 | 实心打印，树脂密度1.15 g/cm³，支撑系数1.15 | 空心化选项V2 |
| A4 | 图文店分佣比例 | 商品实付金额的10%，可按店独立配置 | 基数已确认；比例初始值待商务最终确认，按下单快照计佣 |
| A5 | 工厂结算价 | FDM 0.12元/克，SLA 0.25元/克，按工厂独立配置 | 平台毛利 = 客户价 − 工厂结算价 − 图文店佣金 − 履约成本 |
| A6 | 当天达截单时间 | 每日 12:00 前完成支付且工厂接单，承诺当日 20:00 前送达；否则次日 18:00 前 | 配送范围：成都绕城以内 |
| A7 | 加急费（当天达） | ¥10/单 | 次日达不加急 |
| A8 | 运费 | 送图文店自提：免运费（平台承担工厂至门店运费）；直送客户：顺丰同城 ¥12/单，顺丰标快 ¥8/单（可配置） | 两种收货方式均由平台向顺丰下单并到工厂取件 |
| A9 | 后处理 | V1仅支持：去支撑（免费）、基础打磨（材料费×30%，最低¥8）、喷漆（P1，暂不开放） | |
| A10 | 首期规模 | 图文店50家、工厂5–10家、日活客户≤1000、日订单≤200 | 用于容量与成本估算 |
| A12 | 工厂端形态 | 不单独开发第三套系统，工厂角色并入统一Web管理端（按角色渲染不同工作台） | 降低开发与维护成本 |

**范围说明**：仅接受0.2节列明的5种文件格式；解析失败可转人工报价（见5.2.6），人工通道不扩大格式白名单。原A11客户归属假设已由0.2节的永久绑定规则替代，不再设置绑定有效期。

### 0.4 V1 功能范围分级

**P0（不做不能上线）**：
- 小程序：微信登录、扫码进店归因、模型上传（5格式/20个/100MB）、自动解析与即时报价、3D实时预览、工艺/材料/数量/后处理选择、交期选择（当天达/次日达）、收货方式（图文店自提/直送）、微信支付、订单列表与进度跟踪、物流查询、先付款后审图、审核前取消退款/审核驳回全额退款、审核通过后禁止退款、订阅消息通知
- 平台后台：客户管理、订单管理与人工审核、派单（手动+规则辅助）、图文店管理（入驻/二维码/佣金配置）、工厂管理（入驻/产能/工艺能力/结算价）、价格与系数配置、财务对账与商户周结单、顺丰寄件下单/预约取件、数据看板、审计日志
- 图文店端：本店订单列表与状态、佣金明细与结算单、专属二维码下载、到店自提核销、本店数据概览
- 工厂端：接单/拒单、生产状态回报（开始打印/完成/质检）、待发货回报、查看平台生成的运单、取件交接确认、结算单查看
- 系统：订单状态机、支付三层对账、文件对象存储、RBAC权限、全链路日志

**P1（V1内简化实现或上线后1个月内补齐）**：购物车（多模型合并下单V1先用「报价单多明细直接下单」覆盖）、优惠券/新人券、发票申请（人工开票）、历史模型复购、喷漆后处理、短信通知兜底

**P2（明确V2，V1不碰）**：模型库/模型商城、全彩/尼龙/金属工艺、装配体自动拆分、余额充值体系、企业月结、积分与邀请裂变、自动派单算法、多城市扩展

---

## 1. 项目概述与目标

### 1.1 项目背景

3D打印工厂普遍存在设备闲置；传统图文打印店有稳定的线下客流（学生打印论文、创客打样）但缺乏3D打印服务能力；终端客户找工厂打样面临报价慢、起订门槛高、交期长的痛点。速立印以数字化系统做「桥梁」：图文店提供获客入口，工厂提供产能，平台提供报价引擎、订单调度、结算与履约管控。

### 1.2 V1核心目标（量化）

- 上线后3个月内：签约图文店 ≥ 50家、合作工厂 ≥ 5家（FDM+SLA能力齐全）
- 报价体验：常规文件（≤20MB）从上传完成到出价 ≤ 10秒（P95）
- 交付：当天达订单准点率 ≥ 90%，次日达 ≥ 95%
- 日订单峰值承载：200单/日，峰值50单/小时

### 1.3 目标用户与角色表

| 角色 | role字段值 | 载体 | 特征 | 核心需求 |
|---|---|---|---|---|
| 终端客户 | `customer` | 微信小程序 | 高校学生、硬件创业公司、个人创客 | 快速报价、便宜、当天/次日拿到件 |
| 图文店店主/店员 | `shop_owner` / `shop_staff` | Web管理端（手机浏览器适配） | 成都各高校/社区周边图文店 | 看到本店订单、佣金到账、提货核销 |
| 工厂接单员 | `factory_owner` / `factory_staff` | Web管理端 | 成都及周边3D打印工厂 | 接单、报产、发货、结算 |
| 平台运营/客服 | `platform_ops` | Web管理端 | 速立印运营团队 | 审核、派单、异常处理、对账 |
| 平台管理员 | `platform_admin` | Web管理端 | 业务负责人 | 全部权限+配置+财务+账号管理 |

### 1.4 架构设计要点

- **单平台多角色**（非SaaS多租户）：图文店的收益订单按 `shop_id=本店` 隔离，取件工作台另按 `pickup_shop_id=本店` 返回必要的取件信息，工厂按 `factory_id=本厂` 隔离。所有列表/详情查询在服务层强制注入对应数据范围条件（见3.2）；取件权限不等于收益订单详情权限。
- 客户账号（微信openid体系）与管理端账号（手机号+密码体系）分表存储，互不通用。
- 一个Web管理端项目按角色渲染三套工作台（平台/图文店/工厂），一套代码三套菜单。

---

## 2. 技术架构

### 2.1 技术栈（版本锁定）

| 层 | 选型 | 版本 |
|---|---|---|
| 客户端 | 微信小程序原生（TypeScript）+ threejs-miniprogram（官方适配版） | 基础库 ≥ 3.0.0；threejs-miniprogram 0.0.8 |
| 管理端前端 | Vue 3 + Element Plus + Pinia + Vite + ECharts | vue 3.4.21 / element-plus 2.7.0 / pinia 2.1.7 / vite 5.2.8 / echarts 5.5.0 |
| 管理端3D预览 | three.js（Web端复核模型用） | three 0.163.0 |
| 后端 | Python 3.11 + FastAPI + Uvicorn | fastapi 0.110.0 / uvicorn 0.29.0 / pydantic 2.6.4 |
| ORM/迁移 | SQLAlchemy 2.0（async）+ Alembic | sqlalchemy 2.0.29 / alembic 1.13.1 / asyncpg 0.29.0 |
| 数据库 | PostgreSQL | 16.2 |
| 缓存/队列broker | Redis | 7.2 |
| 异步任务 | Celery（解析队列/通知队列/对账队列） | celery 5.3.6 |
| 3D解析 | trimesh（stl/obj/3mf）+ pythonocc-core（stp/step，OCCT内核）+ numpy | trimesh 4.3.2 / pythonocc-core 7.7.2（conda安装）/ numpy 1.26.4 |
| 预览转换 | trimesh + pygltflib（STL→glb） | pygltflib 1.16.2 |
| 对象存储 | 阿里云OSS（西南1·成都） | oss2 2.18.4 |
| 支付 | 微信支付 V3（小程序JSAPI支付） | wechatpayv3 1.2.43 |
| 物流查询 | 快递100 订阅推送API | HTTP直连 |
| 寄件下单/上门取件 | 顺丰开放平台（V1/P0系统接入；按所选顺丰同城/标快产品调用对应接口） | HTTP直连 |
| 短信 | 阿里云短信（管理端验证码/告警） | alibabacloud_dysmsapi20170525 2.0.24 |
| 部署 | Docker + Docker Compose + Nginx | nginx 1.25 / docker 25 |
| CI/CD | GitHub Actions（或Gitee Go，按团队仓库定） | — |

### 2.2 技术选型理由

- **FastAPI + Celery**：核心负载是「3D文件解析」这类CPU密集异步任务 + 常规CRUD。Python生态里 trimesh/pythonocc 是成熟可行的开源几何解析组合；FastAPI异步接口扛常规流量绰绰有余（本项目峰值QPS<10，见第9章），重活全部丢给Celery Worker，互不阻塞。
- **PostgreSQL**：订单/结算强事务 + JSONB存模型解析指标与报价快照，一库两用；生产验证充分。
- **小程序原生而非uni-app**：V1只有微信一端，原生对 threejs-miniprogram、微信支付、订阅消息、扫码scene参数的支持最直接，少一层框架坑。
- **管理端合并为一个Vue3项目**：图文店/工厂/平台三套工作台共用组件与请求层，RBAC控制菜单和路由，开发量约等于1.5套而非3套。
- **pythonocc-core**：stp/step是B-Rep实体格式，必须先经OCCT内核离散化为网格才能算体积/预览，pythonocc是工业界验证过的Python绑定（注意：只能用conda安装，见22章）。

### 2.3 系统架构图

```
┌────────────────┐   ┌──────────────────────────────┐
│ 微信小程序      │   │ Web管理端(Vue3, 角色工作台)     │
│ 客户:上传/报价  │   │ 平台后台 │ 图文店端 │ 工厂端    │
│ 预览/下单/支付  │   └──────────────┬───────────────┘
└───────┬────────┘                  │ HTTPS
        │ HTTPS(WxLogin/JWT)        │
        ▼                           ▼
┌─────────────────────────────────────────────┐
│ Nginx (TLS终止/限流/静态资源)                  │
└───────────────────┬─────────────────────────┘
                    ▼
┌─────────────────────────────────────────────┐
│ FastAPI 应用 ×2实例 (无状态)                  │
│  auth / files / quotes / orders / payments   │
│  shop / factory / admin / config             │
└───┬──────────────┬───────────────┬──────────┘
    │              │               │
    ▼              ▼               ▼
┌────────┐   ┌─────────┐   ┌──────────────────┐
│ PG 16  │   │ Redis 7 │   │ 阿里云OSS(模型文件) │
│(有状态) │   │缓存+队列 │   │ 客户直传+签名URL    │
└────────┘   └────┬────┘   └──────────────────┘
                  ▼
┌─────────────────────────────────────────────┐
│ Celery Workers (临时文件处理完即删)            │
│  parse队列: 几何解析/估重/修复/STL→glb (CPU密集)│
│  notify队列: 订阅消息/短信                     │
│  recon队列: 支付对账/寄件下单与订阅/商户周结           │
└─────────────────────────────────────────────┘
外部依赖: 微信支付V3 │ 快递100 │ 顺丰寄件/取件(P0) │ 阿里云短信
```

### 2.4 服务依赖与启动顺序

```
启动顺序: PostgreSQL → Redis → api → worker-parse / worker-notify / worker-recon → nginx
- api 启动前: PG可执行 SELECT 1 + Redis PING 成功, 重试10次间隔3s, 超限退出
- worker 启动前: Redis PING + PG可达
- docker compose 用 depends_on + healthcheck 保证顺序
```

### 2.5 有状态/无状态标注

| 组件 | 状态 | 水平扩展 |
|---|---|---|
| FastAPI api | 无状态（JWT，文件在OSS） | 直接加实例 |
| Celery worker | 临时文件（处理完即删） | 直接加实例，parse队列可独立扩容 |
| PostgreSQL | 有状态 | V1单点+备份；V2主从 |
| Redis | 有状态（缓存可丢，队列消息靠Celery ack机制） | V1单点；V2哨兵 |
| OSS | 外部托管 | 天然扩展 |

---

## 3. 权限体系

### 3.1 权限矩阵（角色×功能×数据范围）

| 功能 | customer | shop_staff | shop_owner | factory_staff | factory_owner | platform_ops | platform_admin |
|---|---|---|---|---|---|---|---|
| 上传/报价/预览 | ✅本人 | — | — | — | — | ✅代客报价 | ✅ |
| 下单/支付/取消 | ✅本人 | — | — | — | — | ✅代客下单 | ✅ |
| 客户列表/详情 | — | 本店关联客户(脱敏) | 本店关联客户(脱敏) | — | — | ✅全部 | ✅全部 |
| 订单列表/详情 | ✅本人 | 本店订单 | 本店订单 | 本厂生产单(不含客户手机号) | 本厂生产单 | ✅全部 | ✅全部 |
| 已付款订单审图 | — | — | — | — | — | ✅ | ✅ |
| 派单/改派 | — | — | — | — | — | ✅ | ✅ |
| 接单/拒单/报产/取件交接 | — | — | — | ✅本厂 | ✅本厂 | ✅代操作 | ✅ |
| 顺丰下单/预约取件/异常重试 | — | — | — | 查看本厂取件信息 | 查看本厂取件信息 | ✅ | ✅ |
| 到店核销 | — | ✅本店 | ✅本店 | — | — | ✅ | ✅ |
| 佣金/结算查看 | — | — | ✅本店 | — | ✅本厂 | ✅全部 | ✅全部 |
| 结算单确认/打款标记 | — | — | ✅确认本店 | — | ✅确认本厂 | 生成 | ✅全部+打款 |
| 图文店/工厂入驻管理 | — | — | — | — | — | ✅录入 | ✅含停用 |
| 价格/系数/佣金配置 | — | — | — | — | — | 只读 | ✅ |
| 员工账号管理 | — | — | ✅本店店员 | — | ✅本厂员工 | ✅平台运营账号 | ✅全部 |
| 未审退款/退款失败处理 | 未审申请 | — | — | — | — | 发起未审退款/查看 | ✅含失败重试；不得突破退款边界 |
| 数据看板 | — | 本店概览 | 本店概览 | 本厂概览 | 本厂概览 | ✅平台 | ✅平台 |
| 审计日志 | — | — | — | — | — | 只读 | ✅ |

### 3.2 数据过滤规则（服务层强制，伪代码）

```python
def scope_orders(query, principal):
    if principal.role == "customer":
        return query.where(Order.customer_id == principal.customer_id)
    if principal.role in ("shop_owner", "shop_staff"):
        return query.where(Order.shop_id == principal.shop_id)
    if principal.role in ("factory_owner", "factory_staff"):
        return query.where(Order.factory_id == principal.factory_id)
    return query  # platform_ops / platform_admin

def scope_pickups(query, principal):
    if principal.role in ("shop_owner", "shop_staff"):
        return query.where(
            Order.delivery_type == "shop_pickup",
            Order.pickup_shop_id == principal.shop_id,
        )
    if principal.role in ("platform_ops", "platform_admin"):
        return query.where(Order.delivery_type == "shop_pickup")
    raise PermissionError("无自提工作台权限")

# 铁律：任何列表/详情/导出接口必须经过 scope_* 函数；
# 详情接口在 scope 过滤后查不到 → 返回404（不返回403，避免暴露资源存在性）
# 工厂端序列化器隐藏客户手机号/详细地址（只给收件区域与图文店名）；
# 平台寄件服务在服务端读取实际收件信息传给顺丰，不向工厂端暴露完整客户地址。
# 自提列表/详情/核销使用scope_pickups及取件专用序列化器，隐藏价格、佣金和完整模型文件。
```

### 3.3 前端路由守卫

- 管理端：未登录 → /login；角色与路由meta.roles不匹配 → /403；shop/factory账号首次登录强制改密后才可进入工作台。
- 小程序：报价/预览可游客体验（上传解析需要openid静默登录）；下单/支付/订单页需已完成微信手机号授权绑定。

### 3.4 敏感操作二次确认清单

| 操作 | 确认方式 |
|---|---|
| 退款异常重试、顺丰下单异常重试 | 管理端弹窗输入登录密码；先校验业务状态与第三方处理结果 |
| 停用图文店/工厂、删除员工账号 | 输入登录密码 + 审计日志 |
| 修改克价/佣金比例/结算价 | 输入登录密码 + 生效时间选择 + 审计日志（旧值新值全记录） |
| 批量导出客户数据 | 输入登录密码 + 审计日志 |

---

## 4. 数据模型

### 4.1 ER关系图（ASCII）

```
customers ──< addresses          shops ──< staff(shop_id)
    │                              │
    │  shop_bindings(customer_id, shop_id)
    ▼                              ▼
quotes ──< quote_items >── model_files
    │
    ▼
orders(shop_id?, pickup_shop_id?, factory_id?, customer_id) ──< order_items(quote_item快照)
    │ ├──< order_events          factories ──< staff(factory_id)
    │ ├──< payments ──< refunds      └──< factory_capabilities >── materials
    │ ├──< shipments
    │ └──< settlements(party_type: shop|factory)
pricing_configs(KV)   audit_logs   message_logs   coupons(P1)
```

### 4.2 完整DDL（PostgreSQL 16，所有时间 TIMESTAMPTZ，代码统一 aware UTC）

```sql
-- 1. 客户（小程序端）
CREATE TABLE customers (
    id            BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    openid        VARCHAR(64)  NOT NULL UNIQUE,
    unionid       VARCHAR(64),
    phone         VARCHAR(20),                    -- 微信手机号授权获得，展示层脱敏
    nickname      VARCHAR(64)  NOT NULL DEFAULT '',
    avatar_url    VARCHAR(512) NOT NULL DEFAULT '',
    customer_type VARCHAR(16)  NOT NULL DEFAULT 'personal'
                  CHECK (customer_type IN ('personal','student','company')),
    company_name  VARCHAR(128),
    status        VARCHAR(16)  NOT NULL DEFAULT 'active' CHECK (status IN ('active','banned')),
    created_at    TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ  NOT NULL DEFAULT now()
);

-- 2. 图文店
CREATE TABLE shops (
    id             BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name           VARCHAR(128) NOT NULL,
    code           VARCHAR(16)  NOT NULL UNIQUE,   -- 短码，用于小程序码scene: s=SHOPCODE
    contact_name   VARCHAR(64)  NOT NULL,
    contact_phone  VARCHAR(20)  NOT NULL,
    district       VARCHAR(32)  NOT NULL,          -- 成都行政区
    address        VARCHAR(256) NOT NULL,
    lng            NUMERIC(10,6), lat NUMERIC(10,6),
    commission_rate NUMERIC(5,4) NOT NULL DEFAULT 0.1000,  -- A4: 10%
    qr_url         VARCHAR(512) NOT NULL DEFAULT '',       -- 小程序码OSS地址
    status         VARCHAR(16) NOT NULL DEFAULT 'active' CHECK (status IN ('pending','active','suspended')),
    settle_account JSONB NOT NULL DEFAULT '{}',    -- {"type":"wechat","account":"...","name":"..."}
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- 3. 工厂
CREATE TABLE factories (
    id             BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name           VARCHAR(128) NOT NULL,
    contact_name   VARCHAR(64)  NOT NULL,
    contact_phone  VARCHAR(20)  NOT NULL,
    district       VARCHAR(32)  NOT NULL,
    address        VARCHAR(256) NOT NULL,
    daily_capacity_hours INT NOT NULL DEFAULT 100, -- 每日可用机时（调度参考）
    status         VARCHAR(16) NOT NULL DEFAULT 'active' CHECK (status IN ('pending','active','suspended')),
    settle_account JSONB NOT NULL DEFAULT '{}',
    version        INT NOT NULL DEFAULT 0,          -- 乐观锁（产能/状态并发修改）
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- 4. 工艺材料（含克价与结算价，价格真相源）
CREATE TABLE materials (
    id             BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    process        VARCHAR(8)  NOT NULL CHECK (process IN ('fdm','sla')),
    code           VARCHAR(32) NOT NULL UNIQUE,     -- pla_white / resin_std_white ...
    name           VARCHAR(64) NOT NULL,            -- PLA·白 / 标准树脂·白
    color          VARCHAR(32) NOT NULL,
    density        NUMERIC(6,3) NOT NULL,           -- g/cm³
    price_per_gram NUMERIC(8,4) NOT NULL,           -- 客户克价: fdm 0.2000 / sla 0.4000
    min_charge     NUMERIC(8,2) NOT NULL,           -- A1: 5 / 10
    settle_per_gram NUMERIC(8,4) NOT NULL,          -- A5: 0.1200 / 0.2500（工厂默认结算价）
    max_size_mm    JSONB NOT NULL DEFAULT '[300,300,400]', -- 该材料可用最大成型尺寸
    lead_time_hours INT NOT NULL DEFAULT 24,
    sort_order     INT NOT NULL DEFAULT 0,
    status         VARCHAR(16) NOT NULL DEFAULT 'active' CHECK (status IN ('active','disabled')),
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- 5. 工厂工艺能力（工厂×材料，可覆盖结算价）
CREATE TABLE factory_capabilities (
    id             BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    factory_id     BIGINT NOT NULL REFERENCES factories(id) ON DELETE RESTRICT,
    material_id    BIGINT NOT NULL REFERENCES materials(id) ON DELETE RESTRICT,
    settle_per_gram NUMERIC(8,4),                   -- NULL则用materials默认
    max_size_mm    JSONB NOT NULL,
    daily_quota_g  INT NOT NULL DEFAULT 5000,       -- 每日可接克数
    enabled        BOOLEAN NOT NULL DEFAULT TRUE,
    UNIQUE (factory_id, material_id)
);

-- 6. 全局价格/规则配置（KV，运营可改，改动写审计）
CREATE TABLE pricing_configs (
    key         VARCHAR(64) PRIMARY KEY,
    value       JSONB NOT NULL,
    description VARCHAR(256) NOT NULL DEFAULT '',
    updated_by  BIGINT,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
-- 种子键: fdm_infill_factor=0.35, fdm_support_factor=1.10, sla_support_factor=1.15,
-- rush_fee=10, same_day_cutoff="12:00", same_day_promise="20:00", next_day_promise="18:00",
-- shipping_direct_city=12, shipping_direct_sf=8, polish_rate=0.30, polish_min=8,
-- upload_max_files=20, upload_max_mb=100, quote_ttl_hours=72
-- 永久绑定、付款退款边界及商户周结规则不提供过期/切换/半月结配置。

-- 7. 模型文件
CREATE TABLE model_files (
    id             BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    customer_id    BIGINT NOT NULL REFERENCES customers(id) ON DELETE RESTRICT,
    original_name  VARCHAR(256) NOT NULL,
    oss_key        VARCHAR(512) NOT NULL UNIQUE,    -- uploads/{customer_id}/{uuid}.{ext}
    preview_key    VARCHAR(512),                    -- previews/{uuid}.glb（解析产物）
    ext            VARCHAR(16) NOT NULL CHECK (ext IN ('stl','stp','step','obj','3mf')),
    size_bytes     BIGINT NOT NULL,
    sha256         VARCHAR(64) NOT NULL,
    parse_status   VARCHAR(16) NOT NULL DEFAULT 'pending'
                   CHECK (parse_status IN ('pending','parsing','done','failed','manual')),
    parse_error    VARCHAR(256),
    metrics        JSONB,                           -- 见4.3
    repair_notes   JSONB NOT NULL DEFAULT '[]',     -- ["已自动修复2处法线反向",...]
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    parsed_at      TIMESTAMPTZ
);

-- 8. 报价单（一次上传会话=一张报价单，可含多文件）
CREATE TABLE quotes (
    id           BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    quote_no     VARCHAR(32) NOT NULL UNIQUE,       -- Q20261129xxxxxx
    customer_id  BIGINT NOT NULL REFERENCES customers(id) ON DELETE RESTRICT,
    shop_id      BIGINT REFERENCES shops(id) ON DELETE RESTRICT,  -- 首次永久绑定商户快照，可为空（从未绑定）
    status       VARCHAR(16) NOT NULL DEFAULT 'active' CHECK (status IN ('active','ordered','expired')),
    expires_at   TIMESTAMPTZ NOT NULL,              -- created+72h，价格快照有效期
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- 9. 报价明细（每文件×所选参数一条；改参数=更新本条并重算）
CREATE TABLE quote_items (
    id             BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    quote_id       BIGINT NOT NULL REFERENCES quotes(id) ON DELETE CASCADE,
    model_file_id  BIGINT NOT NULL REFERENCES model_files(id) ON DELETE RESTRICT,
    material_id    BIGINT NOT NULL REFERENCES materials(id) ON DELETE RESTRICT,
    quantity       INT NOT NULL DEFAULT 1 CHECK (quantity BETWEEN 1 AND 1000),
    post_process   VARCHAR(16) NOT NULL DEFAULT 'none' CHECK (post_process IN ('none','polish')),
    est_weight_g   NUMERIC(10,2),                   -- 单件估重
    unit_price     NUMERIC(10,2),                   -- 单件价（材料费+后处理，含最低消费逻辑）
    total_price    NUMERIC(10,2),                   -- unit_price × quantity
    price_snapshot JSONB NOT NULL DEFAULT '{}',     -- 计价时的克价/系数/公式明细，见4.3
    manual_quote   BOOLEAN NOT NULL DEFAULT FALSE,  -- 白名单格式解析失败时的人工报价标记
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- 10. 订单（状态机见16.1；version乐观锁）
CREATE TABLE orders (
    id             BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    order_no       VARCHAR(32) NOT NULL UNIQUE,     -- S20261129xxxxxx
    customer_id    BIGINT NOT NULL REFERENCES customers(id) ON DELETE RESTRICT,
    quote_id       BIGINT REFERENCES quotes(id) ON DELETE SET NULL,
    shop_id        BIGINT REFERENCES shops(id) ON DELETE RESTRICT, -- 分佣商户，取永久绑定快照
    pickup_shop_id BIGINT REFERENCES shops(id) ON DELETE RESTRICT, -- 自提门店，不改变分佣归属
    factory_id     BIGINT REFERENCES factories(id) ON DELETE SET NULL,
    status         VARCHAR(24) NOT NULL DEFAULT 'pending_payment'
                   CHECK (status IN ('pending_payment','paying','pay_confirming','pending_review',
                          'ready_for_production','dispatched','printing','qc','ready_to_ship',
                          'shipped','delivered','completed','cancelled','refunding','refunded','abnormal')),
    delivery_type  VARCHAR(16) NOT NULL CHECK (delivery_type IN ('shop_pickup','direct')),
    delivery_speed VARCHAR(16) NOT NULL CHECK (delivery_speed IN ('same_day','next_day')),
    promised_at    TIMESTAMPTZ NOT NULL,            -- 承诺送达时间（A6规则计算）
    receiver       JSONB NOT NULL,                  -- 实际收件人{name,phone,region,address}快照；自提另含pickup_shop_id/shop_name
    goods_amount   NUMERIC(10,2) NOT NULL,          -- 商品原价合计，已含后处理费
    paid_goods_amount NUMERIC(10,2) NOT NULL DEFAULT 0, -- 商品实付=goods_amount-discount，支付成功后写入
    commission_rate NUMERIC(5,4) NOT NULL DEFAULT 0, -- 下单时归属商户分佣比例快照
    commission_amount NUMERIC(10,2) NOT NULL DEFAULT 0, -- 商品实付×分佣比例，两位小数
    rush_fee       NUMERIC(10,2) NOT NULL DEFAULT 0,
    shipping_fee   NUMERIC(10,2) NOT NULL DEFAULT 0,
    total_amount   NUMERIC(10,2) NOT NULL,           -- 应付=goods_amount-discount+rush_fee+shipping_fee
    paid_amount    NUMERIC(10,2) NOT NULL DEFAULT 0,
    coupon_id      BIGINT,                          -- P1
    discount       NUMERIC(10,2) NOT NULL DEFAULT 0, -- 商品优惠，不抵运费/加急费，且不超过goods_amount
    remark         VARCHAR(512) NOT NULL DEFAULT '',
    review_note    VARCHAR(512),                    -- 审核意见；驳回时必填
    review_result  VARCHAR(16) CHECK (review_result IN ('approved','rejected')),
    reviewed_at    TIMESTAMPTZ,                      -- 审核通过或驳回时写入，禁止清空以恢复退款资格
    idempotency_key VARCHAR(64) UNIQUE,             -- 下单幂等键（客户端UUID）
    version        INT NOT NULL DEFAULT 0,
    paid_at        TIMESTAMPTZ,
    completed_at   TIMESTAMPTZ,
    cancelled_at   TIMESTAMPTZ,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- 11. 订单明细（下单时从quote_items快照，价格不随后续配置变动）
CREATE TABLE order_items (
    id             BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    order_id       BIGINT NOT NULL REFERENCES orders(id) ON DELETE RESTRICT,
    model_file_id  BIGINT NOT NULL REFERENCES model_files(id) ON DELETE RESTRICT,
    material_id    BIGINT NOT NULL REFERENCES materials(id) ON DELETE RESTRICT,
    material_name  VARCHAR(64) NOT NULL,            -- 快照
    process        VARCHAR(8)  NOT NULL,
    quantity       INT NOT NULL,
    post_process   VARCHAR(16) NOT NULL,
    est_weight_g   NUMERIC(10,2) NOT NULL,
    actual_weight_g NUMERIC(10,2),                  -- 工厂实重，仅用于生产/成本记录，不触发补款或退差
    unit_price     NUMERIC(10,2) NOT NULL,
    total_price    NUMERIC(10,2) NOT NULL,
    price_snapshot JSONB NOT NULL,
    print_status   VARCHAR(16) NOT NULL DEFAULT 'queued'
                   CHECK (print_status IN ('queued','printing','done','qc_passed','qc_failed','reprint'))
);

-- 12. 订单事件流水（状态机每次流转必写）
CREATE TABLE order_events (
    id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    order_id    BIGINT NOT NULL REFERENCES orders(id) ON DELETE CASCADE,
    from_status VARCHAR(24) NOT NULL,
    to_status   VARCHAR(24) NOT NULL,
    actor_type  VARCHAR(16) NOT NULL CHECK (actor_type IN ('customer','shop','factory','platform','system')),
    actor_id    BIGINT,
    note        VARCHAR(512) NOT NULL DEFAULT '',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- 13. 支付单（微信支付V3；一单可多次发起支付，仅一笔成功）
CREATE TABLE payments (
    id             BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    payment_no     VARCHAR(32) NOT NULL UNIQUE,     -- 商户订单号 out_trade_no
    order_id       BIGINT NOT NULL REFERENCES orders(id) ON DELETE RESTRICT,
    channel        VARCHAR(16) NOT NULL DEFAULT 'wxpay',
    amount         NUMERIC(10,2) NOT NULL,
    status         VARCHAR(16) NOT NULL DEFAULT 'created'
                   CHECK (status IN ('created','paying','success','failed','closed')),
    transaction_id VARCHAR(64),                     -- 微信支付单号
    prepay_id      VARCHAR(64),
    raw_notify     JSONB,                           -- 回调原文（脱敏后）
    paid_at        TIMESTAMPTZ,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX uq_payments_success ON payments(order_id) WHERE status='success';

-- 14. 退款单
CREATE TABLE refunds (
    id            BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    refund_no     VARCHAR(32) NOT NULL UNIQUE,
    order_id      BIGINT NOT NULL UNIQUE REFERENCES orders(id) ON DELETE RESTRICT, -- 一单一笔全额退款，失败重试复用原单号
    payment_id    BIGINT NOT NULL REFERENCES payments(id) ON DELETE RESTRICT,
    amount        NUMERIC(10,2) NOT NULL,
    reason        VARCHAR(256) NOT NULL,
    status        VARCHAR(16) NOT NULL DEFAULT 'pending'
                  CHECK (status IN ('pending','processing','success','failed')),
    trigger_type  VARCHAR(24) NOT NULL CHECK (trigger_type IN ('before_review_cancel','review_rejected')),
    wx_refund_id  VARCHAR(64),
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- 15. 物流单（平台创建顺丰订单；下单成功不等于已发货）
CREATE TABLE shipments (
    id           BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    order_id     BIGINT NOT NULL REFERENCES orders(id) ON DELETE RESTRICT,
    request_no   VARCHAR(64) NOT NULL UNIQUE,        -- 平台寄件幂等号，重试不得更换
    leg          VARCHAR(24) NOT NULL CHECK (leg IN ('factory_to_shop','factory_to_customer')),
    carrier      VARCHAR(32) NOT NULL,              -- sf / sfcity，按已接入的顺丰产品选择
    carrier_product VARCHAR(64) NOT NULL,           -- 所选顺丰产品，重试保持一致
    carrier_order_no VARCHAR(64) UNIQUE,            -- 顺丰受理成功后返回的订单号
    tracking_no  VARCHAR(64) NOT NULL DEFAULT '',   -- 系统获取，不由工厂手填
    pickup       JSONB NOT NULL,                   -- 工厂寄件联系人/地址/预约取件时间快照
    receiver     JSONB NOT NULL,                   -- 客户或自提门店实际收件信息快照
    package_info JSONB NOT NULL,                   -- 包裹参数快照，重试复用原请求内容
    status       VARCHAR(16) NOT NULL DEFAULT 'created'
                 CHECK (status IN ('created','ordered','in_transit','delivered','exception')),
    tracking_data JSONB NOT NULL DEFAULT '[]',
    last_error   VARCHAR(512),
    handed_over_at TIMESTAMPTZ,                    -- 工厂交件确认时间；不能替代顺丰揽收事实
    shipped_at   TIMESTAMPTZ,
    delivered_at TIMESTAMPTZ,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (order_id, leg)
);

-- 16. 结算单（图文店佣金 / 工厂货款，按周期汇总）
CREATE TABLE settlements (
    id           BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    settle_no    VARCHAR(32) NOT NULL UNIQUE,
    party_type   VARCHAR(8) NOT NULL CHECK (party_type IN ('shop','factory')),
    party_id     BIGINT NOT NULL,
    period_start DATE NOT NULL,                    -- 上海时区周期开始日期，含
    period_end   DATE NOT NULL,                    -- 上海时区下一周期开始日期，不含
    order_count  INT NOT NULL,
    amount       NUMERIC(12,2) NOT NULL,            -- 应付店家佣金 / 应付工厂货款
    detail       JSONB NOT NULL,                    -- [{order_id,order_no,completed_at,paid_goods_amount,rate,amount},...]
    -- 图文店结算明细中的order_id须全局防重，生成时检查历史全部结算单，不能只按周期防重。
    status       VARCHAR(16) NOT NULL DEFAULT 'generated'
                 CHECK (status IN ('generated','confirmed','paid','disputed')),
    confirmed_at TIMESTAMPTZ,
    paid_at      TIMESTAMPTZ,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (party_type, party_id, period_start, period_end)
);

-- 17. 收货地址
CREATE TABLE addresses (
    id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    customer_id BIGINT NOT NULL REFERENCES customers(id) ON DELETE CASCADE,
    name        VARCHAR(64) NOT NULL,
    phone       VARCHAR(20) NOT NULL,
    region      VARCHAR(128) NOT NULL,              -- 四川省成都市xx区
    address     VARCHAR(256) NOT NULL,
    is_default  BOOLEAN NOT NULL DEFAULT FALSE,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- 18. 客户-图文店永久绑定（归因唯一真相源；不使用过期时间）
CREATE TABLE shop_bindings (
    id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    customer_id BIGINT NOT NULL UNIQUE REFERENCES customers(id) ON DELETE RESTRICT,
    shop_id     BIGINT NOT NULL REFERENCES shops(id) ON DELETE RESTRICT,
    bound_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);
-- 仅允许首次插入，重复扫码返回原绑定；不提供更新shop_id/解绑/删除接口。
-- 客户与商户只停用不物理删除；门店停用不释放绑定，后续订单仍归原商户。

-- 19. 管理端账号（平台/图文店/工厂统一）
CREATE TABLE staff (
    id            BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    phone         VARCHAR(20) NOT NULL UNIQUE,
    password_hash VARCHAR(128) NOT NULL,            -- bcrypt cost=12
    name          VARCHAR(64) NOT NULL,
    role          VARCHAR(24) NOT NULL CHECK (role IN
                  ('platform_admin','platform_ops','shop_owner','shop_staff','factory_owner','factory_staff')),
    shop_id       BIGINT REFERENCES shops(id) ON DELETE RESTRICT,
    factory_id    BIGINT REFERENCES factories(id) ON DELETE RESTRICT,
    status        VARCHAR(16) NOT NULL DEFAULT 'active' CHECK (status IN ('active','disabled')),
    must_change_pwd BOOLEAN NOT NULL DEFAULT TRUE,
    failed_attempts INT NOT NULL DEFAULT 0,
    locked_until  TIMESTAMPTZ,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK ((role LIKE 'shop%' AND shop_id IS NOT NULL)
        OR (role LIKE 'factory%' AND factory_id IS NOT NULL)
        OR (role LIKE 'platform%' AND shop_id IS NULL AND factory_id IS NULL))
);

-- 20. 审计日志
CREATE TABLE audit_logs (
    id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    actor_type  VARCHAR(16) NOT NULL,
    actor_id    BIGINT NOT NULL,
    action      VARCHAR(64) NOT NULL,               -- pricing.update / refund.approve ...
    target_type VARCHAR(32) NOT NULL,
    target_id   VARCHAR(64) NOT NULL,
    before_data JSONB,
    after_data  JSONB,
    ip          VARCHAR(45) NOT NULL DEFAULT '',
    trace_id    VARCHAR(64) NOT NULL DEFAULT '',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- 21. 消息发送日志（订阅消息/短信）
CREATE TABLE message_logs (
    id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    channel     VARCHAR(16) NOT NULL CHECK (channel IN ('wx_subscribe','sms')),
    receiver    VARCHAR(64) NOT NULL,               -- openid或脱敏手机号
    template    VARCHAR(64) NOT NULL,
    biz_type    VARCHAR(32) NOT NULL,               -- order_paid / order_shipped ...
    biz_id      VARCHAR(64) NOT NULL,
    status      VARCHAR(16) NOT NULL DEFAULT 'sent' CHECK (status IN ('sent','failed')),
    error       VARCHAR(256),
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- 22. 优惠券（P1建表预留）
CREATE TABLE coupons (
    id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name        VARCHAR(64) NOT NULL,
    type        VARCHAR(16) NOT NULL CHECK (type IN ('cash','percent')),
    value       NUMERIC(8,2) NOT NULL,
    min_amount  NUMERIC(8,2) NOT NULL DEFAULT 0,
    valid_from  TIMESTAMPTZ NOT NULL,
    valid_to    TIMESTAMPTZ NOT NULL,
    total_quota INT NOT NULL DEFAULT 0,
    status      VARCHAR(16) NOT NULL DEFAULT 'active',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
```

### 4.3 JSONB字段结构示例

**model_files.metrics**（解析产物，报价与预览的数据源）：
```json
{
  "bbox_mm": [120.5, 80.0, 45.2],
  "volume_cm3": 52.34,
  "surface_cm2": 210.8,
  "triangle_count": 184520,
  "shell_count": 1,
  "is_watertight": true,
  "min_wall_mm": 1.4,
  "warnings": ["检测到2处法线反向，已自动修复"],
  "unit_assumed": "mm"
}
```

**quote_items.price_snapshot / order_items.price_snapshot**（价格明细全透明，客诉可回溯）：
```json
{
  "process": "fdm", "material_code": "pla_white",
  "price_per_gram": 0.2, "density": 1.24,
  "infill_factor": 0.35, "support_factor": 1.10,
  "volume_cm3": 52.34,
  "est_weight_g": 25.07,
  "material_fee": 5.01, "min_charge_applied": false, "min_charge": 5.0,
  "polish_fee": 0, "unit_price": 5.01,
  "formula": "max(V×rho×k×s×price, min_charge) + polish",
  "priced_at": "2026-11-29T04:00:00Z"
}
```

### 4.4 索引清单

```sql
CREATE INDEX idx_model_files_customer ON model_files(customer_id, created_at DESC);
CREATE INDEX idx_quotes_customer ON quotes(customer_id, created_at DESC);
CREATE INDEX idx_orders_customer ON orders(customer_id, created_at DESC);
CREATE INDEX idx_orders_shop ON orders(shop_id, created_at DESC);
CREATE INDEX idx_orders_factory_status ON orders(factory_id, status);
CREATE INDEX idx_orders_status_created ON orders(status, created_at DESC);
CREATE INDEX idx_orders_promised ON orders(promised_at) WHERE status IN ('pending_review','ready_for_production','dispatched','printing','qc','ready_to_ship','shipped');
CREATE INDEX idx_order_events_order ON order_events(order_id, created_at);
CREATE INDEX idx_payments_order ON payments(order_id);
CREATE INDEX idx_shipments_tracking ON shipments(carrier, tracking_no);
-- shop_bindings.customer_id的UNIQUE约束已提供首次绑定查询索引。
CREATE INDEX idx_settlements_party ON settlements(party_type, party_id, period_end DESC);
CREATE INDEX idx_audit_target ON audit_logs(target_type, target_id, created_at DESC);
CREATE INDEX idx_message_biz ON message_logs(biz_type, biz_id);
```

### 4.5 迁移策略

Alembic管理全部DDL；禁止手改表结构。多人开发出现多head时用 `alembic merge` 合并。预估V1两年内 orders ≤ 15万行，常规ALTER低峰执行即可；未来超百万行需评估在线DDL方案。

### 4.6 数据增长与归档

| 表 | 月增长预估 | 策略 |
|---|---|---|
| model_files + OSS文件 | 6000条 / ~30GB | OSS生命周期：未下单的上传文件90天转低频、180天删除（下单文件保留至订单完成后2年） |
| orders/order_events | 6000 / 4万条 | 2年后冷表归档 |
| message_logs / audit_logs | 5万条 | audit保留2年（财务合规），message_logs保留90天 |
| shipments.tracking_data | 每单~2KB | 完成90天后清空轨迹明细只留终态 |

---

## 5. 功能模块详细说明

### 5.1 小程序：登录与扫码归因

**功能描述**：微信静默登录（wx.login→code2session→openid），下单前要求手机号授权。用户首次扫描有效商户二维码时永久绑定该商户。

**业务规则**：
- 小程序码用 `wxacode.getUnlimited` 生成，scene=`s=SHOPCODE`（≤32字符），page=pages/index/index；生成后存OSS并写入shops.qr_url。
- 首次有效扫码且尚无绑定：插入shop_bindings。绑定永久有效，不设置有效期，不提供切换或解除入口。
- 已有绑定时，再扫原店或其他店二维码均返回原绑定，不修改商户；无scene进入也读取原绑定。
- 用户从未扫码绑定时仍按平台直客处理；以后首次有效扫码才建立绑定，不追溯改变历史订单。
- 首页展示「归属商户：XX图文」；自提门店可另行选择，但不改变绑定或分佣归属。
- 商户停用不解绑、不自动改归平台或其他商户；不可选作新的自提点，已有用户订单收益仍归该商户。

**异常处理**：code2session失败→提示重试，可继续浏览但不可上传；无效码或已停用门店码不产生新绑定，提示「门店信息已失效」，已有绑定保持有效。

**数据流向**：小程序→POST /api/v1/auth/wx-login（可携带scene_shop_code）→按openid定位客户→同事务读取/首次写入shop_bindings→返回JWT及永久绑定商户。独立扫码场景调用POST /api/v1/shop-bindings，执行同一绑定逻辑。

**并发与幂等**：shop_bindings.customer_id唯一；同一用户并发扫不同门店码，仅首笔成功写入的绑定生效，冲突请求读取并返回该绑定。禁止对shop_id做upsert覆盖。

### 5.2 核心：上传 → 解析 → 即时报价引擎

#### 5.2.1 上传

- 入口：首页大按钮「上传3D图纸 · 秒出报价」（科技蓝渐变卡片）。
- 选择方式：微信聊天文件（wx.chooseMessageFile）+ 手机本地文件；提示用户「可先把文件发到微信文件传输助手再选择」。
- 前端校验：扩展名 ∈ {stl,stp,step,obj,3mf}（大小写不敏感）、单文件≤100MB、本会话累计≤20个；超限即时toast并阻止。
- 上传方式：客户端向服务端申请OSS PostObject签名（含content-length-range 0–104857600、key前缀限制），**直传OSS**，不经过应用服务器；上传完成后调确认接口登记。
- 服务端确认时校验：文件头魔数与扩展名匹配（STL二进制/ASCII头、OBJ文本、3MF为zip容器、STEP为ISO-10303-21文本头）；不匹配→标记failed并提示「文件内容与格式不符」。
- 上传进度条逐个显示；失败可单个重试；同名文件自动加序号不覆盖。

#### 5.2.2 解析（Celery parse队列）

流水线：下载OSS→格式识别→网格化→修复→指标计算→估重→生成预览glb→回写DB。

| 格式 | 解析路径 |
|---|---|
| stl | trimesh直接加载（自动识别ASCII/二进制） |
| obj | trimesh加载（忽略mtl材质，仅取几何） |
| 3mf | trimesh加载（多对象合并为场景，逐对象算体积后求和） |
| stp/step | pythonocc STEPControl_Reader读入 → BRepMesh_IncrementalMesh离散化（线性偏差0.1mm）→ 转trimesh |

- 自动修复：法线统一、重复顶点合并、微小孔洞填补（trimesh.repair）；修复动作全部记入repair_notes并在前端展示「已自动修复N处，请预览确认」。
- 指标：包围盒（默认单位mm；包围盒任一边>2000mm或<1mm时提示「请确认模型单位」并允许用户切换mm/cm/inch重算）、体积cm³、表面积cm²、壳数、水密性、最小壁厚（射线采样近似估算，标注「估算值」）。
- 校验拦截：非水密且修复失败→failed（提示导出建议）；壳数>1→警告「文件含多个独立模型，将整体打印」；超材料max_size_mm→报价页该材料置灰并提示超限。
- 预览：网格抽稀至≤5万三角面 → 导出glb（≤3MB）传OSS → 小程序threejs-miniprogram加载，支持旋转/缩放/平移/重置视角/线框切换/包围盒尺寸标注。
- 性能预算：≤20MB STL解析≤5s；20–100MB或STEP≤30s；Worker单任务硬超时120s→failed。

#### 5.2.3 估重与计价公式（价格全透明，快照落库）

```
FDM:  est_weight_g = V(cm³) × ρ材料 × k填充(0.35) × s支撑(1.10)
SLA:  est_weight_g = V(cm³) × ρ树脂(1.15) × s支撑(1.15)          # V1实心
材料费 = est_weight_g × price_per_gram                            # FDM 0.2 / SLA 0.4
单件价 = max(材料费, min_charge) + 后处理费
后处理(打磨) = max(材料费 × 0.30, 8)   （post_process=polish时）
明细总价 = 单件价 × quantity
订单商品金额 goods_amount = Σ明细总价
商品实付 paid_goods_amount = goods_amount − discount                 # 优惠仅抵商品，不含运费/加急
订单应付 total = paid_goods_amount + rush_fee + shipping_fee
商户佣金 = 四舍五入到分(paid_goods_amount × 下单时的商户分佣比例)     # Decimal ROUND_HALF_UP，无商户则为0
```

- 所有系数/克价从materials与pricing_configs读取，计价瞬间写入price_snapshot；后续改价不影响已生成报价与订单。
- 报价页展示明细：「体积52.3cm³ × 密度1.24 × 系数0.385 ≈ 25.1g × ¥0.2/g = ¥5.01」，让客户的每一分钱可复算（对齐嘉立创透明报价体验）。
- **报价与实重**：支付确认页展示「审核前可全额退款；审核不通过全额退款；审核通过后不能退款」。成交金额按支付时的报价快照固定，工厂实重只用于生产与成本记录，不在审核后补款或退差；无法按已付款方案生产的订单应在审图时驳回并全额退款。

#### 5.2.4 报价交互（对齐嘉立创）

- 文件列表卡片：缩略图（glb首帧截图）、文件名、尺寸/体积、解析状态。
- 每个文件独立选择：工艺（FDM/光固化）→ 材料颜色（V1：FDM PLA白/黑/红/蓝/灰、PETG透明、ABS白/黑、TPU黑；SLA标准树脂白/黑/灰、透明树脂）→ 数量（步进器）→ 后处理（不需要/基础打磨）。
- 支持「批量设置」：勾选多文件统一设材料/数量（嘉立创购物车批量编辑体验）。
- 切换任何参数→ 调PATCH quote-item即时重算（≤300ms，纯算术无解析）。
- 底部合计栏：共N件 · 预估总价¥X + 「去下单」按钮；未解析完成的文件不计入合计并显示转圈。
- 报价单72小时有效；过期进入需一键重新报价（重算价格，文件不重传）。
- 历史上传记录页：按时间列出model_files，可直接「再次报价」（复用解析结果，秒出）。

#### 5.2.5 报价异常与降级

| 异常 | 用户看到 | 系统行为 |
|---|---|---|
| 解析排队>10s | 「前方还有N个文件解析中…」进度提示 | 队列深度透出 |
| 解析失败 | 「该文件无法自动报价：{原因}。可重试或转人工报价」 | 提供人工通道按钮 |
| 解析超时120s | 同上 | 任务终止，标记failed |
| Worker全挂（队列积压>50且无消费） | 上传页横幅「自动报价繁忙，可提交人工报价（2小时内回复）」 | 告警P1；人工通道兜底 |
| 预览glb生成失败 | 2D尺寸信息卡替代3D预览，提示「预览暂不可用，不影响报价」 | 预览与报价解耦 |

#### 5.2.6 人工报价通道（白名单格式解析失败兜底）

仅限5种支持格式，客户点击「转人工报价」→ 生成人工报价工单（quote_item.manual_quote=true, 状态待报价）→ 平台后台人工报价工作台：运营下载文件用本地软件查看，手工填重量/单价/说明 → 小程序订阅消息通知客户「人工报价已完成」→ 客户进入确认后可下单。承诺2工作小时内回复（9:00–18:00）。

**数据流向（自动报价全链路）**：小程序 → POST /files/upload-token（签名）→ 直传OSS → POST /files（登记+投递parse任务）→ Celery parse_worker → OSS读写 + model_files更新 → 小程序轮询 GET /files/{id}（2s间隔，最多60次）→ POST /quotes / PATCH /quote-items/{id} → QuoteService读materials/pricing_configs → quote_items.price_snapshot → 返回价格。

**并发控制**：同一文件重复确认上传按sha256+customer_id幂等返回已有记录；quote_item更新带updated_at比对（乐观并发，冲突返回409让前端刷新）。

### 5.3 下单与支付

**下单流程**：报价页「去下单」→订单确认页：
1. 收货方式：图文店自提（默认展示可用的归属店，可另选自提门店）或快递直送（地址簿选择，仅限成都市范围校验）。自提门店记为pickup_shop_id，分佣商户shop_id只从永久绑定读取，禁止客户端指定。
2. 交期：次日达（默认，免加急费）/当天达（+¥10；12:00后或工厂产能不足时置灰并说明原因）。
3. 明细核对、备注、优惠券（P1）；改参数须返回报价页。
4. 显示商品实付+加急+运费及退款边界；提交→生成pending_payment订单→用户支付→平台审图。

**业务规则**：
- 下单幂等：客户端生成UUID作idempotency_key，重复提交返回同一订单。
- 下单时快照分佣商户与佣金比例；后续扫码、取件门店变更、比例配置变更均不改历史订单归属与佣金快照。
- 支付成功后写paid_amount、paid_goods_amount及commission_amount；订单进入pending_review，禁止直接派单。
- 待支付订单30分钟超时后必须先查单/关单，确认未支付才能取消。支付成功但回调延迟的订单恢复为pending_review，不能作为未付款单取消。
- 当天达按A6计算承诺时间；下单检查截单时间与工厂材料能力/剩余额度。无法承诺时置灰并说明原因。

**支付流程（微信支付V3小程序支付）**：
- pending_payment→创建支付单+微信统一下单→wx.requestPayment→paying；服务端回调或主动查单确认成功后进入pending_review。
- 前端success仅作展示优化，服务端确认前显示「支付确认中」；5分钟未确认进入pay_confirming。
- 同一订单重复发起支付，先查询旧支付单状态；确认成功则复用成功结果，确认未支付并关单后才可新建。uq_payments_success保证每订单只有一笔成功收款。
- V1不提供补款或审核改价入口；支付后的成交金额固定。

**异常处理**：统一下单失败提示重试；回调验签失败记ERROR并拒收；金额不一致记P0告警并进入异常对账，禁止未经确认把订单推进到已付款待审核。

**数据流向**：POST /orders→orders+order_items快照+order_events+quotes.status事务→POST /payments→微信API→回调/payments/wx-notify→幂等更新payments/orders及实付、佣金快照→pending_review→通知平台待审核。

### 5.4 付款后审图、退款与派单（平台后台）

**审图（pending_review）**：
- 仅处理支付成功、尚未发起退款且reviewed_at为空的订单；人工审核SLA≤30分钟（9:00–21:00）。几何检测与风险提示仅辅助人工审图，不代替平台审核，不设置小额老客免审。
- 审核通过：写review_result=approved、reviewed_at、review_note，进入ready_for_production（待生产/待派单），自此不能退款。
- 审核不通过：原因必填，写review_result=rejected及reviewed_at，进入refunding并自动创建全额原路退款；退款成功后为refunded。不得将已付款驳回单直接记为cancelled而不退款。
- 无法按已付款报价和参数生产时，应审核驳回退款；不在本单改价、补款或退差，客户如需改方案须重新报价下单。

**退款边界**：
- 审核前：用户或平台可发起全额退款，仅限pending_review且reviewed_at为空、实付金额已确认；先原子占用订单进入refunding，再异步调用微信退款。
- 审核不通过：按上述驳回规则自动全额退款，这是审图结果为rejected的专用分支。
- 审核通过后：任何角色均不得发起退款或退差，包括待派单、生产、发货、签收、完成及售后阶段；售后仍可联系平台处理质量/补打等问题，不开放退款通道。
- 退款金额由服务端取原订单完整实付金额（含已收运费/加急费）；一单一张退款单，失败重试复用原单号并先查询第三方状态，避免重复退钱。
- 审核与退款申请并发时必须锁定同一订单或按version条件更新，仅允许一个动作成功。退款申请先成功则禁止审核；审核通过先成功则退款请求返回业务状态冲突。异常处理不得清空已通过的审核结果来恢复退款资格。

**派单（ready_for_production→dispatched）**：
- 规则辅助列表按材料能力、当日剩余额度、距离及历史准点率排序，运营手动指派；V1不做全自动派单。
- 工厂30分钟未接单告警运营改派；当天达订单15分钟未接单电话提醒（人工SOP）。
- 工厂拒单原因必填，订单回ready_for_production待改派；不退回待审核，也不恢复退款资格。连续拒单3次工厂进入风控名单。

**数据流向**：review / refund-apply / dispatch→统一OrderService状态校验+订单并发锁/version→同事务写审核结果、order_events与退款单（如需）→提交后发送通知或退款任务；外部失败进入重试，不撤销已生效业务边界。

### 5.5 生产与履约（工厂端与平台物流）

- 工厂看板：待接单/生产中/待发货/已完成；展示模型、材料、数量、参数与承诺时间。
- 工厂动作：接单→printing→打印完成及实重回报→qc质检；不合格重打并通知平台，合格进入ready_to_ship。实重不触发补款或退差。
- 模型文件下载凭JWT换取15分钟签名URL，下载写审计日志并明示保密条款。
- 平台物流动作：待发货订单由平台人员在后台确认包裹信息、工厂寄件地址、客户或自提门店收件信息及取件时间→系统调用顺丰下单→记录request_no、顺丰订单号与运单号→顺丰到工厂取件。客户直送与送门店两条路径均由平台叫件，不使用工厂自行下单/手填单号的主流程。
- 寄件下单成功只更新物流单为ordered，订单仍为ready_to_ship；工厂可确认交件，顺丰揽收回调或查询确认后才进入shipped。接口返回未知/超时时先按request_no查询，不能直接另建新单；失败保留原幂等号重试并通知平台。
- 平台取得运单号后订阅快递100轨迹；顺丰寄件/揽收回调与快递100轨迹均校验签名、来源、幂等及状态顺序。具体接口字段与签名按所选顺丰产品的正式接入文档实现。
- 直送客户：物流签收→delivered→客户确认或48小时自动确认→completed。
- 送图文店：快递签收仅表示到店，不代表客户收货；通知客户取件。客户报手机号后4位+取件码，店员按pickup_shop_id权限核销→delivered→客户确认或48小时自动确认→completed。归属商户与自提门店不同的，归属商户看收益订单，自提门店仅见必要的待取件信息，均不得越权查看对方收益。
- 门店停用后不可新增自提订单；既有待取件订单由平台协调交付，永久归属保持不变。

**并发控制**：工厂接单用orders.version；寄件下单用request_no唯一约束及订单+物流路径防重；交件与物流回调幂等，重复通知不能重复推进状态。

### 5.6 图文店端

- 数据概览：今日/本月订单数、成交金额、预估佣金、待自提件数。
- 订单列表：本店归因订单全状态可见（客户手机号脱敏138****5678）；筛选状态/日期/取件码搜索。
- 自提管理：按pickup_shop_id查询到店待提货列表与核销（5.5）；不使用分佣商户shop_id判断取件权限。
- 佣金基数：paid_goods_amount=商品金额−商品优惠，不含运费/加急费；后处理已包含在商品金额中，不重复加计。每单佣金按下单时的commission_rate快照计算，四舍五入到分，无商户的订单无佣金。
- 商户周结：Asia/Shanghai每周日24:00（即下周一00:00）自动生成结算单，结算刚结束的自然周。调度在周一00:00执行时，周期取上周一00:00（含）至本周一00:00（不含），转换为UTC后按completed_at筛选已完成、未结算订单；补跑时一并纳入截止时间前历史漏结订单，未完成/已退款订单不计佣，边界时刻完成的订单进入下一周。
- 结算生成事务锁定对应商户与候选订单，检查全部历史结算明细；每订单只能进入一张商户结算单，同商户同周期只生成一次，定时任务重试不重复计佣。
- 店主确认结算单→平台线下打款→管理员标记paid；周日24:00是结算生成时间，不表示自动打款。争议单disputed人工处理，已入结算的订单不得再次纳入后续周期。工厂货款结算周期沿用单独配置，不用商户周结规则推定。
- 物料中心：专属二维码预览/下载（PNG高清，含店名与「扫码3D打印 当天可取」文案模板）、桌贴/海报模板下载。
- 店员管理：店主可增删本店shop_staff账号。

### 5.7 平台后台（客户信息与订单管理）

- 客户管理：列表（手机号/昵称/类型/归属店/累计消费/最近下单）、详情（订单史、上传史、首次永久绑定商户）、备注与黑名单（封禁需二次确认）。
- 订单管理：全量列表（多条件筛选：状态/店/工厂/交期/日期/单号/手机号）、详情（明细+价格快照+事件时间线+支付退款记录+物流轨迹）、代客操作（付款后审图/派单/未付款取消/未审全额退款；所有入口执行相同退款边界）。
- 图文店管理：入驻录入（自动生成code+小程序码+店主账号初始密码短信下发）、佣金比例配置、停用。
- 工厂管理：入驻、能力矩阵配置（材料×尺寸×日额度×结算价）、准点率统计、停用。
- 价格配置：材料克价/最低消费/系数/运费/加急费/截单时间，全部带生效说明与审计。
- 财务：支付流水对账页（本地vs微信账单差异列表）、退款记录/失败重试、商户周结单生成/打款标记、毛利报表（单均：客户价−工厂结算−佣金−运费补贴）。
- 物流：待发货订单寄件下单、预约工厂上门取件、顺丰受理状态与运单号、取件交接及下单失败查询重试。
- 看板：订单量/成交额趋势、工艺占比、店铺排行、工厂产能利用率、准点率、报价转化漏斗（上传→报价→下单→支付）。
- 异常工作台：pay_confirming超时单、对账不一致单、超时未接单/未发货单、人工报价工单，聚合处理入口。

### 5.8 通知体系

| 事件 | 客户(订阅消息) | 图文店 | 工厂 | 平台 |
|---|---|---|---|---|
| 报价完成(人工) | ✅ | — | — | — |
| 审核通过待生产 | ✅ | — | — | ✅待派单提醒 |
| 支付成功 | ✅ | ✅(Web角标+可选短信) | — | ✅待审核提醒 |
| 派单 | — | — | ✅短信+Web | — |
| 开始打印/质检不合格 | ✅ | — | — | 质检不合格✅ |
| 已发货(含单号) | ✅ | ✅到店提醒 | — | — |
| 到店可取件 | ✅取件码 | ✅待核销 | — | — |
| 未审退款/审图驳回退款结果 | ✅ | — | — | 异常✅ |
| 平台下单成功 / 取件异常 | — | — | ✅取件安排 | ✅异常提醒 |
| 结算单生成 | — | ✅短信 | ✅短信 | — |

订阅消息在下单支付成功页引导一次性订阅（支付/发货/取件3个模板）；发送失败重试3次后记message_logs，关键节点（发货/取件）失败降级短信（P1）。

---

## 6. AI Prompt 设计

本项目V1不含LLM/AI服务调用，本章不适用。模型解析为确定性几何算法，无人工智能依赖。（V2若引入「模型智能摆放/自动支撑优化」再补本章。）

---

## 7. 页面清单与路由

### 7.1 小程序页面（原生pages）

| 页面 | 路径 | 说明 |
|---|---|---|
| 首页 | pages/index/index | 永久归属商户条、上传入口、工艺材料速览、活动位、公告 |
| 上传报价 | pages/quote/quote | 文件列表+参数选择+3D预览+合计栏（核心页） |
| 3D预览 | pages/preview/preview | 全屏预览（旋转/缩放/线框/尺寸） |
| 订单确认 | pages/order-confirm/order-confirm | 收货方式/交期/金额/提交 |
| 支付结果 | pages/pay-result/pay-result | 成功引导订阅消息/失败重试 |
| 订单列表 | pages/orders/orders | tab:全部/待付款/待审核/待生产/生产中/待发货/待收货/已完成/已退款；质检归生产中，已签收待确认归待收货 |
| 订单详情 | pages/order-detail/order-detail | 状态时间线+明细+物流；未付款可取消、未审可全额退款、审核通过后隐藏退款入口并展示原因 |
| 历史模型 | pages/models/models | 上传历史+再次报价 |
| 地址管理 | pages/address/address | 列表/编辑 |
| 门店选择 | pages/shops/shops | 地图/列表选择自提门店，不修改永久归属 |
| 个人中心 | pages/mine/mine | 手机号绑定、客服、协议、发票(P1) |

### 7.2 管理端路由（Vue3，meta.roles控制）

| 路由 | 工作台 | 角色 |
|---|---|---|
| /login, /change-password | 公共 | 全部 |
| /platform/dashboard | 平台 | platform_* |
| /platform/orders, /platform/orders/:id | 平台 | platform_* |
| /platform/review（审核+人工报价工作台） | 平台 | platform_* |
| /platform/dispatch | 平台 | platform_* |
| /platform/customers, /platform/customers/:id | 平台 | platform_* |
| /platform/shops, /platform/factories | 平台 | platform_* |
| /platform/pricing | 平台 | platform_admin |
| /platform/finance（对账/退款记录与异常重试/周结） | 平台 | platform_*(重试/打款仅admin) |
| /platform/shipments（顺丰寄件下单/预约取件/异常） | 平台 | platform_* |
| /platform/staff, /platform/audit | 平台 | platform_admin |
| /shop/dashboard, /shop/orders, /shop/pickup, /shop/commission, /shop/qrcode, /shop/staff | 图文店 | shop_*（staff页仅owner） |
| /factory/dashboard, /factory/production, /factory/shipments, /factory/settlements, /factory/staff | 工厂 | factory_*（staff页仅owner） |

### 7.3 列表页规范

默认分页20条/页（page_size≤100），默认created_at DESC；订单列表支持状态/日期区间/关键词（单号/手机号后4位）筛选；管理端表格列可排序字段白名单：created_at/total_amount/promised_at。

### 7.4 核心用户流程

```
客户: 首次有效扫码永久绑定商户→上传/解析/预览→选材料/数量→报价
     →确认收货方式/交期→提交待支付→支付成功待审核
     →审核通过待生产→生产/物流跟踪→取件或签收→完成
     分支: 审核前申请全额退款；审图驳回自动全额退款；审核通过后不能退款
图文店: 登录→本店归属订单及收益监控→本店自提件核销→每周结算单确认
工厂: 登录→接单→打印/实重回报→质检→待平台叫件→顺丰上门取件/交接确认
平台: 收款后审图→通过派单或驳回退款→生产跟踪→平台顺丰下单→履约监控→周结/打款
```

### 7.5 前端弱网/离线兜底

- 小程序：上传失败单文件重试；下单请求超时自动查一次订单是否已创建（幂等键）再决定重试；订单确认页表单本地暂存（wx.setStorage），恢复后提示续填。
- 管理端：提交类按钮loading防连点；请求失败统一toast+重试；表格查询失败保留上次数据并标注「刷新失败」。

---

## 8. API 接口清单

统一约定：BasePath `/api/v1`；认证 `Authorization: Bearer <JWT>`；响应包 `{code, message, data, trace_id}`（code=0成功，非0见10.3错误码）；分页请求 `page`(默认1)/`page_size`(默认20)/`sort`(默认-created_at)，分页响应 `{items, total, page, page_size}`。金额一律字符串化的两位小数（避免浮点歧义），重量g两位小数，尺寸mm一位小数。

### 8.1 认证与客户

| 方法 | 路径 | 说明 | 角色 |
|---|---|---|---|
| POST | /auth/wx-login | code换openid+JWT | 游客 |
| POST | /auth/wx-phone | 微信手机号授权绑定 | customer |
| POST | /auth/staff-login | 手机号+密码+图形验证码 | 管理端 |
| POST | /auth/staff-password | 修改密码（首登强制） | 管理端 |
| GET | /customers/me | 当前客户信息+归因店 | customer |
| PATCH | /customers/me | 更新类型/公司名，不允许修改归属商户 | customer |
| POST | /shop-bindings | 首次有效扫码建立永久绑定；重复调用返回原绑定 | customer |
| GET | /addresses / POST /addresses | 地址列表/新增 | customer |
| PUT / DELETE | /addresses/{id} | 改/删地址 | customer本人 |

**POST /auth/wx-login** 请求：`{code: string 必填 wx.login返回}`；响应data：`{token: string, expires_in: int秒, customer: {id, nickname, phone_bound: bool, bound_shop: {id,name}|null}, is_new: bool}`
```json
{"code":"0a1b2c...","scene_shop_code":"CD0032"}
→ {"code":0,"data":{"token":"eyJ...","expires_in":7200,
   "customer":{"id":1024,"nickname":"创客小李","phone_bound":true,
   "bound_shop":{"id":32,"name":"川大南门图文"}},"is_new":false}}
```

**POST /auth/staff-login** 请求：`{phone: string必填, password: string必填8-64位, captcha_id: string必填, captcha_code: string必填}`；响应：`{token, role, shop_id|null, factory_id|null, must_change_pwd: bool}`。失败5次锁定15分钟（423语义用400+code=40010）。

### 8.2 文件与解析

| 方法 | 路径 | 说明 | 角色 |
|---|---|---|---|
| POST | /files/upload-token | 获取OSS直传签名 | customer |
| POST | /files | 上传完成登记+触发解析 | customer |
| GET | /files/{id} | 解析状态+metrics+预览URL | customer本人/platform |
| POST | /files/{id}/retry | 解析失败重试 | customer本人 |
| POST | /files/{id}/manual-quote | 转人工报价 | customer本人 |
| GET | /files | 历史上传列表（分页） | customer本人 |

**POST /files/upload-token** 请求：`{filename: string必填≤256, size_bytes: int必填1..104857600, ext: enum必填}`；响应：`{oss_host, form_fields: {key, policy, signature, ...}, file_key, expires_in}`。校验：ext白名单；本会话文件数由前端控制+登记接口二次校验（当日该客户pending+active文件≤60防滥用）。

**POST /files** 请求：`{file_key: string必填, original_name: string必填, sha256: string必填64hex}`；响应：`{file_id, parse_status}`。幂等：同customer+sha256返回已有记录。

**GET /files/{id}** 响应data：
```json
{"file_id":9001,"original_name":"bracket_v3.stl","parse_status":"done",
 "metrics":{"bbox_mm":[120.5,80.0,45.2],"volume_cm3":52.34,"surface_cm2":210.8,
   "is_watertight":true,"min_wall_mm":1.4,"shell_count":1},
 "repair_notes":["已自动修复2处法线反向"],
 "preview_url":"https://oss...glb?Expires=...","preview_expires_in":900}
```

### 8.3 报价

| 方法 | 路径 | 说明 | 角色 |
|---|---|---|---|
| POST | /quotes | 创建报价单（含files批量） | customer |
| GET | /quotes/{id} | 报价单+全部明细 | customer本人/platform |
| PATCH | /quote-items/{id} | 改材料/数量/后处理→重算 | customer本人 |
| POST | /quotes/{id}/batch-update | 批量设置明细参数 | customer本人 |
| POST | /quotes/{id}/refresh | 过期重新计价 | customer本人 |
| GET | /materials | 工艺材料目录（含克价/尺寸上限） | 全部登录 |

**PATCH /quote-items/{id}** 请求：`{material_id?: int, quantity?: int 1..1000, post_process?: 'none'|'polish', if_updated_at: string必填 乐观并发}`；响应：`{est_weight_g:"25.07", unit_price:"5.01", total_price:"5.01", price_snapshot:{...}, updated_at}`。冲突→409。

### 8.4 订单

| 方法 | 路径 | 说明 | 角色 |
|---|---|---|---|
| POST | /orders | 从报价单下单 | customer |
| GET | /orders | 订单列表（自动按角色scope） | 全部登录 |
| GET | /orders/{id} | 详情（明细/事件/物流/支付） | scope内 |
| POST | /orders/{id}/cancel | 仅未付款取消，须查单/关单确认 | customer本人/platform |
| POST | /orders/{id}/confirm | 确认收货 | customer本人 |
| GET | /orders/{id}/shipments | 物流轨迹 | scope内 |
| GET | /shops | 门店列表（自提选店，city过滤） | 全部登录 |

**POST /orders** 请求Schema：

| 字段 | 类型 | 必填 | 校验 |
|---|---|---|---|
| quote_id | int | 是 | 本人active报价单 |
| item_ids | int[] | 是 | ≥1，属于该报价单 |
| delivery_type | enum | 是 | shop_pickup / direct |
| pickup_shop_id | int | delivery_type=shop_pickup时必填 | active自提门店；归属商户shop_id由服务端读取永久绑定，禁止客户端指定 |
| address_id | int | delivery_type=direct时必填 | 本人地址，成都市 |
| delivery_speed | enum | 是 | same_day / next_day |
| remark | string | 否 | ≤512 |
| idempotency_key | string | 是 | UUID，唯一 |

响应：`{order_id, order_no, status:"pending_payment", total_amount:"27.01", promised_at:"2026-11-29T12:00:00Z"}`
```json
{"quote_id":501,"item_ids":[1001,1002],"delivery_type":"shop_pickup","pickup_shop_id":32,
 "delivery_speed":"same_day","remark":"毕设件，请保证表面质量","idempotency_key":"uuid-..."}
→ {"code":0,"data":{"order_id":8001,"order_no":"S20261129000123","status":"pending_payment",
   "goods_amount":"17.01","rush_fee":"10.00","shipping_fee":"0.00","total_amount":"27.01",
   "promised_at":"2026-11-29T12:00:00Z"}}
```

### 8.5 支付与退款

| 方法 | 路径 | 说明 | 角色 |
|---|---|---|---|
| POST | /payments | 创建支付单+微信统一下单 | customer本人 |
| GET | /payments/{payment_no} | 支付状态查询（前端轮询） | customer本人 |
| POST | /payments/wx-notify | 微信支付回调（验签+幂等） | 微信服务器 |
| POST | /refunds/wx-notify | 微信退款回调 | 微信服务器 |
| POST | /orders/{id}/refund-apply | 未审订单申请全额退款；审核通过后拒绝 | customer本人 |
| GET | /refunds | 退款记录 | scope内 |

**POST /payments** 请求：`{order_id: int必填}`；响应：`{payment_no, wx_params:{timeStamp,nonceStr,package,signType,paySign}}`。仅pending_payment可发起，金额=订单服务端固定报价，**绝不信任客户端金额**；支付确认成功进入pending_review，不支持补款类型。

**POST /payments/wx-notify**：微信支付V3加密报文；验签→解密→校验金额与商户单号→幂等（payment_no已success直接返回成功）→事务更新payments/orders、商品实付与佣金快照并进入pending_review→返回`{"code":"SUCCESS"}`。处理失败返回500让微信重试。

### 8.6 图文店端

| 方法 | 路径 | 说明 | 角色 |
|---|---|---|---|
| GET | /shop/dashboard | 本店概览统计 | shop_* |
| GET | /shop/orders | 本店订单（复用scope） | shop_* |
| GET | /shop/pickups / GET /shop/pickups/{id} | 本店自提件列表/必要取件详情（scope_pickups，不返回价格与佣金） | shop_* |
| POST | /shop/orders/{id}/verify-pickup | 按pickup_shop_id校验自提门店并核销取件码 | shop_* |
| GET | /shop/commissions | 佣金明细 | shop_owner |
| GET | /shop/settlements | 结算单列表/详情 | shop_owner |
| POST | /shop/settlements/{id}/confirm | 确认结算单 | shop_owner |

### 8.7 工厂端

| 方法 | 路径 | 说明 | 角色 |
|---|---|---|---|
| GET | /factory/production | 生产看板（四状态分组） | factory_* |
| POST | /factory/orders/{id}/accept | 接单（乐观锁） | factory_* |
| POST | /factory/orders/{id}/reject | 拒单（原因必填） | factory_* |
| POST | /factory/orders/{id}/print-start | 开始打印 | factory_* |
| POST | /factory/orders/{id}/print-done | 完成+实重回报 `{items:[{item_id,actual_weight_g}]}` | factory_* |
| POST | /factory/orders/{id}/qc | 质检 `{result:"pass"\|"fail", note}` | factory_* |
| POST | /factory/orders/{id}/handover | 确认交件 `{shipment_id}`；运单由平台系统生成 | factory_* |

### 8.8 平台后台

| 方法 | 路径 | 说明 | 角色 |
|---|---|---|---|
| GET | /admin/dashboard | 平台看板 | platform_* |
| GET | /admin/customers / GET /admin/customers/{id} | 客户管理 | platform_* |
| POST | /admin/customers/{id}/ban | 封禁/解封 | platform_admin |
| POST | /admin/orders/{id}/review | 已付款订单审图 `{action:"approve"\|"reject", note}`；通过锁定退款，驳回全额退款 | platform_* |
| POST | /admin/orders/{id}/dispatch | 派单 `{factory_id}` | platform_* |
| GET | /admin/dispatch-candidates | 候选工厂排序列表（含额度/距离/准点率） | platform_* |
| POST | /admin/quote-items/{id}/manual-price | 人工报价 `{weight_g,unit_price,note}` | platform_* |
| POST | /admin/shops / PATCH /admin/shops/{id} | 图文店入驻/编辑（含佣金率） | platform_*（佣金率admin） |
| POST | /admin/factories / PATCH /admin/factories/{id} | 工厂入驻/能力配置 | platform_*（结算价admin） |
| PUT | /admin/pricing/{key} | 价格/规则配置（二次密码） | platform_admin |
| GET | /admin/reconciliation | 支付对账差异列表 | platform_* |
| POST | /admin/refunds/{id}/retry | 查询后重试已存在的合法退款单，复用原退款单号 | platform_admin |
| POST | /admin/settlements/generate | 补跑商户周结单（同商户同周期幂等，订单全局防重）或生成单独配置的工厂结算单 | platform_* |
| POST | /admin/settlements/{id}/mark-paid | 打款标记 | platform_admin |

物流接口补充：

| 方法 | 路径 | 说明 | 角色 |
|---|---|---|---|
| GET | /admin/shipments | 平台寄件单与取件/异常列表 | platform_* |
| POST | /admin/orders/{id}/shipments | 待发货订单平台顺丰下单 `{pickup_time, package_info, carrier_product}`，收寄件地址由服务端读取 | platform_* |
| POST | /admin/shipments/{id}/retry | 先查询顺丰受理结果，再按原request_no幂等重试 | platform_* |
| POST | /shipments/sf-notify | 顺丰受理/揽收/物流回调，按产品校验签名并幂等处理 | 顺丰服务器 |

寄件请求先持久化request_no及收寄件快照，再调用外部接口；结果未知时返回处理中并后台查询，不另建运单。工厂交件接口不能自行填写运单号，也不能替代揽收事实推进订单发货状态。

接口数量按上述方法/路径及生成的OpenAPI清单统计，不沿用旧版本固定计数。普通写接口预期响应≤1s（下单≤2s）；外部寄件采用受理/异步查询与幂等重试，超时阈值见第15章。

---

## 9. 高并发/性能方案

### 9.1 峰值流量估算（公式计算）

- 常规业务：日活1000 × 每用户日请求60次（含轮询）/ 86400 × 峰值系数5 ≈ **3.5 QPS**。
- 集中场景：高校毕设季/开学季，假设200人在1小时内集中上传报价，每人3文件 → 600个解析任务/小时 ≈ 0.17任务/秒；上传确认与轮询接口 ≈ 600×30次轮询/3600s ≈ **5 QPS**。
- 结论：API层峰值<10 QPS，2个FastAPI实例余量充足；**真正瓶颈是CPU密集的解析Worker**。

### 9.2 并发承载分析表

| 操作 | 同时人数/量 | 处理方式 | 响应时间目标 | 结论 |
|---|---|---|---|---|
| 登录/浏览/列表 | 50 | 同步+Redis缓存 | P95≤300ms | 2×api实例足够 |
| 文件直传OSS | 30并发上传 | 客户端直传，不占应用带宽 | 取决于用户网络 | OSS无瓶颈 |
| 模型解析 | 峰值600任务/小时 | Celery parse队列，4进程×并发1 | ≤20MB文件P95≤10s | 4核Worker吞吐≈720任务/小时（按20s/任务保守值），够用；毕设季可临时加Worker |
| 改参数重算价 | 20 | 纯算术同步 | ≤300ms | 无压力 |
| 下单事务 | 5 | DB事务+幂等键 | ≤2s | 无压力 |
| 支付回调 | 微信重试峰值 | 幂等+行锁 | ≤500ms | 无压力 |
| 看板统计 | 10 | 预聚合（每小时物化）+缓存5min | ≤1s | 不扫全表 |

### 9.3–9.4 缓存策略与防护

| 数据 | key | TTL | 失效 |
|---|---|---|---|
| 材料目录 | materials:active | 10min+随机0–120s | 后台改价主动删 |
| 价格配置 | pricing:all | 5min+随机 | 改配置主动删 |
| 门店列表 | shops:city:cd | 30min | 店状态变更删 |
| 看板统计 | dash:* | 5min | 自然过期 |
| 工厂当日额度 | quota:{factory}:{date} | 当日24点 | Redis DECRBY+DB对账 |

防护：穿透→不存在资源缓存空值60s；击穿→材料/配置重建加Redis互斥锁（SETNX 3s）；雪崩→TTL加随机偏移。

### 9.5 异步队列配置

| 队列 | Worker并发 | 软/硬超时 | 重试 | 说明 |
|---|---|---|---|---|
| parse | 4进程×1（CPU密集） | 100s/120s | 不自动重试（失败交用户/人工） | prefetch_multiplier=1, acks_late=True |
| notify | 2 | 10s/15s | 3次固定2s | 订阅消息/短信 |
| recon | 1 | 60s/90s | 5次指数退避 | 查单/对账/寄件下单查询重试/物流订阅/商户周结 |

### 9.6–9.9 连接池/限流/锁/幂等

- DB池：每api实例 pool_size=10, max_overflow=10, pool_pre_ping=True；Worker pool_size=4。
- 限流：Nginx单IP 30r/s（burst 60）；应用层单客户上传登记10次/分钟、下单5次/分钟、staff登录5次/分钟。
- 乐观锁：orders.version（状态流转/接单）、factories.version、quote_items.if_updated_at。悲观行锁：支付回调 `SELECT ... FOR UPDATE` payments行。
- 幂等清单：下单（idempotency_key唯一）、上传登记（customer+sha256）、支付回调（payment_no状态机）、退款回调（refund_no）、结算生成（party+period唯一且订单跨周期防重）、永久绑定（customer唯一）、寄件下单（request_no及order+leg唯一）、核销（订单状态机天然幂等）。

---

## 10. 安全设计方案

### 10.1 五层防护

**网络层**：全站HTTPS（HTTP 301）；HSTS/X-Content-Type-Options/X-Frame-Options安全头；server_tokens off；安全组仅开80/443/SSH(非22端口)，PG/Redis不对外；Nginx IP限流；上线前DNS TTL调300s。小程序request/uploadFile/downloadFile合法域名仅配置API域名与OSS域名。

**应用层**：
- JWT：HS256，客户token 2h+静默续期，管理端8h；密钥环境变量，支持双密钥轮换（24h过渡）。
- RBAC+数据范围：见第3章，服务层强制scope；每个写接口校验资源归属。
- SQL注入：SQLAlchemy参数化，禁止字符串拼接SQL。
- XSS：Vue默认转义；富文本不存在；后端对remark等输入过滤控制字符。
- CORS白名单：仅管理端域名；小程序无CORS概念但校验Referer不依赖。
- 参数校验：Pydantic v2全接口强校验。
- 上传校验：扩展名白名单+OSS policy限大小+服务端魔数校验+文件名UUID重写（原名仅元数据）；模型文件不做图片式内容执行风险，但禁止任何服务端「执行」用户上传内容。
- 生产关闭 /docs /redoc /openapi.json。
- staff登录：图形验证码+失败5次锁15分钟；首登强制改密。
- 防重放：支付回调验签+时间戳；内部接口JWT短有效期即可。
- 模型知识产权：OSS私有读，全部走15分钟签名URL；工厂下载写审计；页面明示保密协议。

**数据层**：bcrypt(cost=12)存密码；密钥全环境变量；PG强密码+非默认端口；每日2:00全量备份+每小时WAL归档，备份加密后异地（OSS另一区域）；客户手机号展示脱敏；audit_logs记录全部敏感操作；备份文件AES-256加密。

**运维层**：SSH密钥登录禁密码；fail2ban；容器非root USER；每月pip-audit/npm audit；生产错误响应不含堆栈；基础镜像固定版本（python:3.11.9-slim / node:20.12-alpine / postgres:16.2）。

**密钥生命周期**：SSL自动续期+到期30/7/1天告警；JWT双密钥轮换；微信APIv3密钥/OSS AK支持.env热替换重启；数据库密码轮换走「改密→更新.env→滚动重启」。

### 10.2 API错误码

| HTTP | code | 含义 | 前端处理 |
|---|---|---|---|
| 200 | 0 | 成功 | — |
| 400 | 40001 | 参数错误 | 字段提示 |
| 400 | 40010 | 登录失败/锁定 | 提示剩余次数或锁定时间 |
| 401 | 40100 | 未认证/过期 | 小程序静默重登；管理端跳登录 |
| 403 | 40300 | 无权限 | 提示无权限 |
| 404 | 40400 | 不存在（含scope过滤后） | 提示未找到 |
| 409 | 40900 | 乐观锁/状态冲突 | 「数据已更新，请刷新」 |
| 409 | 40901 | 幂等重复 | 返回原结果 |
| 422 | 42200 | 校验失败 | 展示详情 |
| 429 | 42900 | 过频 | 稍后重试 |
| 500 | 50000 | 服务器错误 | 通用提示+trace_id |
| 503 | 50300 | 降级/熔断中 | 稍后重试或人工通道 |

### 10.3 日志规范

JSON结构化：`{timestamp, level, trace_id, user_id, action, duration_ms, status, ip, error_detail}`；入口生成trace_id全链路透传，响应头X-Request-ID返回。分级：DEBUG生产关闭/INFO业务/WARN重试与配额/ERROR功能失败/CRITICAL系统故障。脱敏：手机号138****5678；禁止输出密码/Token/APIv3密钥/身份证号。保留：INFO 30天/ERROR 90天/CRITICAL 180天；单文件100MB轮转。必记：登录、权限拒绝、数据增删改、外部API调用与失败、支付全事件、定时任务、熔断状态变更。

---

## 11. 移动端适配策略

- 小程序：rpx布局，iPhone SE～Pro Max与主流安卓适配；3D预览canvas在低端机降级为静态截图+尺寸卡（三角面>3万自动抽稀）。
- 管理端：响应式断点768px/1200px；图文店端高频页（核销/订单）优先手机布局（店主多用手机浏览器）；表格在<768px转卡片列表。浏览器兼容：Chrome/Edge/Safari近两个大版本，微信内置浏览器。

---

## 12. 开发规约与已知陷阱（动手前必读）

### 12.1 类型统一

- 时间：DB一律TIMESTAMPTZ；Python一律aware UTC（`datetime.now(timezone.utc)`）；前端展示转Asia/Shanghai；**禁止naive时间**。
- 主键：全部BIGINT identity；对外暴露id即可（无UUID主键混用）。
- 金额：DB NUMERIC；Python Decimal；API字符串两位小数；前端展示用字符串，计算用分为单位整数。**禁止float参与金额运算**。
- 枚举：全部小写下划线，前后端一致（状态值以4.2 CHECK为准）。
- 空值：DB NULL↔Python None↔JSON null；前端空字符串仅用于表单输入初始值。

### 12.2 框架组合兼容性（第一天smoke test验证）

- SQLAlchemy 2.0 async：禁止lazy loading，关联查询显式selectinload/joinedload；AsyncSession不可跨协程共享。
- Pydantic v2：`from_attributes=True`（不是orm_mode）；validator→field_validator。
- Alembic异步：env.py用`run_async_migrations`模板。
- Celery+asyncio：任务函数内用`asyncio.run()`包异步逻辑，或DB操作走同步psycopg连接（Worker独立同步engine，避免事件循环冲突）——**本项目Worker统一用同步SQLAlchemy engine（psycopg 3.1.18），api用async engine**。
- pythonocc-core只能conda装（conda-forge），Docker镜像用micromamba基础层；与pip依赖分层安装。
- pytest-asyncio≥0.23：显式`asyncio_mode="auto"`。

### 12.3 外键依赖与操作顺序

拓扑（正序建/插）：customers, shops, factories, materials → staff, addresses, shop_bindings, factory_capabilities, pricing_configs, model_files → quotes → quote_items → orders → order_items, order_events, payments → refunds, shipments, settlements, audit_logs, message_logs。
种子插入按正序；测试清理按逆序。级联策略：明细类CASCADE（quote_items/order_events随父删）；业务凭证RESTRICT（orders/payments/model_files禁止物理删除，一律状态标记）；永久绑定及订单归属使用RESTRICT（shop_bindings、orders.shop_id/pickup_shop_id）；客户/商户不物理删除；工厂关联保留原有SET NULL策略。

### 12.4 全局副作用与测试隔离

- Redis：测试用db=1（开发db=0），autouse fixture每测试后FLUSHDB。
- DB：独立测试库sulyin_test；fixture用事务回滚（嵌套SAVEPOINT）或按FK逆序DELETE。
- 文件：测试OSS用本地MinIO或moto mock；临时目录fixture自动清理。
- 环境变量：monkeypatch自动恢复。
- **conftest.py的这些fixture必须在写第一个测试前完成。**

### 12.5 本地与生产差异对照

| 维度 | 本地 | 生产 | 踩坑 |
|---|---|---|---|
| PG | 16.2(docker) | 16.2(docker) | 保持一致 |
| Python | 3.11.9 | 3.11.9 | 保持一致 |
| OS | macOS/Win | Linux | 路径大小写敏感 |
| 时区 | 本地 | 容器UTC | 统一aware UTC后无差 |
| 文件 | MinIO | OSS | endpoint从env读，禁止硬编码 |
| 网络 | localhost | 服务名db/redis | Docker内禁止localhost |
| 微信 | 测试号/沙箱 | 正式小程序+商户号 | 回调域名必须HTTPS备案 |

### 12.6 事务边界

下单（orders+items+events+quote状态）单事务；支付回调（payments+orders+events）单事务+行锁；结算生成（settlements+明细快照）单事务并锁定商户与候选订单、检查历史明细防止跨周期重复结算；解析回写与OSS上传非事务——先传OSS成功再写DB，DB失败留孤儿文件由日清理任务回收。

---

## 13. 测试策略

- **第一天**：跑通最小异步测试（pytest+asyncpg+Redis db1）验证框架组合；跑通trimesh加载样例STL与pythonocc加载样例STEP的smoke脚本。
- 测试数据：factory_boy工厂（customer/shop/factory/material/quote/order）；清理fixture见12.4。
- 后端核心用例（≥40个）：
  - 认证：wx-login新用户/老用户；staff登录失败锁定；首登改密拦截
  - 权限：shop A查shop B订单→404；factory查客户手机号→字段不存在；customer改他人quote-item→404
  - 报价：已知体积STL估重与公式一致（精确到0.01g）；最低消费触发；改克价后旧快照不变；报价过期refresh
  - 上传：超100MB拒绝；第21个文件拒绝；魔数不符拒绝；sha256幂等
  - 下单：幂等键重复返回同单；当天达12:00后置灰；金额服务端重算（篡改客户端金额无效）
  - 支付：回调重复通知只入账一次；金额不符拒收；paying超时查单流转；一单两支付单只有一笔success
  - 绑定：首次扫码永久生效；重复扫码/扫其他店码/无scene/商户停用均不改归属；并发首次绑定仅成功一次；自提换店不改变分佣商户
  - 状态机：支付成功只能先到pending_review；审核通过才可派单；未审可全额退款，审图驳回自动全额退款；审核通过后的退款/退差/取消请求全部拒绝；审核与退款并发仅一者成功；工厂拒单不恢复退款资格
  - 物流：平台下单生成运单，超时查询后按原幂等号重试；工厂不能自行填单号；预约成功不等于已发货；揽收回调幂等；自提到店签收不能直接当客户收货
  - 结算：基数为商品实付（扣商品优惠，不含运费/加急）；比例按订单快照；北京时间周日24:00边界；仅已完成未结算订单入账；退款订单不计佣；同周期重试及跨周期补跑均不重复计佣
- 前端验收：小程序核心链路（上传→报价→下单→支付→查进度）真机通过；管理端三工作台路由守卫与越权URL直访测试。
- 压测：locust模拟50并发用户混合场景（浏览70%/上传20%/下单10%），标准：API P95≤500ms、错误率<0.1%；解析队列600任务/小时无积压增长。

---

## 14. CI/CD 与部署方案

### 14.1 仓库结构：Monorepo（见21章目录）

### 14.2 Docker Compose（生产，完整）

```yaml
version: "3.9"
services:
  db:
    image: postgres:16.2
    restart: always
    environment:
      POSTGRES_DB: ${PG_DB}
      POSTGRES_USER: ${PG_USER}
      POSTGRES_PASSWORD: ${PG_PASSWORD}
    volumes: [pgdata:/var/lib/postgresql/data]
    healthcheck:
      test: ["CMD-SHELL", "pg_isready -U ${PG_USER}"]
      interval: 5s
      retries: 10
  redis:
    image: redis:7.2-alpine
    restart: always
    command: redis-server --requirepass ${REDIS_PASSWORD} --appendonly yes
    volumes: [redisdata:/data]
    healthcheck:
      test: ["CMD", "redis-cli", "-a", "${REDIS_PASSWORD}", "ping"]
      interval: 5s
      retries: 10
  api:
    build: ./server
    restart: always
    env_file: .env
    command: uvicorn app.main:app --host 0.0.0.0 --port 8000 --workers 2
    depends_on:
      db: {condition: service_healthy}
      redis: {condition: service_healthy}
    healthcheck:
      test: ["CMD", "python", "-c", "import urllib.request;urllib.request.urlopen('http://localhost:8000/healthz')"]
      interval: 10s
      retries: 5
    deploy: {replicas: 2}
  worker-parse:
    build: ./server
    restart: always
    env_file: .env
    command: celery -A app.worker.celery_app worker -Q parse -c 4 --prefetch-multiplier=1
    depends_on:
      db: {condition: service_healthy}
      redis: {condition: service_healthy}
  worker-notify:
    build: ./server
    restart: always
    env_file: .env
    command: celery -A app.worker.celery_app worker -Q notify -c 2
    depends_on:
      redis: {condition: service_healthy}
  worker-recon:
    build: ./server
    restart: always
    env_file: .env
    command: celery -A app.worker.celery_app worker -Q recon -c 1
    depends_on:
      redis: {condition: service_healthy}
  beat:
    build: ./server
    restart: always
    env_file: .env
    command: celery -A app.worker.celery_app beat
    depends_on:
      redis: {condition: service_healthy}
  nginx:
    image: nginx:1.25-alpine
    restart: always
    ports: ["80:80", "443:443"]
    volumes:
      - ./deploy/nginx.conf:/etc/nginx/conf.d/default.conf:ro
      - ./deploy/certs:/etc/nginx/certs:ro
      - ./admin-web/dist:/usr/share/nginx/html/admin:ro
    depends_on: [api]
volumes:
  pgdata:
  redisdata:
```

### 14.3 自动部署

GitHub Actions：push main → lint+pytest → 构建镜像推私有registry → SSH到服务器 `docker compose pull && docker compose up -d` → 跑smoke（/healthz+登录+样例解析）→ 失败自动回滚上一镜像tag。小程序CI：miniprogram-ci上传体验版，人工提审。管理端：vite build产物随nginx镜像/挂载发布。

### 14.4 本地开发

```bash
git clone <repo> && cd sulyin
cp .env.example .env   # 填微信/OSS沙箱配置
docker compose -f docker-compose.dev.yml up -d db redis minio
cd server && micromamba create -f environment.yml && pip install -r requirements.txt
alembic upgrade head && python scripts/seed.py
uvicorn app.main:app --reload
cd ../admin-web && npm ci && npm run dev
# 小程序: 微信开发者工具导入 miniprogram/ 目录
```

### 14.5 多环境

| 变量 | Dev | Staging | Prod |
|---|---|---|---|
| PG_DB | sulyin_dev | sulyin_stg | sulyin |
| OSS_BUCKET | sulyin-dev | sulyin-stg | sulyin-prod |
| WXPAY环境 | 沙箱/测试号 | 沙箱 | 正式商户号 |
| LOG_LEVEL | DEBUG | INFO | INFO |
| 审核策略 | 支付后人工审图 | 支付后人工审图 | 支付后人工审图；禁止免审 |

---

## 15. 架构韧性设计

### 15.1 单点故障识别

| 组件 | 单点? | V1接受? | V2消除 |
|---|---|---|---|
| Nginx | 是 | 是（restart always） | SLB+双Nginx |
| api | 否（2实例） | — | — |
| PostgreSQL | 是 | 是（备份+WAL） | 主从热备 |
| Redis | 是 | 是（AOF） | 哨兵 |
| worker-parse | 半（挂则报价停） | 是（人工通道兜底） | 多机Worker |
| OSS/微信/快递100 | 外部 | 依赖SLA | 备选见17章 |

### 15.2 故障影响矩阵

| 故障 | 完全不可用 | 降级可用 | 不受影响 |
|---|---|---|---|
| PG | 下单/支付/登录 | 静态页 | 已预览模型的本地查看 |
| Redis | 队列投递/缓存 | 直查DB（限流保护） | — |
| worker-parse | 自动报价 | 人工报价通道 | 已有报价下单/支付/生产 |
| OSS | 上传/预览/下载 | 已有报价可下单（无预览） | 订单管理 |
| 微信支付 | 在线支付 | 线下转账+人工录入（应急SOP） | 生产/发货 |
| 快递100 | 轨迹自动更新 | 展示系统取得的顺丰单号+官网查询链接 | 平台寄件下单/取件 |
| 顺丰寄件接口 | 新寄件单受理/预约 | 保留待发货订单，查询原请求并通知运营，恢复后原幂等号重试 | 已支付审图/生产；已有运单展示 |
| 短信 | 通知兜底 | 订阅消息/Web角标 | 主流程 |

### 15.3 RTO/RPO

RTO=1小时（面向公众交易系统）；RPO=1小时（每小时WAL归档）。Docker restart always+healthcheck自动拉起；DB恢复走最近全量+WAL重放演练（每季度一次）。

### 15.4 熔断器

外部调用（微信/顺丰寄件/快递100/短信/OSS）统一装饰器：连续5次失败或30s失败率>50%→OPEN 30s→HALF-OPEN试探1次。熔断期间：支付→提示稍后重试；顺丰寄件→保留原请求并提示待恢复，先查单再幂等重试；物流订阅→延迟队列补订；短信→记失败待补发。

### 15.5 优雅降级层级

| 级别 | 触发 | 用户可用 | 提示 |
|---|---|---|---|
| L0 | 正常 | 全部 | — |
| L1 | parse队列积压/微信通知失败 | 主流程正常，报价转人工/通知延迟 | 「自动报价繁忙，可转人工（2h内回复）」 |
| L2 | DB只读/Redis挂 | 只读查询 | 「系统维护中，暂无法提交」 |
| L3 | api全挂 | Nginx静态维护页 | 「紧急维护，预计X点恢复+客服电话」 |
| L4 | 服务器不可达 | 无 | 图文店微信群公告+电话（人工预案） |

### 15.6 超时分级

普通API 3s；解析任务120s（前端进度提示）；上传60s/文件（进度条+重试）；支付等待5min（倒计时+可取消）；导出转后台任务。

### 15.7 Fallback清单

| 依赖 | Fallback | 用户感知 |
|---|---|---|
| 3D预览glb | 尺寸信息卡 | 「预览暂不可用」 |
| 快递轨迹 | 单号+官网链接 | 可复制单号自查 |
| 材料目录缓存 | DB直查 | 无感 |
| 配置读取 | 代码内默认值（与种子一致） | 无感 |
| 订阅消息 | 短信（P1）/Web内消息 | 延迟 |

---

## 16. 跨系统状态一致性

### 16.1 订单状态机（唯一合法流转表）

```
pending_payment ──发起支付──→ paying
{pending_payment,paying} ──取消/超时查单──→ pay_confirming
paying ──回调/查单确认成功──→ pending_review
pay_confirming ──确认已支付──→ pending_review
pay_confirming ──确认未支付并关单，取消/超时──→ cancelled
pay_confirming ──确认未支付，允许继续付款──→ pending_payment
pending_review ──人工审核通过，记录approved及reviewed_at──→ ready_for_production
pending_review ──人工审核驳回，记录rejected及reviewed_at，创建全额退款──→ refunding
pending_review ──审核前申请全额退款，原子锁定退款资格──→ refunding
ready_for_production ──派单──→ dispatched
dispatched ──工厂接单确认──→ dispatched(已确认)
dispatched ──拒单/改派──→ ready_for_production
dispatched(已确认) ──开始打印──→ printing
printing ──完成/实重回报──→ qc
qc ──不通过──→ printing(重打，事件记录)
qc ──通过──→ ready_to_ship
ready_to_ship ──平台下单顺丰/预约取件──→ ready_to_ship(物流单ordered)
ready_to_ship ──确认顺丰已揽收──→ shipped
shipped ──直送签收/自提客户核销──→ delivered
delivered ──确认收货或48小时──→ completed
refunding ──微信退款成功──→ refunded
refunding ──退款失败/结果未知──→ refunding(查询原单并重试，不恢复审图)
任意 ──系统数据异常──→ abnormal(记录原状态及审核结果，人工处理后仅回原合法状态)
```

铁律：所有流转经统一transition函数校验合法边、review_result/reviewed_at及version/并发锁并写order_events，禁止散落UPDATE status。只有待审核且未作决定的用户退款、审图驳回退款两条业务路径能进入refunding；审核通过后任何阶段不得取消退款、退差或通过异常处理重置审核结果。未付款取消必须查单/关单确认；晚到的成功支付按未审已付款订单对账处理，不得遗漏退款前资格校验。送店物流签收只标记到店，须客户核销才可进入delivered。

### 16.2 支付三层保障

1. 回调确认：验签+幂等（16.1）。
2. 主动查询：发起支付后30s/1min/3min各查一次微信查单API（recon队列）。
3. 定时对账：每日3:00拉取前一日微信交易账单，与payments逐笔比对；差异进对账工作台+P1告警。退款同样三层（回调+查询+账单）。

### 16.3 不一致处理

金额不符/单边账→冻结订单流转（abnormal，保留原状态与审核结果）→人工对账→修正支付记录或恢复原合法状态，全程审计。业务退款仍仅允许审核前或审核驳回两条路径；不得以对账/异常处理绕过审核通过后不能退款的限制。

---

## 17. 第三方服务风险管理

| 服务 | 用途 | 配额/限制 | 费用 | 冷启动风险与预热 |
|---|---|---|---|---|
| 微信小程序+订阅消息 | 载体/通知 | 订阅消息需用户授权，一次性模板 | 认证¥300/年 | 提前2周注册认证；类目选「工具>办公/效率」+「商家自营」按实际；支付需商户号，提前3周申请 |
| 微信支付V3 | 收款 | 新商户号默认限额（以商户平台实际为准） | 费率约0.6% | **上线前4周申请商户号**；首月小额真实交易养号；申请提额 |
| 阿里云OSS | 模型存储 | 按量 | ~¥0.12/GB/月+流量 | 提前实名+充值；配置防盗链 |
| 快递100 | 轨迹 | 订阅按单计费 | 约¥0.06–0.1/单（以官网报价为准） | 提前开户充值；测试企业编码 |
| 顺丰寄件/取件 | 平台下单、工厂上门取件及配送 | 产品准入、城市与取件区域限制 | 按产品议价 | V1/P0完成正式API接入；上线前验证下单、重复请求、预约取件、超时查单、揽收回调及成都绕城内时效 |
| 阿里云短信 | 验证码/告警 | 签名模板审核1–2天 | ~¥0.045/条 | 提前申请签名「速立印」 |

费用预警：OSS月账单>¥200告警；短信日发>500条告警；微信费率异常对账发现。备选：OSS→腾讯COS（迁移脚本预留）；快递100→快递鸟；短信→腾讯云。

---

## 18. 事故响应流程

分级：P0全站不可用/资损/数据泄露（15min响应/1h恢复）；P1支付/登录/报价不可用（30min/4h）；P2通知/统计/导出异常（2h/24h）；P3体验问题（下个工作日）。
升级路径：值班运维→30min未解决→技术负责人→资损或P0→业务负责人。
人工应急：支付不可用→图文店线下收款登记（Excel模板）+恢复后补录；系统全挂→图文店微信群接单，电话通知工厂，恢复后补单；每店发放应急联络卡。
用户沟通：维护公告/恢复公告模板（含影响范围/预计恢复/客服电话）；渠道：小程序公告位+图文店微信群。
复盘：P0/P1事故48h内出复盘（时间线/5Whys/改进措施/责任人）。

---

## 19. 开发里程碑（8周）

| 周 | 交付物 |
|---|---|
| W1 | 仓库/CI/Compose骨架；smoke test；全部DDL迁移+种子；认证与RBAC |
| W2 | OSS直传+解析Worker（stl/obj/3mf）+估重计价引擎+单测 |
| W3 | STEP解析+预览glb+小程序上传/预览/报价页 |
| W4 | 下单/先支付后审图状态机/微信支付+三层对账；未审及驳回全额退款；小程序订单/支付页 |
| W5 | 平台后台：审核/派单/客户/店铺/工厂/价格配置 |
| W6 | 工厂端+图文店端全功能；平台顺丰下单/预约取件/回调/查询重试；物流订阅；核销 |
| W7 | 商户周结/商品实付佣金/财务/看板/审计；订阅消息；异常工作台 |
| W8 | 压测/安全自查/走查扫雷修复；商户号验证；灰度上线（3家店试点） |

推荐模式：单Claude Code Agent按里程碑顺序执行，W5–W6管理端可并行第二Agent（接口契约以第8章为准）。

---

## 20. 环境变量与配置

```bash
# .env.example（提交Git；真实.env不入库，.gitignore必含.env）
APP_ENV=dev                      # dev|staging|prod
LOG_LEVEL=INFO
SECRET_KEY=                      # JWT密钥，openssl rand -hex 32
SECRET_KEY_OLD=                  # 轮换过渡期旧密钥
PG_HOST=db
PG_PORT=5432
PG_DB=sulyin
PG_USER=sulyin
PG_PASSWORD=
REDIS_URL=redis://:PASSWORD@redis:6379/0
OSS_ENDPOINT=oss-cn-chengdu.aliyuncs.com
OSS_BUCKET=sulyin-prod
OSS_ACCESS_KEY_ID=
OSS_ACCESS_KEY_SECRET=
WX_APPID=
WX_SECRET=
WXPAY_MCHID=
WXPAY_API_V3_KEY=
WXPAY_CERT_SERIAL=
WXPAY_PRIVATE_KEY_PATH=/run/secrets/wxpay_key.pem
WXPAY_NOTIFY_URL=https://api.sulyin.cn/api/v1/payments/wx-notify
KUAIDI100_KEY=
KUAIDI100_CUSTOMER=
SF_API_BASE_URL=                  # 所选顺丰产品正式/测试环境地址
SF_APP_ID=                        # 具体鉴权字段按对应产品接入文档映射
SF_APP_SECRET=
SF_CUSTOMER_CODE=
SF_NOTIFY_URL=https://api.sulyin.cn/api/v1/shipments/sf-notify
SHOP_SETTLEMENT_TIMEZONE=Asia/Shanghai
SHOP_SETTLEMENT_CRON=0 0 * * 1    # 北京时间周一00:00，即周日24:00
SMS_ACCESS_KEY_ID=
SMS_ACCESS_KEY_SECRET=
SMS_SIGN_NAME=速立印
ADMIN_BASE_URL=https://admin.sulyin.cn
CORS_ORIGINS=https://admin.sulyin.cn
```

周结任务必须显式采用SHOP_SETTLEMENT_TIMEZONE执行；启动时校验上述时区和cron与已确认规则一致，不能因容器默认UTC而改成UTC周一00:00。

运行时可调（pricing_configs表，免重启）：价格系数/商户分佣比例（仅影响后续订单）/截单时间/运费/上传限制。商户绑定永久有效，周结时刻固定为北京时间周日24:00，不提供绑定过期、改绑、审核后补退差或其他结算周期开关。
特性开关：same_day_enabled（当天达总开关）、manual_quote_banner（白名单格式人工报价通道横幅）、coupon_enabled（P1）。自动几何检查不替代支付后的人工审图，不提供免审开关。

---

## 21. 项目目录结构

```
sulyin/
├── CLAUDE.md
├── docs/PRD.md                      # 本文档
├── docker-compose.yml / docker-compose.dev.yml
├── .env.example
├── deploy/nginx.conf  deploy/certs/
├── server/
│   ├── Dockerfile  environment.yml  requirements.txt
│   ├── alembic.ini  migrations/versions/
│   ├── app/
│   │   ├── main.py                  # FastAPI入口+中间件(trace_id/日志/限流)
│   │   ├── core/config.py security.py errors.py logging.py
│   │   ├── db/session.py base.py
│   │   ├── models/                  # 22张表ORM，每表一文件
│   │   ├── schemas/                 # Pydantic请求响应
│   │   ├── api/v1/                  # auth files quotes orders payments shop factory admin
│   │   ├── services/                # auth/file/quote/order/payment/settlement/notify/scope
│   │   ├── services/statemachine.py # 唯一状态流转入口
│   │   ├── worker/celery_app.py tasks_parse.py tasks_notify.py tasks_recon.py
│   │   ├── parsing/loader.py repair.py metrics.py weight.py preview.py step.py
│   │   └── integrations/oss.py wxpay.py wxmsg.py kuaidi100.py sf_shipping.py sms.py breaker.py
│   ├── scripts/seed.py backup.sh restore.sh reconcile_daily.py
│   └── tests/conftest.py factories.py test_auth.py test_quote.py test_order.py
│       test_payment.py test_scope.py test_statemachine.py test_settlement.py
├── admin-web/
│   ├── package.json vite.config.ts
│   └── src/main.ts router/index.ts stores/auth.ts api/*.ts
│       views/login/ platform/{dashboard,orders,review,dispatch,customers,shops,
│       factories,pricing,finance,shipments,staff,audit}/ shop/{dashboard,orders,pickup,
│       commission,qrcode,staff}/ factory/{dashboard,production,shipments,
│       settlements,staff}/ components/{ModelViewer,OrderTimeline,StatusTag}/
└── miniprogram/
    ├── project.config.json app.ts app.wxss theme.wxss
    ├── utils/request.ts auth.ts upload.ts
    ├── pages/{index,quote,preview,order-confirm,pay-result,orders,order-detail,
    │   models,address,shops,mine}/
    └── components/{file-card,price-panel,material-picker,delivery-picker,
        order-card,shop-bar}/
```

---

## 22. 第三方依赖清单（锁定版本）

**server/requirements.txt**：
```
fastapi==0.110.0
uvicorn==0.29.0
pydantic==2.6.4
sqlalchemy==2.0.29
alembic==1.13.1
asyncpg==0.29.0
psycopg[binary]==3.1.18
celery==5.3.6
redis==5.0.3
oss2==2.18.4
wechatpayv3==1.2.43
alibabacloud_dysmsapi20170525==2.0.24
trimesh==4.3.2
numpy==1.26.4
pygltflib==1.16.2
networkx==3.3
scipy==1.13.0
bcrypt==4.1.2
pyjwt==2.8.0
httpx==0.27.0
python-multipart==0.0.9
structlog==24.1.0
pytest==8.1.1
pytest-asyncio==0.23.6
factory-boy==3.3.0
locust==2.24.1
```
**特殊安装**：pythonocc-core==7.7.2 仅conda-forge（environment.yml声明，Docker用micromamba层）；trimesh的3mf/修复依赖 networkx/scipy 已列出。
**admin-web package.json核心**：vue 3.4.21 / element-plus 2.7.0 / pinia 2.1.7 / vue-router 4.3.0 / axios 1.6.8 / three 0.163.0 / echarts 5.5.0 / vite 5.2.8 / typescript 5.4.5。
**miniprogram**：threejs-miniprogram 0.0.8（npm构建）。
EOL关注：Python 3.11安全支持至2027-10；PG16至2028-11；Node 20 LTS至2026-04（届时升22 LTS）。

---

## 23. 生产环境运维手册

- 日常：`docker compose logs -f api --tail 200`；重启单服务`docker compose restart worker-parse`；备份`bash scripts/backup.sh`（每日2:00 cron，pg_dump全量+WAL每小时，加密上传异地OSS）。
- 排查：打不开→nginx状态/证书/安全组；慢→`pg_stat_statements`Top10+Redis命中率；报价停→parse队列深度`celery -A app.worker.celery_app inspect active`+Worker日志；支付异常→对账工作台+微信商户平台。
- 恢复：`bash scripts/restore.sh <备份文件>`（先恢复到临时库验证再切换）。
- 更新回滚：镜像tag部署，回滚`docker compose pull`上一tag+`up -d`；DB迁移回滚用alembic downgrade（上线前在staging演练）。
- 维护：每周`VACUUM ANALYZE`核心表；磁盘80%告警+自动清理30天前日志与临时文件；证书自动续期每月验证；记录核心API P50/P95基线（登录150/300ms，报价重算100/300ms，下单500/2000ms）每月对比。

---

## 24. 成本估算表

| 项 | 规格 | 月成本(¥) |
|---|---|---|
| 应用服务器 | 阿里云4C8G ×1（api+nginx+redis+beat） | ~300 |
| 解析Worker服务器 | 4C8G ×1（CPU密集，可竞价实例） | ~250 |
| PostgreSQL | 同机Docker（V1）；云RDS基础版可选 | 0（RDS则+260） |
| OSS+流量 | 100GB存储+下行流量 | ~50 |
| 短信 | 2000条 | ~90 |
| 快递100 | 6000单查询 | ~400 |
| 域名+SSL | .cn域名+免费证书 | ~5 |
| 小程序认证 | ¥300/年摊 | 25 |
| 微信支付手续费 | 月流水¥6万×0.6% | ~360（随流水变动） |
| **合计** | | **~1480/月**（不含人力/配送履约成本） |

V1一次性：小程序认证300、商户号开通0、压测/杂项500 ≈ **¥800**。第三方月预算上限告警：¥2000。
注：以上为估算区间中值，以云厂商实际报价为准；顺丰寄件/配送履约成本及平台承担的送店运费属业务运营成本，不在系统成本内。

---

## 25. 并发承载分析表

见9.1公式与9.2表（峰值<10 QPS API / 600解析任务每小时；瓶颈=parse Worker，扩容路径=加Worker实例，无需动架构）。

---

## 26. CLAUDE.md 文件内容

```markdown
# 速立印（SuLiYin）
成都3D打印产能聚合平台：小程序在线报价接单 + 平台/图文店/工厂三工作台管理端。
开发细化规范见 docs/PRD.md；已确认业务规则以《需求.md》及PRD第0.2节为准，默认假设不得覆盖。

## 技术栈
FastAPI 0.110 + SQLAlchemy 2.0 async + PG16 + Redis7 + Celery 5.3｜Vue3+Element Plus｜微信小程序原生TS

## 关键命令
- 开发: docker compose -f docker-compose.dev.yml up -d && uvicorn app.main:app --reload
- 迁移: alembic upgrade head
- 测试: pytest（独立sulyin_test库+Redis db1）
- 前端: cd admin-web && npm run dev

## 规范
Python: ruff+black；提交: feat|fix|refactor|test|docs(scope): 中文描述；分支: main+feature/*

## 禁止事项
- 不引入PRD未列依赖；不手改表结构（必须Alembic）；不改.env变量名
- 不跳过scope权限校验；不硬编码密钥；关键写接口必须幂等
- 日志不输出密码/Token/手机号原文；金额禁止float

## 开发红线
- 第一个功能前先跑通最小异步测试+STL/STEP解析smoke
- 时间统一aware UTC；主键BIGINT；枚举小写；金额Decimal/字符串
- 异步ORM禁止lazy loading；Worker用同步engine
- 测试清理按FK逆序，conftest fixture先于第一个测试
- 测试独立DB+Redis db1；Docker内用服务名db/redis，禁localhost
- 前端BASE_URL从环境变量读，禁止硬编码协议域名
```

---

## 27. 上线检查清单

**基础设施**：域名备案✅｜HTTPS证书+自动续期✅｜安全组最小开放✅｜PG备份+WAL验证恢复演练✅｜监控告警（CPU/磁盘/队列深度/5xx率/证书到期）✅｜生产/docs关闭✅

**第三方预热**：小程序过审发布✅｜商户号真实小额支付+退款验证✅｜订阅消息模板审核通过✅｜OSS生命周期规则✅｜快递100正式编码✅｜顺丰正式寄件/取件与回调联调✅｜短信签名✅｜成都绕城内当天达实测≥10单✅

**灰度**：先3家图文店+2家工厂试运行1周（支付成功后人工审图）→ 无P0/P1 → 扩至20家 → 全量。

**Smoke Test**：首次扫码永久绑定→上传样例STL→报价复算→下单待支付→支付测试单→待审核→通过后派单→工厂生产质检→平台顺丰下单→工厂交件/揽收→自提核销或直送签收→完成→周结商品实付佣金正确且重复跑不重复结算。另建两笔独立已付款测试单验证「审核前全额退款」及「审图驳回全额退款」；已审核通过订单退款请求必须拒绝，不能用同一已完成订单测试退款成功。

**回滚触发**：支付成功率<95%持续10min／下单5xx>1%／资损任何一笔→立即回滚镜像+冻结支付开关+启动人工应急。

**人工应急准备**：每店应急联络卡+线下登记Excel模板+工厂电话清单+客服值班表。

---

## 28. 附录

### 28.1 种子数据（scripts/seed.py要点）

- materials：FDM PLA白/黑/红/蓝/灰（ρ1.24）、PETG透明（ρ1.27）、ABS白/黑（ρ1.04）、TPU黑（ρ1.21），克价0.2、最低5；SLA标准树脂白/黑/灰（ρ1.15）、透明树脂（ρ1.18），克价0.4、最低10。
- pricing_configs：0.3节A1–A10的默认价格参数；不再创建原A11绑定有效期配置。商户周结调度使用固定的Asia/Shanghai周一00:00，业务永久绑定及退款边界不得由种子默认值覆盖。
- platform_admin账号1个（首登改密）；演示店/演示工厂各1（staging only）。
- 样例模型：官方测试STL/STEP各1（体积已知，用于报价回归）。

### 28.2 UI默认方案

科技蓝主题：主色#1E6FFF、深空蓝#0B1F3A（导航/深色卡片）、青色#00C8FF（渐变点缀）、背景#F5F8FF；圆角12px、卡片投影柔和；首页上传按钮大号渐变（蓝→青）；数字价格用DIN风格等宽字体；管理端Element Plus主题变量覆盖为同色系。图标线性风格，模型预览区深色底突出模型。

### 28.3 告警规则

5xx率>1%(5min)→P1；parse队列深度>50且10min无消费→P1；支付对账差异≥1笔→P1；磁盘>80%→P2；证书<7天→P1；当天达订单超promised_at未发货→运营提醒；工厂30min未接单→运营提醒。

### 28.4 V2规划（P2记录）

模型库/商城、全彩与尼龙金属工艺、装配体自动拆分、SLA空心化选项、余额与企业月结、自动派单算法、优惠券体系完整版、积分邀请裂变、多城市。

### 28.5 数据合规说明

- 《个人信息保护法》：小程序隐私协议+用户授权弹窗（手机号/头像昵称/收货地址最小化收集）；隐私指引在小程序后台声明。
- 客户模型文件属客户知识产权：服务协议明示平台与工厂保密义务；工厂下载留痕；订单完成2年后删除模型文件（客户要求提前删除的走客服流程）。
- 未成年人：高校学生为主但可能含未成年创客，下单协议要求监护人同意条款；不面向14岁以下主动营销。
- 违禁品：下单页明示禁止打印管制器具等违禁品，审核环节人工把关，发现封号并依法处理（对齐行业惯例）。
- 数据保留：订单与财务凭证≥3年（电商法要求交易信息保存不少于3年）；日志策略见10.3。

### 28.6 参考

- 嘉立创3D打印在线报价体验（jlc.com帮助文档、jlc-3dp.cn及其小程序）：仅参考模型上传、预览、批量参数设置、历史复购、几何检测与报价明细交互。本项目仅支持stl/stp/step/obj/3mf，先付款后审核；归属、退款、结算及物流流程均按本项目已确认规则执行，不照搬参考产品。
- 克价口径：FDM 0.2元/克、SLA 0.4元/克为本项目业务方确认定价（非嘉立创价格）。

### 28.7 变更记录

| 版本 | 日期 | 变更 |
|---|---|---|
| v1.0 | 2026-11-29 | 首版：需求确认（交付形态=PRD；按克计价）后生成 |
| v1.1 | 2026-11-30 | 确认先付款后审图、首次扫码永久绑定、未审及驳回全额退款/通过后不能退款、商户周日24:00结算已完成订单、商品实付分佣、平台顺丰下单、仅5种文件格式；同步状态机、数据模型、接口及验收说明 |

---

内容由 AI 生成
