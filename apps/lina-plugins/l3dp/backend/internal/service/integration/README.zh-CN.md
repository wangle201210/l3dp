# 经验证的集成协议

本组件接入三润商户支付、微信公众号网页授权身份与顺丰标准服务。调用方拥有鉴权、不可变商户单号、持久化重试、金额核对、账务幂等和商业状态迁移；私有协议不访问业务DAO，也不创建认证会话存储。

## 三润支付契约

已于`2026-12-02`通过`Accept: text/html`核对[官方商户接入指南](https://apipay.sanrun.fun/docs)。同一三润应用处理`WX_NATIVE`、`ALI_WAP`和`WX_JSAPI`／`jsapi`。`jsapiEnabled`仅控制使用服务端换取的`sub_openid`发起微信内支付。

`integration.New(config, httpClient, cache, lock)`接收现有启动期共享HTTP客户端与官方`cachecap.Service`／`lockcap.Service`。缺能力依赖则启动失败，缺支付凭据则调用时拒绝。`SanrunConfig`包含`baseUrl`、`appKey`、`appSecret`、`appId`、`merchantNo`、`signSecret`、固定`paymentNotifyUrl`／`refundNotifyUrl`／`returnUrl`及`sandboxMode`，不复制配置、缓存、锁或令牌权威系统。

客户端按缓存有效期复用`POST /oauth/token`结果，在插件作用域锁内再次核对官方缓存并提前刷新；缓存键摘要覆盖接口／应用／凭据身份，隔离换发凭据。`401`只允许刷新重试一次，每次用新随机串和时间戳，其他请求已刷新的令牌会被复用。缓存丢失重新交换凭据；缓存或锁失败明确拒绝。生产能力实例须复用宿主部署与租户治理，不新增进程内令牌缓存或互斥锁。

请求按六段原文签名：应用ID、秒时间戳、随机串、大写方法、完整路径与查询串、原始JSON请求体；HMAC-SHA256签名串末尾没有换行。HTTP超时、禁止重定向与2MiB响应限制继续有效。只有鉴权后的`404`表示单据不存在；其他HTTP或传输失败不会制造支付／退款事实。关单失败（包括附带已支付单的`409`）由账务调用方继续查询；确认的`closed`或`failed`表示不再活动，但后到的可信成功仍由账务所有者处理。

每个支付结果要求匹配配置应用和商户、正整数分、商户付款号及网关`payOrderId`；调用方还要按本地不可变支付尝试核对金额、单号和网关ID。未知状态或必需事实缺失拒绝。创建返回非空可信`Result`，合法`created`可以没有前端凭证，不能只凭HTTP成功改成待支付或已付款。

正式凭证只在`waiting`返回：微信扫码只允许`weixin://wxpay/bizpayurl`且`pr`非空；支付宝只允许HTTPS的`openapi.alipay.com`或`mapi.alipay.com`及`/gateway.do`路径。拒绝用户信息、fragment、原始HTML和其它调起目标。显式`sandboxMode=true`代表整套独立测试应用，创建／查询／回调结果都标记沙箱，`sandbox://`等占位URL不返回用于调起。正式模式拒绝已声明的沙箱凭证或订单；指南的标记为字符串`"sandbox":"true"`。正式和测试应用凭据必须分开。

## 通知与退款

账务所有者的统一三润回调入口只用不可信`orderType`选择`VerifyPayment`或`VerifyRefund`，所选方法再次认证类型。协议要求JSON值全为字符串，拒绝重复键；仅排除`sign`及空值，把其余全部键（含未知字段）排序，用未URL编码的原值连接，再常时比较HMAC。调用方限制原始请求大小，并只在账务决定后返回纯文本`SUCCESS`。指南没有回调时间戳，不臆造时效窗口；重放安全由持久化业务幂等负责。

退款通知中的`mchOrderNo`是商户退款号，`orderId`是网关退款ID，`payOrderId`保留为`RefundResult.PaymentID`。通知不含原始商户付款号，因此`PaymentNumber`留空，不猜测；创建退款可保留已知请求付款号。当前业务契约只暴露原金额全额退款，不实现网关部分退款、分账、提现或账簿功能。

公开指南把查询记录省略为`{...}`。当前要求付款查询包含`payOrderId/mchOrderNo/appId/mchNo/state/amount`，退款查询包含`orderId/mchRefundNo/payOrderId/appId/mchNo/state/refundAmount`。完整wire字段仍须在实际服务商沙箱确认后才可正式启用；必需身份或金额事实缺失时拒绝，本地`httptest`不代表真实凭据或省略字段已联调验证。

指南没有付款／退款发生时间。`PaidAt`／`RefundedAt`明确表示本系统核实观察时间；账务所有者在重复通知或查询时保留首次成功观察，不得把这些字段描述成渠道发生时间。

## 顺丰订单不存在

[官方业务错误码表](https://open.sf-express.com/developSupport/976720?activeIndex=146623)将`6150`定义为订单不存在，将`8024`定义为尚未下单。核对日期为`2026-11-30`；该页面由客户端渲染，公开搜索索引可读取其官方表格内容。

仅当`EXP_RECE_SEARCH_ORDER_RESP`返回成功的`HTTP`状态、外层`apiResultCode=A1000`、内层`success=false`且错误码精确匹配上述两项时，`QueryShipment`才以原商户请求号返回`failed`。物流恢复任务据此复用原请求号及冻结的联系人、包裹快照重发，不分配新的请求标识。

`8018`、`4001`、空数据、缺少运单号、`HTTP`或网络故障及矛盾报文仍返回不可用或保持待处理。创建、取消或路由服务的错误不能授权重新创建。[官方标准服务规范](https://qiao.sf-express.com/doc/download/%E4%B8%B0%E6%A1%A5%E5%B9%B3%E5%8F%B0%E6%96%B0API%E6%8E%A5%E5%8F%A3%E8%A7%84%E8%8C%83.pdf)在取消章节提供了`8024`示例；本实现使用当前官方错误码表确定其通用含义。

## 顺丰沙箱与生产

当前账号的出站请求使用[简易MD5鉴权](https://open.sf-express.com/developSupport/976720?activeIndex=641728&authId=1&digitalSignatureTab=1)：对原始UTF-8的`msgData + timestamp + checkword`计算MD5二进制摘要后Base64编码，HTTP传输时表单值只做一次URL编码。此约定仅适用于出站请求；面单推送独立采用标准MD5。

已于`2026-12-03`使用仅部署配置中的凭据通过官方真实沙箱下单、订单查询、路由查询和取消。按订单查询的沙箱轨迹返回`orderId`而`mailNo`为空：要求至少一个身份匹配，两个字段同时存在时分别校验，任一冲突拒绝。轨迹幂等键始终采用订单查询得到的真实运单号，避免身份字段变化重复入库。官方揽收码`50`和`54`归为已揽收，`80`归为已签收，订单仍须明确确认完成。

可选预约截止通过`extraInfoList`的`pickupAppointEndTime`传递。付款方式由部署配置控制：`1`寄方、`2`收方、`3`第三方；到付带月结卡、第三方付缺月结卡均在发HTTP前拒绝。网关和正式上线要求见[顺丰接入](../../../../../../../顺丰接入.md)。未经验证的顺丰推送不能推进物流状态，物流轨迹推送的账号专属鉴权仍未开放。

`VerifyWaybill`独立验证已公开的`COM_PUSH_CLOUD_PRINT_WAYBILLS`表单契约。先将解码后的原始`msgData + timestamp + checkword`整体URL编码，再计算MD5二进制摘要并Base64编码，核验真实推送所用的标准MD5签名；当前标准MD5规范采用Java的`URLEncoder`语义：空格为`+`，`~`为`%7E`，`*`保留。真实推送已证实先编码，实测签名原文不含`*`；`*`细则依据当前规范并由独立向量回归覆盖。不沿用出站简易MD5，也不通过双算法回退放宽验签。之后进行有界Base64／PDF解码；拒绝重复表单／JSON字段，页序字段兼容字符串和数字。PDF5MiB、表单24MiB是项目限额。不臆造官方未规定的时效窗口，私有存储幂等依据签名内文件元信息，不使用未签名的`requestID/nonce`。面单验证不授权物流事件，文件保存成功后才返回裸`{"success":"true","msg":""}`。

## H5身份与商户接单码

[公众号网页授权](https://developers.weixin.qq.com/doc/service/guide/h5/auth.html)使用`snsapi_base`核对登录或付款身份。用户可选授权`snsapi_userinfo`，校验同一微信身份后读取昵称和微信头像，头像仅通过`HTTPS`展示。微信令牌只在服务端使用。宿主会话、外部身份handoff和同源登录状态仍由既有组件负责。

商户接单码继续通过官方Files／Storage指向带商户编码的稳定H5入口，不绑定资源版本。网关支付需要真实已配置凭据及HTTPS回调／返回域；协议测试不写真实提供方，也不读取真实密钥。
