# 进程内几何SDK

插件后端直接调用`volume3D.Calculate`处理`STL`、`STP`和`STEP`，SDK链接进同一`lina`应用。固定提交为[`a19342ed4bd8a4cfac099d3a3adf2b8878ecf2c7`](https://github.com/wangle201210/volume3D/tree/a19342ed4bd8a4cfac099d3a3adf2b8878ecf2c7)。适配器传入已核验的原件字节，不再复制到子进程；模型归属、私有归档、持久化认领、注册及报价继续由既有模型服务与官方能力负责。

## 度量与额度

构建需要`Go 1.26+`、强制`CGO`、`Gmsh 4.15.2`／`OpenCASCADE`及`Manifold 3.3.2`。严格模式下`Manifold`验证网格实体并测量并集，`Gmsh`导入CAD实体，仅在严格模式下合并实体后计量。`STL`明确按毫米解释，`STP/STEP`采用源文件声明单位。输出保留立方厘米体积及毫米尺寸的十进制往返精度，包括极薄模型的正体积；这些指标表达实体几何，不代表切片填充、支撑或换料耗材。

单原件上限保持`100MiB`（`104857600`字节），每单不同模型合计上限为`500MiB`（`524288000`字节），三角面额度独立配置。文件计算超时或非法度量沿用2秒／5秒重试和三次文件失败上限；存储与SDK运行故障继续按逐次分钟、单次最多15分钟的平台退避恢复，不消耗文件失败次数。即时派发和分钟补漏仍由模型服务及官方调度负责。

插件默认使用快速计量。在插件配置中设置`model.strictSTL: true`后重启后端可启用严格校验。此设置只影响后续解析。单个闭合壳体通过边配对、面朝向和体积范围检查后，以有向体积绝对值计价，解析版本带`-fast`后缀。跳过自交检测可能高估或低估体积，仍需人工审图。`STP`和`STEP`不受此设置影响。

非严格模式在快速计算未成功时，先对不超过200万面的`STL`尝试估算。估算通过即返回，否则继续严格计量，仍失败时按原限制尝试局部修复。两种采样密度、三个方向的体积与扣除重叠的有向体积之间最大差异不得超过1%。该门槛只检验一致性，破损网格的原始设计体积未知。估算结果带有`estimated=true`、`watertight=false`和`-estimate`版本后缀，付款后需人工核对原件。

`STP`和`STEP`共用独立配置`model.strictCAD`，默认关闭，直接导入并累加每个实体的体积，重叠部分会重复计入报价。设为`true`后重启后端，后续解析先做布尔求并再计量。已解析的模型及历史订单保持原结果。

只有严格解析失败且不超过100万个原始三角面的`STL`会尝试局部修复。SDK在内存中处理同向重复面、局部退化面、附着多余面、微小三角孔及有限自交，再按原规则验证实体并计算体积。严格模式下超出修复预算或复验失败时拒绝报价。严格解析正常的文件仍按原有面数额度处理。

修复成功时私有`base_metrics`保存`repaired=true`。体积和封闭性描述计量用实体，尺寸、面数和摘要来自原件。归档、预览和审图下载始终提供原始字节。修复无法保证生产可行性，仍需人工审图。历史失败记录可从客户模型列表按原权限重新解析。

## 原生执行边界

原生SDK没有取消接口。调用保持同步，计算前及实际返回后分别检查上下文，过期结果不持久化。模型服务一直持有单并发解析名额，直到原生调用真正结束，不提前返回并遗留后台计算。因此截止时间是软执行预算，不保证强制终止原生计算。

单并发名额作用于当前宿主实例。当前部署为单实例；未来多实例中，若SDK调用长于持久认领租约，另一实例可能重新认领同一模型。行版本校验仍阻止旧结果覆盖新认领；多实例长计算的租约续期不在本次单实例交付范围。

SDK与宿主共用进程；原生段错误可能终止整个宿主，不能用Go异常恢复声称存在进程隔离。整文件快照及原生几何分配也占用宿主内存，部署容量和重启安排需考虑该边界。

## 构建与部署

插件[Dockerfile](../../../../../../hack/docker/Dockerfile)准备固定SDK及原生库，再复用官方`make build`完成应用、插件与前端资源构建。最终`Debian`镜像包含`/app/lina`、位于`/usr/local/lib/libgmsh.so.4.15`的动态`Gmsh`和`/opt/l3dp/licenses/`下的SDK及依赖许可说明；`Manifold`静态链接，运行时启动单一`lina`应用可执行程序。

`L3DP Image`工作流在`GitHub Actions`构建并发布`linux/amd64`镜像。生产服务器只拉取运行该镜像，不在服务器构建。本地原生开发使用准备好的`macOS/Linux`上游工具链；固定SDK不支持`Windows`原生链接，不提供其他解析后备。

## 本地开发与测试

按SDK自身说明准备固定提交的干净检出目录及原生依赖，检出目录和生成的原生产物放在插件源码之外，不通过修改Go模块缓存来补头文件或库。

本地`macOS`开发可把插件`go.mod`和`go.sum`复制为忽略目录中的临时`modfile`文件对，将原有相对`replace`目标改为绝对路径，并把`github.com/wangle201210/volume3D`替换为准备好的SDK绝对检出路径。这样复用SDK现有头文件／库配置，不提交本机专用依赖覆盖。

在仓库根目录执行以下`macOS/Linux`终端示例，假设已按上述方法准备`/absolute/l3dp-native.mod`：

```text
GOWORK=off CGO_ENABLED=1 go -C apps/lina-plugins/l3dp test -modfile=/absolute/l3dp-native.mod -race ./backend/internal/service/modeling/... -count=1
```

数据库相关用例需要已安装结构的独立测试库，非默认测试库通过`L3DP_TEST_DATABASE`指定。几何样本与来源保留在[testdata](testdata/SOURCES.md)。原生依赖是构建前置条件，几何测试覆盖不再由独立可执行文件变量启用。

## 浏览器显示与许可

浏览器预览保持独立：通过授权读取原件，由浏览器`Web Worker`解码和显示，`STP/STEP`使用`OpenCascade WebAssembly`。显示网格不能用于报价，服务器不生成预览网格或派生缓存。

SDK采用`GPL-3.0-or-later`，`Gmsh`和`Manifold`保留各自上游许可。镜像打包`volume3D-LICENSE`、`volume3D-NOTICE`、`volume3D-THIRD_PARTY_NOTICES.md`、`Gmsh-LICENSE.txt`及`Manifold-Apache-2.0.txt`，参见固定SDK的[第三方许可说明](https://github.com/wangle201210/volume3D/blob/a19342ed4bd8a4cfac099d3a3adf2b8878ecf2c7/THIRD_PARTY_NOTICES.md)。
