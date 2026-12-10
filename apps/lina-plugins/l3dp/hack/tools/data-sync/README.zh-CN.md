# l3dp数据快照替换

工具将已验证的l3dp快照恢复到已有部署，保留宿主治理记录、现有账号密码、运行配置及应用镜像；替换20张打印业务表、文件记录与公告，并复制计价、客户经理及打印字典。不执行真实交易的自动合并。

准备步骤可在Windows、macOS、Linux运行，需要Python 3.11+、兼容快照版本的PostgreSQL客户端及可创建临时库的现有PostgreSQL实例。密码通过`PGPASSWORD`或`PGPASSFILE`提供，不放命令参数。服务器步骤明确限定Linux上的Docker Compose操作，需要Python 3.11+、PyYAML、已有PostgreSQL容器和部署`config/`、`data/`绑定挂载。运行配置来源、数据库容器／网络、库名、容器用户和存储根须与操作参数一致；当前适配使用插件镜像的root用户，自定义配置来源或非root文件归属先明确适配。复用已验证的Python恢复流程，不引入服务器构建工具链。POSIX输出为私有权限，Windows调用方使用已有私有ACL目录。

```text
python3 apps/lina-plugins/l3dp/hack/tools/data-sync/prepare_snapshot.py --snapshot SNAPSHOT_DIRECTORY --output NEW_PRIVATE_DIRECTORY --pg-host 127.0.0.1 --pg-port 55494 --pg-user postgres
```

快照包含`database.dump`、`files.tar.gz`、`files-manifest.json`、`metadata.json`、`verification.json`及`checksums.sha256`；验证须为`databaseRestore: passed`，且`missingBusinessFiles`、`unresolvedFileIds`均为0。文件清单以相对项目路径映射`sha256`和`size`。归档的`temp/upload/`映射为`data/upload/`，`temp/output/.capability-storage/`映射为`data/plugins/.capability-storage/`；其他布局先明确适配再继续。

把生成的载荷、文件包、清单及两份服务器脚本传入新的私有操作目录，根据**现场发现的实际值**编写`operation.json`，例如：

```json
{
  "deploymentRoot": "/opt/1panel/docker/compose/l3dp",
  "database": "l3dp",
  "databaseOwner": "l3dp",
  "postgresContainer": "pgsql",
  "applicationService": "l3dp",
  "applicationContainer": "l3dp",
  "stageDatabase": "l3dp_sync_unique_operation_id",
  "relatedContainers": [],
  "healthURL": "http://127.0.0.1:19120/x/l3dp/h5",
  "deferRecovery": true,
  "replacementAuthorized": false,
  "allowClosePending": false
}
```

`relatedContainers`记录已有Redis、OpenResty容器，以核对其没有重启。`deferRecovery`将导入的非终态支付／退款／物流重试延后至2099年，仅用于明确暂停恢复的演示／测试数据。授权字段反映用户当前指令，预检不要求启用。缺少角色键、业务身份冲突或结构变化均阻止预检通过。

在Linux操作目录执行：

```text
python3 server_restore.py preflight
python3 server_cutover.py --apply
```

先检查`preflight-result.json`，再执行已获授权的替换。工具备份停止后的部署，核对支付身份及关单结果，从停止状态重建临时库，再切换数据库与文件。已收款、退款事实变化、新增在途物流或未确认关单均阻止替换；不会创建支付、发起退款、清空共享Redis、构建镜像或在临时库启动应用。

切换后通过公开接口核对材料、工厂、计价、联系人图片、订单、客户模型原件和商户隔离。已有商户接单码经插件接口重新生成，指向目标域名。保留原数据库、文件及`before-*`备份，仅清理本次验证临时库；载荷和日志可能含敏感记录，不得进入Git。
