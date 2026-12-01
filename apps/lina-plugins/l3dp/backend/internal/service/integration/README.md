# Verified integration protocols

This component adapts ordinary-merchant `WeChat Pay v3` and `SF` standard services. Callers own authorization, persisted retries and commercial transitions. Missing credentials, unsigned callbacks and uncertain remote results fail closed.

## Callback URLs

Set deployment-owned, public HTTPS URLs ending in `/x/l3dp/api/v1/callbacks/wechat/payment` and `/x/l3dp/api/v1/callbacks/wechat/refund` for WeChat notifications. These raw protocol routes verify signatures and encrypted resources before updating the original transaction; accepted notifications return HTTP `204`, without the management API JSON envelope. Invalid payloads return an error and cannot change financial state.

`/x/l3dp/api/v1/callbacks/sf` currently rejects unauthenticated pushes. Configure the standard query API for shipment progress; an account-specific push contract must be reviewed before enabling push-driven updates.

## SF order absence

The [official business error table](https://open.sf-express.com/developSupport/976720?activeIndex=146623) defines `6150` as an absent order and `8024` as an order not placed. Checked on `2026-11-30`; the page is a client-rendered application, while the public search index exposes its official table.

`QueryShipment` returns the original merchant number with `failed` only when `EXP_RECE_SEARCH_ORDER_RESP` returns HTTP success, outer `apiResultCode=A1000`, inner `success=false`, and one of these two exact codes. This projection allows the logistics worker to retry the same request number and frozen contacts/package. It never allocates a new request identity.

`8018`, `4001`, empty data, missing waybills, HTTP/transport failures and contradictory envelopes remain unavailable or pending. Errors from create, cancel or route services do not authorize creation retries. The [official standard-service specification](https://qiao.sf-express.com/doc/download/%E4%B8%B0%E6%A1%A5%E5%B9%B3%E5%8F%B0%E6%96%B0API%E6%8E%A5%E5%8F%A3%E8%A7%84%E8%8C%83.pdf) shows an `8024` example in its cancellation chapter; the current official error table supplies the general meaning used here.

Actual merchant credentials and account-specific callback authentication still require deployment validation. No unverified `SF` push can advance shipment state.

## H5 identity and payment

[Official-account OAuth](https://developers.weixin.qq.com/doc/service/guide/h5/auth.html) uses `snsapi_base`, a random state bound to a signed `HttpOnly`/`SameSite=Lax` browser cookie, and the fixed same-origin callback. The server exchanges the one-use code, prepares the identity through `extidcap`, and requests a host session. The official identity owner creates the one-use `handoff`; only that code reaches the H5 redirect. Provider access tokens, app secrets and host JWTs never enter redirect URLs. Browser failures return one of the fixed `authError` values, `wechat_unavailable` or `wechat_login_failed`. The existing owner handoff store is process-bound, so multi-instance deployments must route callback and exchange to the same instance.

[JSAPI](https://pay.wechatpay.cn/doc/v3/merchant/4012791856) reads the payer OpenID from the authenticated user's verified identity under the configured AppID. [H5 transactions](https://pay.wechatpay.cn/doc/v3/merchant/4012791834) use the deployment-owned `Wap` scene and a server-derived `payer_client_ip`; no client amount, OpenID or IP is trusted. Forwarded addresses are used only when the socket peer matches `payment.trustedProxyCidrs`, walking `X-Forwarded-For` from right to left. The signed provider `h5_url` is returned intact and is not persisted; it expires after five minutes. Returning from WeChat is not proof of payment. Existing verified callbacks, queries, close and refund operations remain the financial authority. An active merchant payment number cannot change its persisted `channel`.

Merchant QR codes are ordinary locally encoded PNGs for `h5.siteUrl` plus `/x/l3dp/h5?shopCode=...`. They require no WeChat credentials and reuse official Files/Storage. The stable entry redirects to the current manifest-version public H5 asset. OAuth and payment require real configured credentials and domains; missing configuration fails closed. Mini Program login and QR protocols are removed.
