# H5固定地址与商户独立菜单审查

**变更：**`implement-l3dp`，`FB-47`、`FB-48`。
**处理路径：**`openspec-existing`，补全既有H5入口与商户导航的产品验收，不改变交易规则。
**范围来源：**当前工作区、展开的未跟踪文件、`make ctrl`生成输出与实际原生服务。用户原有`.gitignore`和`参考页面/`四个导出文件保持，不纳入提交。

## 原因及实现

原`/x/l3dp/h5`入口返回302，登录成功及失败也跳往`/x-assets/l3dp/<version>/client/`，因此二维码地址虽然稳定，客户页面地址仍带版本。现在控制器在启动装配时从插件自己的`EmbeddedFiles`读取清单与构建HTML，校验版本后仅改写受控脚本和样式引用，逐请求返回不可变HTML和`no-store`。不注入`base`，原生片段锚点仍以当前页面为基址；静态资源继续由官方网关提供。

OAuth配置删除`AssetVersion`及旧`Landing`委托，成功、失败和二维码统一稳定路径，保留原状态、Cookie和一次交接校验，客户参数不注入HTML。实际回归发现登录后刷新客服页再点击首页链接会持续渲染两个首页；原条件分支显式数字key不唯一。仅把页面key改为带页面／路由前缀的字符串，保留原账号修订重挂载语义；原复现步骤和“当前首页恰好一个节点”强断言修复后通过，不取第一个节点掩盖问题。

商户原资料／二维码折叠区与订单／收益／公告页签拆为五个独立页面，使用两组菜单。订单及收益继续用原Vben表格，资料及二维码使用自然内容高度；共享`ShopPage`仅复用五页的本店读取、停用提醒和错误状态，不再聚合功能或新增配置协议。

| 一级菜单 | 子页面及路由 |
|---|---|
| 门店业务 | 客户订单`/l3dp/shop/orders`；结算收益`/l3dp/shop/settlements` |
| 我的门店 | 门店资料`/l3dp/shop`；接单码`/l3dp/shop/qrcode`；平台公告`/l3dp/shop/notices` |

清单升级至`v0.7.0`。导航过滤明确识别两组及五个页面，平台管理员不显示商户入口，商户只显示本店导航。公告启停通过启动期共享的`host.Plugins()`公开状态能力判断，每次商户菜单请求最多一次状态读取；角色授权及权限快照投影保持完整，不用隐藏导航代替接口拒绝。公告页面继续监听官方注册表变化并隐藏实际内容。

## 原生部署与权限

通过官方同步、升级预览和确认升级将开发环境从`v0.6.0`切换为`v0.7.0`。新菜单ID不会自动加入旧角色，因此通过官方角色API给原`l3dp_demo_merchant`角色补充两个分组及五个页面的授权集合，保留原菜单ID`171`及名称、状态、数据范围等原值，没有创建新角色或增加业务权限。记录为`temp/20261203/1796278150504-merchant-menu-upgrade.json`。

本地`15667`和公网`http://sly.frp.scyytc.com`的`/x/l3dp/h5`均直接返回200，最终URL不变，资源`/x-assets/l3dp/v0.7.0/client/assets/index-kvLdrIwS.js`也返回200；HTML没有`base`。匿名验证没有传递登录凭据，证据为`143500-h5-public-stable.json`。演示订单摘要前后保持`9a7c57086caf07abab6f9193ad1b14eb`。

## 验证结果

- `make ctrl dir=apps/lina-plugins/l3dp/backend`、`make build dir=apps/lina-plugins/l3dp`及官方`make dev`重载通过。生成API接口及构建HTML／资源已纳入检查，未手改生成接口。
- 完整插件`go test ./... -race -count=1`使用真实几何worker，共`158`项顶层、含子项`567`项通过，`29`测试包、`36`无测试包，0失败、0跳过测试。日志为`143000-h5-merchant-final-go.jsonl`。
- 官方`make lint dir=apps/lina-plugins/l3dp plugins=1 fix=0`通过，0项问题；`make plugins.check`扫描`28`清单、`1099`文件，0项发现。日志分别为`143000-h5-merchant-final-lint.log`和`143000-h5-merchant-plugins-check.log`。
- 客户端`check:type`、商户五页及组件的定向Vue类型检查、相关E2E TypeScript与格式检查通过。商户Vue日志为`141300-merchant-vue-check.log`，客户端日志为`143100-h5-client-typecheck.log`。
- `TC012`两项通过；`TC026`在最终`v0.7.0`通过，覆盖稳定HTML、非法商户码、真实账号登录及绑定、片段导航／刷新、客服回首页唯一节点、退出及真实无效OAuth状态返回。最终日志为`1796278222938-h5-stable-run.log`，先前失败日志`1796277750000-h5-stable-run.log`保留原始双首页复现。
- 独立`agent-browser`确认390像素下普通锚点到报价、刷新、返回首页及再刷新始终保持固定页面URL，只有一个首页节点；截图另存于同时间戳前缀。
- 商户`TC006`、`TC009`、`TC027`最终批次`3/3`通过，覆盖两类身份、九个平台页回归、商户五页直达／点击／刷新、无关接口不加载、跨店拒绝及公告启停／恢复。日志为`141700-merchant-navigation-regression.log`；最终五页证据为`1796278744376-merchant-pages-verification.json`，夹具清理成功，六个页面及禁用截图已逐项查看。
- 商户`TC019e`通过；`TC023b`先复现停用提示紧贴业务区，确认`m-4`没有生效后原位替换为Ant`Flex component=section vertical gap=middle`，保留内容结构及高度规则，不新增包装或位移。最终`142900-merchant-spacing-final.log`通过；`1796279282926-section-merchant-metrics.json`记录`1280/768/639`三宽订单与资料共六项间距均为`16px`，清理无错误。Ant组件不透传`data-testid`时使用无样式的专属类作为测试定位。
- `TC008`最终`142900-merchant-visual-final.log`通过，覆盖多尺寸、表格自然填充和深色模式；前一轮被运行中的格式化构建触发Vite刷新打断，已保留`context destroyed`日志并仅重跑受影响用例，不将其作为产品错误。最终H5格式化后构建仍为同一JS摘要文件，页面产物未变。
- 本轮去重后的`9`项E2E均有通过证据，相关关键截图已逐项查看。初次商户runner使用了错误数据库环境，已切为`l3dp/55494`重跑并精确清理其自建账号／资料；测试fixture新增写入前库表检查，原失败及清理错误分别保留。

## 规则域与质量

已读取根及插件`AGENTS.md`、`需求.md`，以及`.agents/rules/`中的`openspec.md`、`documentation.md`、`architecture.md`、`backend-go.md`、`api-contract.md`、`data-permission.md`、`plugin.md`、`testing.md`、`frontend-ui.md`、`database.md`、`cache-consistency.md`、`i18n.md`、`dev-tooling.md`及Markdown格式说明。使用`lina-feedback`、`lina-review`、`goframe-v2`、`use-modern-go`、`vben`、`lina-e2e`与`agent-browser`。

- **宿主与DI：**无宿主源码或官方插件改动。H5控制器从插件启动装配接收自身嵌入FS，发布只读快照；导航从同一`host.Plugins()`与原`app.Access`接收公开能力，不在请求期创建服务图。无新增第三方运行依赖。
- **性能与缓存：**无H5数据库查询或请求期文件读取；导航本店身份和公告状态均在当前请求内复用，读取次数不随菜单数增长。HTML禁止缓存，脚本和样式沿官方发布；不增加跨节点缓存权威，生命周期状态复用官方服务及失效。
- **数据权限：**匿名HTML只包含公共客户端资源，参数不授予身份或范围；商户接口和原有平台／商户互斥保持，新菜单复用`l3dp:shop:view`。官方角色API更新保留原授权及数据范围。
- **数据库：**没有SQL、DAO、DO、Entity、索引或软删除变更；升级继续使用既有幂等安装资产，Mock不参与升级，演示订单未改变。
- **国际化：**本插件按用户确认继续中文单语言。`make i18n.check`已执行：运行时消息覆盖和前端key覆盖通过，硬编码扫描仍无视`i18n.enabled:false`报告单语言中文，见`143000-h5-merchant-i18n.log`。按用户已明确的“先不做i18n”边界记录这一官方工具误报，未更改检查器，也不将该全局检查说成通过。
- **开发工具与文档：**不修改框架工具或默认跨平台入口，临时验证仅放忽略目录，实测环境为macOS ARM64。中英文README、H5接入说明及权威需求同步。
- **E2E质量：**用户可见导航及页面变更触发质量审查；用例断言真实URL、登录／绑定、页面唯一性、权限及本店数据，而非只检查菜单能点击。原始失败、修复后的同一步骤、关键截图及精确夹具清理均保留。


## 审查结论

已完成`lina-review`及独立代理复核，未发现剩余阻塞问题，严重`0`项、警告`0`项。当前47个本轮文件及生成／构建输出均已覆盖；既有单语言扫描器例外单独记录。按用户既有授权进行本地中文提交，不推送。全端聚合度扩展排查与后续页面整理另记`FB-49`，不混入本阶段验收。
