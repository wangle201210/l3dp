# 商户一级菜单与默认门店页复核

**变更：**`implement-l3dp`，`FB-50`，`openspec-existing`。用户将上一版商户导航收敛为四个一级入口，门店资料与接单码同页，并要求常规登录直接进入该页。当前需求及增量规范已同步，旧阶段审查保留其历史证据。

## 实现与默认首页

| 顺序 | 一级菜单 | 路由 |
|---|---|---|
| 1 | 门店资料，含接单码 | `/l3dp/shop` |
| 2 | 客户订单 | `/l3dp/shop/orders` |
| 3 | 结算收益 | `/l3dp/shop/settlements` |
| 4 | 平台公告 | `/l3dp/shop/notices` |

四个原菜单资源`key`和`l3dp:shop:view`保持，全部提升为`root`，排序`-55/-54/-53/-52`。移除两个目录及独立接单码页面，导航白名单相应收窄为四个`key`；公告停用、平台／商户互斥与权限投影透传保持。

门店页通过Ant`Flex`、`Row`、`Col`及`Descriptions`组合原接单码组件。`xs=24`自然堆叠，`xl=16/8`分栏，不增加`Tabs`、折叠、固定高度或位移补偿。二维码保留原预览、下载、未生成及失败重试，去除独立页重复门店说明和双重padding；资料仍只由原`ShopPage`读取。

宿主用户信息控制器的`resolveHomePath`从有序可访问菜单选择首页，四个商户动态`M`中资料首位，因此常规登录返回`/l3dp/shop`；原生页头退出使用`logout(false)`，重新登录不携带旧页面redirect。没有修改核心认证、全局默认首页或添加跳转钩子；合法显式业务跳转继续按宿主处理。

## 官方升级与授权

本地通过官方同步、预览和确认升级至`v0.9.0`。官方资源同步先按原`key`更新四个`M`的`parent/sort`，再删除退役菜单及其角色关联；没有手工写权限表或新增迁移SQL。

升级后四个`M`仍为`171/232/233/235`，parent均为`0`，原演示商户角色`40`恰有这四项授权，状态`1`及数据范围`2`保持。退役`230/231/234`菜单及所有角色关联均为`0`。记录为`temp/20261203/1796285696495-fb50-upgrade.json`、`1796285775055-fb50-upgrade.json`及只读精确复核`162100-fb50-menu-grant-verification.json`。

待升级状态的官方菜单列表会隐藏源插件资源，首次升级助手守卫因此停止且尚未执行更新；之后仅只读精确七条旧菜单元数据取得验证快照，所有实际变更仍由官方升级完成。这是本地受控诊断，不进入业务运行路径或复制所有者能力。

## 验证结果

- 当前完整后端入口包`GOWORK=off go test ./backend -race -count=1`通过，包含更新的`TestShopMenuAllowlist`及导航／权限／公告断言；日志`162000-fb50-backend-final.log`。定向竞态和官方`make lint dir=apps/lina-plugins/l3dp plugins=1 fix=0`也通过，0项问题，见`fb50-navigation-go-test.log`、`fb50-plugin-lint.log`。
- Vue类型、相关E2E TypeScript、Prettier、插件治理及差异检查通过，生产静态记录为`fb50-merchant-vue.log`、`fb50-merchant-format.log`、`fb50-plugins-check.log`。本轮构建和原生重载使用官方入口，见`160500-fb50-build.log`、`161000-fb50-reload.log`，前后端仍为`19120/15667`。
- `TC030`使用全新浏览器上下文及无redirect登录页，提交前没有访问业务目标，实际登录首先到`/admin/l3dp/shop`且`userinfo.homePath=/l3dp/shop`。从订单页使用真实页头退出后再登录、以及打开工作台根地址，都回资料页；合法显式订单redirect正常。
- 同一用例验证四root菜单点击／刷新、资料与真实PNG同页、原生预览和关闭、下载内容SHA逐字一致，以及本店与他店API拒绝、管理员导航排除。最终日志`1796286862758-merchant-flat-complete-run.log`，验证记录`1796286865380-merchant-flat-verification.json`，`completed=true`、`errors=[]`。
- `TC006/TC019e/TC023b/TC027`四项关联回归通过，覆盖本店范围、混合身份拒绝、公告停用恢复、合并页长文及停用提示和框架间距；日志`1796286935490-merchant-flat-regression-run.log`。本轮共5项原生测试通过，13张关键截图已视检，包含`1440/768/639`宽度及真实二维码。未重复无关平台矩阵、H5或SDK用例。
- 首两轮`TC030`分别点到原生图片预览蒙层下的`img`，以及响应式侧栏折叠后的隐藏标题span，属于测试操作定位。仅POM改为真实可见的原生蒙层／唯一`menuitem`容器，保留默认登录、权限、字节和布局强断言，不使用`force`、不改产品或提高时限。原失败及主体错误分别保留，最终完整用例通过。
- 自建用户、角色、门店、绑定、订单、结算及二维码文件／私有目录按确切ID与业务key清理为0残留；只030三轮生成二维码，其余用例验证空码状态。公告已恢复，`session_replication_role=origin`，原演示订单31条、摘要仍为`9a7c57086caf07abab6f9193ad1b14eb`。最终索引`1796287358224-merchant-flat-native-summary.json`与清理记录`1796287259149-merchant-flat-cleanup.json`。
- `make i18n.check`消息与前端key覆盖通过，硬编码扫描仍将中文单语言视作错误，见`161100-fb50-i18n.log`；按用户既定单语言边界保留，不修改官方检查器，也不称该全局检查通过。

## 规则域与边界

已读根与插件`AGENTS.md`、`需求.md`及命中的`.agents/rules/openspec.md`、`documentation.md`、`architecture.md`、`plugin.md`、`frontend-ui.md`、`backend-go.md`、`testing.md`、`data-permission.md`、`cache-consistency.md`、`database.md`、`dev-tooling.md`、`i18n.md`和Markdown格式说明，使用`lina-feedback`、`lina-review`、`vben`、`lina-e2e`、`goframe-v2`及`use-modern-go`。

- 宿主、官方插件、HTTP契约、业务状态、`Schema/DAO`及主框架插件能力没有变化，不需新增代码生成或核心README变更。
- 没有新增运行期依赖或`DI`服务图；继续共享原`app.Access`及`host.Plugins()`，每个菜单请求的身份与公告状态各读最多一次，不随菜单数产生查询增长。
- 没有新增持久缓存，导航资源与权限失效继续由官方升级治理；没有客户或他店数据读取扩张。
- 中文单语言保持；无交付工具或默认跨平台入口改动，临时Node／SQL诊断只在忽略目录，本次实际验证为macOS ARM64及Chromium。
- 测试质量审查覆盖原生登录结果、资源授权、文件字节和业务状态，不用后置goto或只检查能点击代替默认首页验收。精确夹具清理不影响真实资料或演示订单。

## 审查结论

已完成`lina-review`及独立代理复核，全部实现、测试、文档及打包输出已审查，用户原有`.gitignore`和四个参考导出文件保持不纳入提交。未发现剩余阻断，严重`0`项、警告`0`项。严格规范校验与差异检查通过，按用户既有授权本地中文提交，不推送。
