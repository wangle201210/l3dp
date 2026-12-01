# 经验证的集成协议

本组件适配普通商户`WeChat Pay v3`和顺丰标准服务。授权、持久化重试与商业状态转换由调用方负责。缺少凭证、未验签回调和不确定的远端结果均拒绝处理。

## 回调地址

微信通知应配置由部署方控制的公网`HTTPS`地址，路径分别以`/x/l3dp/api/v1/callbacks/wechat/payment`和`/x/l3dp/api/v1/callbacks/wechat/refund`结尾。原始协议路由先验证签名并解密资源，再更新原交易；接受通知返回`HTTP 204`，不套用管理接口的`JSON`响应包装。非法报文返回错误，不能改变资金状态。

`/x/l3dp/api/v1/callbacks/sf`目前拒绝未认证推送，物流进度使用标准查询接口。启用推送更新前必须先核实账号专属的认证契约。

## 顺丰订单不存在

[官方业务错误码表](https://open.sf-express.com/developSupport/976720?activeIndex=146623)将`6150`定义为订单不存在，将`8024`定义为尚未下单。核对日期为`2026-11-30`；该页面由客户端渲染，公开搜索索引可读取其官方表格内容。

仅当`EXP_RECE_SEARCH_ORDER_RESP`返回成功的`HTTP`状态、外层`apiResultCode=A1000`、内层`success=false`且错误码精确匹配上述两项时，`QueryShipment`才以原商户请求号返回`failed`。物流恢复任务据此复用原请求号及冻结的联系人、包裹快照重发，不分配新的请求标识。

`8018`、`4001`、空数据、缺少运单号、`HTTP`或网络故障及矛盾报文仍返回不可用或保持待处理。创建、取消或路由服务的错误不能授权重新创建。[官方标准服务规范](https://qiao.sf-express.com/doc/download/%E4%B8%B0%E6%A1%A5%E5%B9%B3%E5%8F%B0%E6%96%B0API%E6%8E%A5%E5%8F%A3%E8%A7%84%E8%8C%83.pdf)在取消章节提供了`8024`示例；本实现使用当前官方错误码表确定其通用含义。

真实商户凭证及账号专属回调验签仍需部署联调。未经验证的顺丰推送不能推进物流状态。

## H5身份与支付

[公众号网页授权](https://developers.weixin.qq.com/doc/service/guide/h5/auth.html)使用`snsapi_base`，随机`state`绑定已签名的`HttpOnly`／`SameSite=Lax`浏览器Cookie，回调位置固定在同源插件路径。服务端兑换一次性`code`，由`extidcap`准备身份并调用宿主签发会话；官方身份所有者创建一次性`handoff`，H5跳转只携带该交接码。微信访问凭证、应用密钥及宿主JWT均不进入跳转URL。浏览器失败仅返回固定`authError`值`wechat_unavailable`或`wechat_login_failed`。官方现有交接存储绑定进程，多实例部署须将回调与兑换请求路由至同一实例。

[JSAPI](https://pay.wechatpay.cn/doc/v3/merchant/4012791856)从已认证用户在当前AppID下的已核验身份读取OpenID。[H5下单](https://pay.wechatpay.cn/doc/v3/merchant/4012791834)使用部署配置的`Wap`场景和服务端取得的`payer_client_ip`，不信任客户端金额、OpenID或IP。仅在连接对端属于`payment.trustedProxyCidrs`时，从右向左解析`X-Forwarded-For`。已验签响应中的`h5_url`原样返回、不持久化，有效期为五分钟；从微信返回页面不能证明已付款。资金事实继续由已核验回调、查单、关单及退款流程确认。同一活动支付单号不可改变已存`channel`。

商户二维码为本地编码的普通PNG，内容是`h5.siteUrl`加`/x/l3dp/h5?shopCode=...`，无需微信凭证，复用官方文件与存储能力。稳定入口跳转当前插件清单版本的公开H5资源。网页授权与支付仍需真实凭证和域名配置，缺少配置明确不可用；小程序登录与小程序码协议已移除。
