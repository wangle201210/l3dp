# volume3D几何解析进程

支持的五种扩展名（`stl`、`obj`、`3mf`、`stp`、`step`）统一通过一个可信`Go`可执行进程调用真实[volume3D SDK](https://github.com/wangle201210/volume3D/tree/1d2c2dca9428f5e5bd666c632c6aeca4b36e1308)。固定提交为`1d2c2dca9428f5e5bd666c632c6aeca4b36e1308`，需要`Go 1.26+`、强制`CGO`、`Gmsh 4.15.2/OpenCASCADE`及`Manifold 3.3.2`。

`Manifold`验证封闭网格壳并计算布尔并集体积，`Gmsh`导入并合并`CAD`实体后测量。`STL/OBJ`沿用现有业务的毫米假设，显式传入`UnitMillimeter`；`3MF/STEP`采用源文件声明单位。返回十进制立方厘米体积和毫米尺寸，表示实体几何，不是切片后的填充、支撑及换料消耗。

## 构建与部署

按上游说明准备独立的固定版本`SDK`源码及原生依赖。源码与原生产物保留在交付插件目录之外，不改模块缓存。本机已验证的`macOS ARM64`环境复用了相同提交的既有原生产物，并重新通过上游全部测试。上游依赖安装还支持`macOS x86_64`和`Linux x86_64`，已通过`Linux AMD64`容器镜像构建验证，`macOS x86_64`尚未实测。固定版本上游暂不支持`Windows`原生链接，本构建工具会明确拒绝。

从仓库根执行插件自有`Go`构建工具，显式指定准备好的源码绝对路径：

```text
go run apps/lina-plugins/l3dp/geometry/build/main.go -sdk-dir /absolute/volume3D -output .runtime/geometry-worker/l3dp-geometry
```

也可通过`L3DP_VOLUME3D_SDK`提供同一源码路径，便于普通项目构建命令无需外壳插值。工具验证固定提交及已跟踪源码未修改，将解析进程源码放进临时`Go 1.26`模块，执行真实`SDK`测试及`-race`后再构建。动态`Gmsh`库打包到输出目录的`native/`，并保留`SDK`和依赖许可说明。部署时复制整个输出目录，`Manifold`静态链接。已在临时移走源码目录的`Gmsh`库后验证打包进程能够使用相邻原生库运行。

解析进程源码的`//go:build ignore`只将独立构建工具排除在宿主`Go 1.25`工作区之外，`module.mod`固定其依赖。构建工具在临时模块中去掉该标记。没有可选几何后端、原生能力开关或纯`Go/Python`回退，无需修改宿主模块。

插件`model.workerCommand`配置为部署后二进制绝对路径数组。上传原件通过标准输入传入，宿主仅追加可信格式和三角面上限参数，限制运行时长及`64 KiB`标准输出、错误输出，并校验`SDK`提交、实际源文件`SHA-256`、后端及几何指标。单文件原件硬上限为`100 MiB`（`104857600`字节），不能通过参数放宽；每单不同模型合计`500 MiB`仍由宿主业务校验。明确非法源输入退出码为`2`，立即失败。文件自身执行故障（进程解析超时、信号终止或度量输出非法）按`2s`、`5s`直接延时重试，累计三次文件失败后停止。缺少进程、存储错误、运行环境／配置及来源验证失败属于平台故障，按逐次分钟退避、单次最多15分钟持续恢复，不消耗文件失败次数。宿主每分钟任务仍负责进程崩溃、重启及容量不足后的补漏，普通文件重试不等分钟扫描。其他进程故障退出码为`3`，任何错误都不返回替代体积。

## CAD显示预览

同一可信进程接受`--preview --format=step`（或`stp`）及`--max-triangles=200000`。该分支只使用固定依赖已有的`Gmsh C`公开接口：`gmshModelOccImportShapes`强制按`STEP`导入，`Geometry.OCCTargetUnit=MM`归一为毫米，表面网格生成三角面，再用`gmshWrite`将二进制`STL`写入私有临时目录。不调用`CalculateReader`、不重算报价体积、不修改原件、模型字段或成交快照，也不将预览网格提供给计价。`STL/OBJ/3MF`的浏览器显示继续使用真实原件及前端加载器。

预览标准输入最多`32 MiB`，单文件主测量上限为`100 MiB`，与宿主维护的每单合计`500 MiB`分别校验。网格化采用单线程，在生成网格前拒绝超过128个实体、4096个面或20000个全部拓扑对象的文件。显示输出最多200000个三角面、`10000084`字节。父进程执行20秒截止时间，并与模型解析共享原生计算许可。预览入口不接收原件路径或输出路径参数，固定文件名由进程在私有目录内创建并在完成后删除；上传内容不会作为`Gmsh`脚本打开。

两种标准输出契约彼此独立：

| 模式 | 成功标准输出 | 上限 |
|---|---|---|
| 不带`--preview`的测量 | 原JSON指标、版本及源文件摘要 | 宿主限制标准输出及错误输出各64 KiB |
| CAD显示预览 | 二进制STL；前16字节为包含末尾空格的`L3DP_PREVIEW_V1 `，后64字节为原件SHA-256的小写十六进制，标准三角面计数从第80字节开始 | `84 + 50 * triangleCount`，最多10000084字节 |

预览分支先验证完整二进制`STL`及全部浮点数，再输出标准输出。退出码`4`表示预览资源超限，`2`表示非法／不支持的源文件或非法显示网格，`3`表示运行环境、配置或IO故障；父进程取消单独处理。预览失败只影响显示，不改变解析状态、报价或交易快照。HTTP预览是只读派生响应，不写数据库或私有存储缓存。

构建工具在`CGO_CFLAGS`及`CGO_LDFLAGS`中追加已验证SDK的公开头文件／动态库搜索路径；不修改SDK、不访问私有实现，也不使用`overlay`或`linkname`。`macOS/Linux`原有动态库打包和许可说明保持。新增CAD预览需在目标平台单独构建验证，已有Linux度量验证不等于新增预览已在Linux验收。

## 验证

```text
L3DP_GEOMETRY_WORKER=/absolute/l3dp-geometry L3DP_PREVIEW_WORKER=/absolute/l3dp-geometry GOWORK=off go -C apps/lina-plugins/l3dp test -race ./backend/internal/service/modeling/... -count=1
```

环境变量使用所用外壳的正常方式设置。未提供`L3DP_GEOMETRY_WORKER`时，依赖真实进程的集成测试明确跳过，额度及纯契约检查仍执行；真实CAD预览父进程专项还需将`L3DP_PREVIEW_WORKER`指向同一新构建进程；部署时五种格式均要求该真实进程。

插件测试覆盖五格式、源单位换算、运行故障重试及非法源拒绝。回归样例验证重叠`3MF`组件及构建项得到`15 mm³`而非重复累计的`16 mm³`，独立反向`OBJ`壳得到`9 mm³`，向内的`3MF`外壳被拒绝。来源记录在`backend/internal/service/modeling/internal/geometry/testdata/SOURCES.md`，另已重新验证上游包含`47`份模型的参考测试及竞态测试。本地预览改动只运行解析进程原有8个真实SDK测量样例及预览专属CAD／单位、非法源、输入／面数上限及二进制校验，不重复执行上游47样例。

## 许可

所选`SDK`为`GPL-3.0-or-later`，`Gmsh`与`Manifold`保留各自上游许可。构建产物附带`SDK LICENSE`、`NOTICE`、`THIRD_PARTY_NOTICES.md`和依赖说明，参见固定提交的[第三方许可说明](https://github.com/wangle201210/volume3D/blob/1d2c2dca9428f5e5bd666c632c6aeca4b36e1308/THIRD_PARTY_NOTICES.md)。文件和存储仍复用官方能力，不新建文件中心、账号、队列或调度器。
