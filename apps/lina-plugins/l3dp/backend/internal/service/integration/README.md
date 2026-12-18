# Verified integration protocols

This component implements Sanrun merchant payments, WeChat official-account OAuth identity and SF standard services. Callers own authorization, immutable merchant numbers, persisted retries, amount comparison, ledger idempotency and commercial transitions. The private protocol has no business DAO or authentication-session store.

## Sanrun payment contract

The [official merchant guide](https://apipay.sanrun.fun/docs) was checked on `2026-12-02` with `Accept: text/html`. One Sanrun application handles `WX_NATIVE`, `ALI_WAP` and `WX_JSAPI` / `jsapi`. The `jsapiEnabled` flag controls new JSAPI payments using a server-exchanged `sub_openid`.

`integration.New(config, httpClient, cache, lock)` receives the existing startup-owned HTTP client and official `cachecap.Service` / `lockcap.Service`. Missing capabilities fail startup; missing payment credentials fail closed when used. `SanrunConfig` holds `baseUrl`, `appKey`, `appSecret`, `appId`, `merchantNo`, `signSecret`, fixed `paymentNotifyUrl`, `refundNotifyUrl`, `returnUrl` and `sandboxMode`. It creates no second configuration, cache, lock or token authority.

The client exchanges `POST /oauth/token` once per cached token lifetime, rechecks the governed cache under a plugin-scoped lock, and refreshes before expiry. Cache keys hash endpoint/app/credential identity to isolate rotations. A `401` permits one refresh retry with a new nonce and timestamp; an already-refreshed token is reused. Cache loss re-exchanges credentials; cache/lock failures fail closed. Production cache/lock instances must share the host's deployment/tenant governance; no process-local token cache or mutex is added.

Requests sign the six original segments (App-ID, seconds, nonce, uppercase method, exact path plus query, original JSON body) with HMAC-SHA256 and no trailing newline. HTTP timeouts, disabled redirects and a 2 MiB response limit remain enforced. Only authenticated `404` establishes absence; other transport or HTTP failures do not manufacture a payment/refund result. A close error, including a gateway `409` carrying paid state, must be followed by the ledger owner's query. Confirmed `closed` or `failed` are inactive facts, while late verified success can still be processed by the ledger owner.

Every payment result requires the expected configured app and merchant, positive integral fen, merchant payment number and gateway `payOrderId`. The caller must additionally compare the returned amount/number/ID with its immutable local attempt. Unknown states and missing mandatory facts reject. Creation returns a nonnil verified `Result`, including valid `created` states without browser credentials; HTTP success alone never becomes `waiting` or paid.

Live credentials are returned only for `waiting`: WeChat QR accepts only `weixin://wxpay/bizpayurl` with a nonempty `pr`; Alipay accepts only HTTPS `openapi.alipay.com` or `mapi.alipay.com` at `/gateway.do`. Userinfo, fragments, raw HTML and other launch targets reject. An explicitly dedicated `sandboxMode=true` application marks all creation/query/callback facts as sandbox; placeholder URLs such as `sandbox://` are never returned for launch. Production mode rejects declared sandbox credentials/orders. The guide's credential flag is the string `"sandbox":"true"`. Production and sandbox application credentials must be separate.

## Notifications and refunds

The ledger-owned common Sanrun callback route dispatches untrusted `orderType` only to select `VerifyPayment` or `VerifyRefund`; the selected method authenticates it again. The protocol requires all JSON field values to be strings, rejects duplicate keys, excludes only `sign` and empty values, sorts all remaining keys (including unknown fields), joins original values without URL encoding and compares HMAC in constant time. The caller bounds the raw request and returns plain `SUCCESS` only after its ledger decision. The guide specifies no callback timestamp, so no invented freshness window is applied; replay safety stays in persisted business idempotency.

Refund callbacks use `mchOrderNo` as the merchant refund number, `orderId` as the gateway refund ID and `payOrderId` as `RefundResult.PaymentID`. They do not contain the original merchant payment number; `PaymentNumber` stays empty instead of being guessed. Creation can retain the known requested payment number. Only full original-amount refund requests are exposed by this business contract; gateway partial-refund, division, withdrawal and account-book features are not implemented.

The public guide abbreviates query records with `{...}`. The required query projection currently expects payment `payOrderId/mchOrderNo/appId/mchNo/state/amount` and refund `orderId/mchRefundNo/payOrderId/appId/mchNo/state/refundAmount`. These complete wire schemas still require confirmation with the actual provider sandbox before live activation. Missing required identity or amount facts fail closed; local `httptest` fixtures are not evidence that live credentials or omitted schema fields have been validated.

The guide does not provide payment/refund occurrence timestamps. `PaidAt` / `RefundedAt` are explicitly this system's verification-observation time. The ledger preserves its first successful observation across repeated callbacks and queries; these fields must not be described as a channel occurrence time.

## SF order absence

The [official business error table](https://open.sf-express.com/developSupport/976720?activeIndex=146623) defines `6150` as an absent order and `8024` as an order not placed. Checked on `2026-11-30`; the page is a client-rendered application, while the public search index exposes its official table.

`QueryShipment` returns the original merchant number with `failed` only when `EXP_RECE_SEARCH_ORDER_RESP` returns HTTP success, outer `apiResultCode=A1000`, inner `success=false`, and one of these two exact codes. This projection allows the logistics worker to retry the same request number and frozen contacts/package. It never allocates a new request identity.

`8018`, `4001`, empty data, missing waybills, HTTP/transport failures and contradictory envelopes remain unavailable or pending. Errors from create, cancel or route services do not authorize creation retries. The [official standard-service specification](https://qiao.sf-express.com/doc/download/%E4%B8%B0%E6%A1%A5%E5%B9%B3%E5%8F%B0%E6%96%B0API%E6%8E%A5%E5%8F%A3%E8%A7%84%E8%8C%83.pdf) shows an `8024` example in its cancellation chapter; the current official error table supplies the general meaning used here.

## SF sandbox and production

Outbound requests for this account use [simple-MD5 authentication](https://open.sf-express.com/developSupport/976720?activeIndex=641728&authId=1&digitalSignatureTab=1): Base64 of the binary MD5 digest of original UTF-8 `msgData + timestamp + checkword`. Form values are URL-encoded once for HTTP transport. This applies to outbound requests only; waybill pushes independently use standard MD5.

On `2026-12-03`, the actual official sandbox accepted creation, order lookup, route lookup and cancellation with deployment-only credentials. Order-based sandbox routes return `orderId` with a null `mailNo`: require at least one matching identity, validate both when present, and reject any contradiction. Route keys always use the order lookup's actual waybill so identity variants cannot duplicate events. Published route codes `50` and `54` mean pickup; `80` means delivery, which still requires explicit commercial completion.

Optional pickup ends use `extraInfoList` with `pickupAppointEndTime`. Billing stays deployment-owned: `1` shipper, `2` recipient, `3` third party; recipient payment with a monthly card and third-party payment without one are rejected before HTTP. See [SF setup](../../../../../../../顺丰接入.md) for endpoint and production activation details. No unverified `SF` push can advance shipment state; account-specific route-push authentication remains unavailable.

`VerifyWaybill` separately authenticates the published `COM_PUSH_CLOUD_PRINT_WAYBILLS` form contract. It URL-encodes the entire original decoded `msgData + timestamp + checkword`, then calculates binary MD5 and Base64, to verify the standard-MD5 signature observed on actual SF pushes; the current standard-MD5 specification uses Java `URLEncoder`, so spaces encode as `+`, `~` as `%7E`, and `*` stays literal. Actual SF callbacks confirmed pre-encoding with no `*` in the signed data; the `*` rule follows that specification and is covered by a distinct regression vector. It does not reuse outbound simple MD5 or fall back between algorithms. It verifies signatures before bounded Base64/PDF decoding, rejects duplicate form/JSON fields and accepts numeric or string page identifiers. The 5 MiB document and 24 MiB form budgets are application limits. No undocumented freshness window is imposed; storage idempotency uses signed document metadata rather than unsigned `requestID/nonce`. Authenticated waybill documents never authorize route events. The receiver returns raw `{"success":"true","msg":""}` only after private persistence.

## H5 OAuth and merchant QR codes

[Official-account OAuth](https://developers.weixin.qq.com/doc/service/guide/h5/auth.html) uses `snsapi_base` for login and payment identity. Optional profile consent uses `snsapi_userinfo` and checks the matching OpenID before accepting a nickname or an HTTPS WeChat avatar. Provider tokens stay on the server. Host session creation, external identity handoff and same-origin login state remain owned by their existing components.

Merchant QR codes continue to point to the manifest-version-independent H5 entry with a shop code, using official Files/Storage. Gateway payment credentials require real configured credentials and HTTPS callback/return domains. No real provider write or real key is used in protocol tests.
