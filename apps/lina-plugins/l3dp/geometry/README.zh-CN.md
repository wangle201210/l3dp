# volume3D几何解析进程

支持的三种扩展名（`stl`、`stp`、`step`）统一通过一个可信`Go`可执行进程调用真实[volume3D SDK](https://github.com/wangle201210/volume3D/tree/11a0b84db49d19fc4671e2aef2b2e12e3b414aa2)。固定提交为`11a0b84db49d19fc4671e2aef2b2e12e3b414aa2`，需要`Go 1.26+`、强制`CGO`、`Gmsh 4.15.2/OpenCASCADE`及`Manifold 3.3.2`。

`Manifold`验证封闭网格壳并计算布尔并集体积，`Gmsh`导入并合并`CAD`实体后测量。`STL`沿用现有业务的毫米假设，显式传入`UnitMillimeter`；`STP/STEP`采用源文件声明单位。返回十进制立方厘米体积和毫米尺寸，表示实体几何，不是切片后的填充、支撑及换料消耗。

当前固定提交跳过STL自交检查中已遍历的三角面索引，保留原有几何判断；本机macOS ARM64验收的210692面模型由67.003秒降至1.857秒，度量与原件摘要一致，具体耗时取决于模型与硬件。

当前SDK进一步以精确层级包围盒筛选密集候选，并采用固定17轴缓冲；便宜的稀疏扫描在建树前完成。中点划分及平衡回退、单壳已验证体积复用进一步减少准备工作，本机牛模型最终中位耗时由2.143秒降至0.801秒，结果一致；此为该模型表现，不是任意模型的耗时保证。

CAD进程在全部源实体参与求并并删除后，使用Gmsh 4.15.2的布尔快速解绑，保留求并内核、结果简化和体积积分，仅减少递归拓扑标签维护。10.77MiB本机验收样本输出完全一致，耗时约1.90秒。

## 构建与部署

按上游说明准备独立的固定版本`SDK`源码及原生依赖。源码与原生产物保留在交付插件目录之外，不改模块缓存。本机已验证的`macOS ARM64`环境复用了相同提交的既有原生产物，并重新通过上游全部测试。上游依赖安装还支持`macOS x86_64`和`Linux x86_64`，已通过`Linux AMD64`容器镜像构建验证，`macOS x86_64`尚未实测。固定版本上游暂不支持`Windows`原生链接，本构建工具会明确拒绝。

从仓库根执行插件自有`Go`构建工具，显式指定准备好的源码绝对路径：

```text
go run apps/lina-plugins/l3dp/geometry/build/main.go -sdk-dir /absolute/volume3D -output .runtime/geometry-worker/l3dp-geometry
```

也可通过`L3DP_VOLUME3D_SDK`提供同一源码路径，便于普通项目构建命令无需外壳插值。工具验证固定提交及已跟踪源码未修改，将解析进程源码放进临时`Go 1.26`模块，执行真实`SDK`测试及`-race`后再构建。动态`Gmsh`库打包到输出目录的`native/`，并保留`SDK`和依赖许可说明。部署时复制整个输出目录，`Manifold`静态链接。已在临时移走源码目录的`Gmsh`库后验证打包进程能够使用相邻原生库运行。

解析进程源码的`//go:build ignore`只将独立构建工具排除在宿主`Go 1.25`工作区之外，`module.mod`固定其依赖。构建工具在临时模块中去掉该标记。没有可选几何后端、原生能力开关或纯`Go/Python`回退，无需修改宿主模块。

插件`model.workerCommand`配置为部署后二进制绝对路径数组。上传原件通过标准输入传入，宿主仅追加可信格式和三角面上限参数，限制运行时长及`64 KiB`标准输出、错误输出，并校验`SDK`提交、实际源文件`SHA-256`、后端及几何指标。单文件原件硬上限为`100 MiB`（`104857600`字节），不能通过参数放宽；每单不同模型合计`500 MiB`仍由宿主业务校验。明确非法源输入退出码为`2`，立即失败。文件自身执行故障（进程解析超时、信号终止或度量输出非法）按`2s`、`5s`直接延时重试，累计三次文件失败后停止。缺少进程、存储错误、运行环境／配置及来源验证失败属于平台故障，按逐次分钟退避、单次最多15分钟持续恢复，不消耗文件失败次数。宿主每分钟任务仍负责进程崩溃、重启及容量不足后的补漏，普通文件重试不等分钟扫描。其他进程故障退出码为`3`，任何错误都不返回替代体积。

## 客户端显示预览

本进程只负责真实几何计量与报价依据。STL、STP、STEP预览由浏览器读取授权原件，在Web Worker中通过独立浏览器读取器／OpenCascade WebAssembly处理；不再提供原生预览分支、派生STL缓存或预览输出协议。客户端显示网格不能作为报价指标。

## 验证

```text
L3DP_GEOMETRY_WORKER=/absolute/l3dp-geometry GOWORK=off go -C apps/lina-plugins/l3dp test -race ./backend/internal/service/modeling/... -count=1
```

环境变量使用所用外壳的正常方式设置。未提供`L3DP_GEOMETRY_WORKER`时，依赖真实进程的集成测试明确跳过，额度及纯契约检查仍执行；部署时三种格式均要求该真实进程。

插件测试覆盖三种格式、源单位换算、运行故障重试及非法源拒绝。回归样例保留极薄`STL`精度、封闭壳校验及`CAD`源单位验证。来源记录在`backend/internal/service/modeling/internal/geometry/testdata/SOURCES.md`，另已重新验证上游包含`47`份模型的参考测试及竞态测试。当前进程执行支持格式的真实SDK测量与拒绝测试；浏览器预览另有WASM和生命周期验证。

## 许可

所选`SDK`为`GPL-3.0-or-later`，`Gmsh`与`Manifold`保留各自上游许可。构建产物附带`SDK LICENSE`、`NOTICE`、`THIRD_PARTY_NOTICES.md`和依赖说明，参见固定提交的[第三方许可说明](https://github.com/wangle201210/volume3D/blob/11a0b84db49d19fc4671e2aef2b2e12e3b414aa2/THIRD_PARTY_NOTICES.md)。文件和存储仍复用官方能力，不新建文件中心、账号、队列或调度器。
