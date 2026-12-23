# l3dp source plugin

`l3dp` contains the printing backend, platform/merchant workspaces and a standalone H5 customer client, replacing the former Mini Program scope. Business rules come from the repository's [requirements](../../../需求.md).

## Scope

- Shops, merchant account mappings, factory process capabilities, materials, permanent customer attribution and owned address books.
- WeChat web OAuth inside WeChat with manual switching to host account login/registration, and host accounts outside WeChat, followed by explicit printing registration confirmation; optional nickname uses the host self-profile API, and phone belongs to the shipping address. Upload and checkout require confirmed registration.
- Actual `STL`, `STP` and `STEP` geometry through the pinned `volume3D` SDK linked directly into the plugin backend, exact-decimal weight/price calculation and one immutable archive per model.
- Confirmed quotation checkout, Sanrun WeChat QR and in-app payments, human review, pre-review/rejected full refunds and persisted recovery.
- Platform-created `SF` pickup requests, factory handover, production progress and explicit completion after delivery.
- Goods-paid commission snapshots, Shanghai natural-week settlements, missed-order catch-up and separate payout references.
- Customer-service conversations, after-sales tickets, order reviews and merchant workspaces.

## Workspaces and pricing

The manifest publishes ten independent platform pages: overview and pricing at the top level; orders/customers/support tickets/order reviews under Orders and Service, factories/materials under Production and Materials, and shops/settlements under Merchants and Finance. Merchant navigation has four top-level pages: shop profile, customer orders, settlement income and platform announcements. Profile and the shop QR code share the first page at `/l3dp/shop`; ordinary sign-in opens this page through the host's existing first-accessible-menu logic. Orders, income and announcements remain separate routes. All l3dp entries precede host menus. Platform accounts and merchant accounts retain their distinct navigation and data boundaries. The `v0.9.0` upgrade retains the four existing merchant menu IDs and grants, and automatically removes the retired groups and QR-only entry; no manual role edit is required for this change. Initial role setup uses official role management; no additional business permission is introduced.

The dashboard returns today/seven-day receipts, refunds, goods receipts, commission, real queues and recent orders in nine fixed aggregate/projection queries. It does not invent capacity utilization or substitute order creation for payment facts. Customer totals and factory loads use current-page batches. Factory suggestions require complete process coverage and available configured queue space, rank by matching city/current queue/ID, return at most 20 candidates and stop with an explicit reason above 500 active factories. Platform staff retain the final assignment decision; this is no automatic dispatch or equipment-capacity estimate.

Orders support date, factory, customer and immutable process filters, scoped state counts and batched production summaries. `GET /platform/orders/export` requires `l3dp:orders:export`, applies the same platform filters and visibility, and rejects more than 10,000 matches. The server produces a spreadsheet-safe CSV with exact integer-fen conversion and Unix-millisecond timestamps; customer contact/address data is excluded.

One versioned `l3dp.pricing` document uses official system configuration and the plugin-scoped host lock. Opening and selected post-processing fees apply per printed piece; shipping and optional expedited fees apply once per order. Defaults are zero/empty. A whole quote reads one policy version. Checkout recomputes every line and goods/shipping/expedited/total amount; a mismatch requires renewed confirmation. Order/item snapshots freeze the policy and selected services; commission excludes shipping and expedited fees. Version-checked configuration updates reject stale editors rather than overwriting a newer policy.

## Official capability boundary

Accounts, sessions, permissions, files, object storage, dictionaries, configuration, locks, scheduling and logs remain official capabilities. The plugin adds no parallel identity, file, announcement, notification or job system. `linapro-extlogin-core` supplies the shared external-identity domain. Merchant announcements consume only the published-content API owned by `linapro-content-notice`; disabling that optional plugin hides the announcement menu and content.

The startup-owned `capability.Services` enters `pluginruntime.Resolve`. It creates one `pricing.Service` from the shared access boundary, `HostConfig()` and `Lock()`, then injects that instance into modeling and the resulting modeling service into ordering. Controllers and jobs reuse this graph; request handlers create no independent owners or node-local pricing cache.

All business tables use `plugin_l3dp_`. The schema has 19 tables and 40 explicit indexes; generated `DAO`, `DO` and entities must be regenerated through the native command. This is a single-platform, Chinese-only source plugin with `i18n.enabled: false`.

## Native commands

Run commands from the repository root; see the [host setup](../../../README.md) for database and frontend prerequisites. Backend builds require the native SDK setup described below on macOS or Linux. The pinned SDK does not support Windows native linking.

```text
make dao dir=apps/lina-plugins/l3dp/backend
make ctrl dir=apps/lina-plugins/l3dp/backend
make plugins.check
make lint dir=apps/lina-plugins/l3dp plugins=1
make dev LINA_CORE_PORT=19120 LINA_VBEN_PORT=15667
```

The model adapter enforces `100 MiB` (`104857600` bytes) per file and keeps `500 MiB` (`524288000` bytes) for distinct sources in one order. Repeated selections and print quantities do not multiply source bytes. Models use the host's private plugin storage. Other plugins retain their attachment policy.

`model.retentionDays` defaults to 30. Restart the backend after changing it. The hourly job removes inactive files in batches, counting from the later of the last upload and the most recent completed order. Previews and unpaid orders do not renew retention. Unquoted orders are cancelled. Payable orders go through payment expiry and reconciliation before removal on a later scan. Paid fulfillment, pending refunds, active parsing and unclosed linked tickets protect files. Order snapshots and historical file-center copies remain intact. Customers can upload retired models again.

Copy `manifest/config/config.example.yaml` to its ignored `config.yaml` and supply deployment credentials there. Never commit real secrets, payment keys or `SF` credentials. Edit commercial charges through the versioned pricing page.

Starting with `v0.14.0`, the payment window is fixed at 72 hours after placement. The plugin ignores the former `orders.paymentTTL` setting. After the upgrade applies `013-l3dp-order-expiry.sql`, the minute job marks overdue orders as expired once it verifies nonpayment and closes any outstanding payment. Existing unpaid orders use the same limit from their original creation time, preserving any earlier deadline. Uncertain payments block new attempts while reconciliation continues. Customers, merchants and operators can filter their own visible orders on the expired orders tab.

All three source extensions use the [in-process SDK adapter](backend/internal/service/modeling/internal/geometry/README.md). The plugin directly calls `volume3D.Calculate` at revision `0badf4a6c341b968c66ba89743a1a05b0c797613`, using the already verified source bytes. Build the host with `Go 1.26+`, `CGO`, `Gmsh 4.15.2`/`OpenCASCADE` and `Manifold 3.3.2`; there is one `lina` application executable. Native libraries and license notices are packaged with the image. For local macOS development, prepare a clean pinned SDK checkout and use a temporary modfile to point the SDK dependency at that checkout without changing the module cache.

The plugin defaults to fast STL measurement. Set `model.strictSTL: true` in the plugin configuration and restart the backend for strict validation of subsequent parses.

If fast measurement fails, non-strict mode first attempts an estimate for STL files with up to 2,000,000 faces. A successful estimate returns immediately. Otherwise strict measurement runs, followed by bounded local repair if needed. The maximum spread across two grid resolutions, three axes and overlap-corrected signed volumes is 1%. This checks consistency only. The intended design volume of a damaged mesh is unknown. These quotes carry `estimated=true`, `watertight=false` and a parser version ending in `-estimate`. Review the original after payment.

`STP` and `STEP` share the independent `model.strictCAD` setting. By default the plugin imports solids directly and sums their volumes, counting overlap multiple times in quotes. Set it to `true` and restart the backend to measure the Boolean union for subsequent parses. Existing model measurements and order snapshots remain unchanged.

STL explicitly uses millimeters; STP/STEP honor source units. Union volume describes solid geometry, not slicer infill/support consumption. The native SDK cannot interrupt an active calculation: the model service checks cancellation/deadlines before and after it returns, discards expired results and holds its single execution permit until calculation actually ends. Native-library crashes can terminate the host process. File timeouts or invalid measurements retain the bounded file retry budget; storage and SDK runtime faults retain platform backoff.

After standalone registration, pending models are immediately submitted to the model service's shared `GoFrame grpool`, with admission limited to `16` running or queued model IDs. All parsing entries share a single execution permit. Tasks copy only tracing, never request or transaction context; registration inside a caller transaction waits for minute-based recovery after commit. Existing states, version claims and retry backoff remain authoritative. Saturation or submission failure leaves durable pending work for recovery, without changing payment/shipping cadence or adding a task table. Peak memory per file depends on whole-file reads and native geometry allocations in the host process; the per-file ceiling is `100 MiB` and the distinct-source order ceiling remains `500 MiB`.

Backend tests use the isolated `l3dp_test` database on port `55494` by default; override `L3DP_TEST_DATABASE` for another dedicated test database and install its schema first. Most fixtures roll back; immediate-parsing fixtures create their own records and clean them after background work ends. Native SDK dependencies must be prepared before running the tests. The following macOS/Linux example assumes a prepared temporary modfile as described in the geometry guide:

```text
GOWORK=off CGO_ENABLED=1 go -C apps/lina-plugins/l3dp test -modfile=/absolute/l3dp-native.mod ./backend/... -count=1
```

Plugin browser cases live in `hack/tests/e2e/`; use the official `lina-e2e` runner and a dedicated test database. See the geometry guide for SDK revision, native dependency provenance, limits and licensing notices.

## Remaining integration boundaries

Actual public-account OAuth, Sanrun payments/refunds and production `SF` credentials need live account validation. Merchant QR codes are generated locally and point to the stable H5 entry. Local protocol tests exercise request and callback signatures against controlled HTTP fixtures; they do not move real funds. `SF` progress uses authenticated queries; unverified pushes are rejected.

The actual official `SF` sandbox was validated on `2026-12-03` for creation, original-order lookup, routes and cancellation. This account uses simple-MD5 authentication. Production requires the matching checkword and production endpoint, carrier activation and cloud-print approval or an approved exemption. See [SF setup](../../../顺丰接入.md); sandbox routes are simulated data, not real parcel delivery.

Signed cloud-print PDF pushes are accepted at `POST /x/l3dp/api/v1/callbacks/sf-waybills`. The callback correlates an existing waybill, persists privately with shared locking and immutable replay checks, then returns SF's string-valued acknowledgement. Platform order-read APIs provide bounded metadata and attachment downloads; no document table, customer download permission or automatic shipping transition is added. Actual SF sandbox pushes through the configured public callback and private downloads were verified on `2026-12-03`; production activation and a product entry for active PDF generation remain pending.

The file owner publishes `OpenMine` and `EnsureMineVisible`. New uploads keep one customer-scoped private archive. Host file imports still require uploader and tenant ownership. Customer conversations accept text only; the active conversation refreshes every five seconds and stops when closed or left. These operations grant no management role. Announcement attachment IDs do not grant ordinary readers download permission.

The current workspace uses real business queues and the official personal inbox. Automated payment/refund/shipment/settlement/support notifications are not implemented: `notifycap.Send` requires a current user and does not provide system-publisher/idempotent-delivery semantics. That gap is recorded in the [reuse audit](../../../官方能力复用核对.md); no fake messages, extra inbox, outbox, delivery markers or notification cron were added.

Platform and merchant order entries, tabs and rows show account-specific unread activity dots. The server paginates unread orders first after applying filters. Once details are displayed, only the observed activity version is acknowledged for that account; merchant reads do not clear platform or other members' dots. Native UI components and public tab-icon extensions stay inside the plugin. Navigation, tab activation, explicit refresh/filter actions and successful read acknowledgements refresh the dots. Idle pages do not poll or refresh tables, and unfinished filter edits or open details remain undisturbed.

This iteration uses Chinese only. Per the user's instruction, the official i18n scanner's single-language false positives remain recorded without changing its implementation. See [implementation progress](../../../实现进度.md) for current acceptance evidence and open items.

## H5 customer client

Host-issued login tokens are persisted for reopening the same site within the existing host session lifetime. Expired access tokens use the host refresh endpoint; network/server failures retain credentials, while sign-out or definitive authentication rejection clears them. Passwords are never stored, and the host's expiry and revocation rules remain authoritative.

The standalone Vue 3 / Ant Design Vue client lives in `frontend/client`. Its build emits relative resource references; the stable HTML entry resolves them through the official source-plugin `public_assets` gateway while preserving hash routing at the stable page URL. It has no administrator shell or menus.

Run `make build dir=apps/lina-plugins/l3dp` to generate embedded client assets. Use the backend built by the Dockerfile, or configure the pinned native SDK source replacement and CGO environment before building a local backend. Ordinary `make dev` does not prepare native dependencies or run source-plugin asset build commands. The asset build reuses installed host frontend dependencies and changes no host lock file. For local frontend-only editing, `pnpm --dir apps/lina-plugins/l3dp/frontend/client dev` starts port `15668` with API proxies to `19120`.

Open `http://127.0.0.1:15667/x/l3dp/h5` (or core port `19120`). Merchant links append `?shopCode=YOUR_CODE`. The stable entry directly returns HTML. Navigation, refresh and OAuth returns keep `/x/l3dp/h5` in the address bar; only script/style resources use official versioned URLs. No HTML base element redirects fragment anchors. Merchant QR codes use the same stable entry. Configure `h5.siteUrl` with the deployed public origin; HTTPS is required outside local development.

Inside WeChat the client offers public-account web OAuth and manual switching to host account login/registration; users can switch back to WeChat login. OAuth exchanges a one-time official handoff for host tokens. Outside WeChat the client uses host account login/registration. Both paths require explicit printing registration confirmation. The My page keeps identity, precise order-status totals and service links; nickname editing and sign-out live at `#/profile`. Status cards open orders with the matching existing status filter; invalid filter values fall back to all orders. Payments use Sanrun WeChat QR or optional in-app `WX_JSAPI` with a separate payer authorization; displaying a QR code or returning from a redirect never declares success. See the [Sanrun integration guide](../../../三润支付接入.md). Live credentials, authorized domains and real payment validation remain deployment prerequisites. See the [H5 integration guide](../../../H5客户端接入.md).


## GitHub container image

The `L3DP Image` workflow builds `linux/amd64` on GitHub Actions and publishes `ghcr.io/wangle201210/l3dp:latest` plus a `sha-<commit>` tag. It runs on relevant `main` pushes or manual dispatch and authenticates to GHCR with the workflow token. The plugin-owned [Dockerfile](hack/docker/Dockerfile) prepares the pinned native SDK and runs the official `make build` entry for the host, plugin and production admin/H5 assets. The Debian runtime contains the single `lina` application executable, required native libraries and license notices. Local deployment credentials are excluded, and the server only pulls and runs the image; it performs no builds. This workflow does not run browser E2E tests.

```text
gh workflow run l3dp-image.yml --ref main --repo wangle201210/l3dp
docker pull --platform linux/amd64 ghcr.io/wangle201210/l3dp:latest
```

The container listens on `9120`. Mount your host configuration under `GF_GCFG_PATH` and the plugin configuration at `<GF_GCFG_PATH>/plugins/l3dp/config.yaml`. Configure PostgreSQL and initialize the chosen database with the official `init --confirm=init` command before starting the HTTP service. Image defaults enable external login, published announcements and `l3dp` without mock data. Payment/SF credentials, public callback URLs and the JWT secret remain deployment configuration. New GHCR packages may require an authenticated pull according to their package visibility.


## Model preview

The uploaded-model list and the admin Customer → Models dialog open real 3D previews with drag rotation, wheel/pinch zoom, reset and automatic rotation. Existing Ant components and lazily loaded Three.js provide the viewer; it never supplies pricing metrics or changes source files. Registration stores an original filename snapshot, while older records fall back to the model ID.

Manual previews support parsed STL, STP and STEP files up to `100 MiB`. The viewer accepts up to 2 million STL triangles or 1 million CAD display triangles across up to 4096 mesh groups. Automatic source downloads are limited to 32 MiB and, for STL, 500000 triangles. The H5 client can generate thumbnails of larger models from local copies. When the source is missing, open the model manually to download it first.

The H5 client saves 256×256 front-view PNGs separately in the browser. For the same account, a matching file ID and version in the authorized list allow direct display without downloading or decoding the original. The cache keeps up to 100 images totaling at most 16 MiB for 100 days. Deletion and logout clear the corresponding images. Admin thumbnails remain local to the current list.

After registration or download, the customer H5 app stores original files in `IndexedDB` by account and model, without device paths. When reading a local original, thumbnail generation and interactive previews send `If-None-Match`. The server rechecks access, readiness and the original digest before returning `304` or streaming the original. An online connection is required. The browser keeps up to 100 recent writes totaling at most 1 GiB. Copies expire 100 days after they are saved. Model deletion and logout clear the corresponding entries. If persistent storage is blocked the app can temporarily reuse the last file in memory.

The server streams the authorized immutable original without converting or caching preview meshes. A browser Web Worker uses the Three loader for ordinary STL files. For binary STL files above 500000 triangles it extracts all original vertices and lets the GPU shade each facet. CAD previews load the pinned `occt-import-js 0.0.23` OpenCascade WebAssembly on demand and normalize units to millimeters. The worker terminates after mesh transfer, on close, replacement or cancellation, or after 60 seconds of decoding. The CAD kernel can still exceed device memory. The viewer never substitutes another shape. Upload limits remain 100 MiB per file and 500 MiB per order. Server measurements and quotes are independent of the display mesh. See [browser dependency notices](THIRD_PARTY_NOTICES.md).


## Dedicated account manager

The platform maintains one shared contact card under “Orders and services → Account manager”, with a name, position, phone, email and WeChat QR image. Customers open it from the H5 “My → Dedicated account manager” entry. Management requires `l3dp:account-manager:read/write`; all ordinary customers see the same published information without manager accounts or assignment records. QR uploads accept PNG, JPEG or WebP up to 5MiB and are published only after saving the contact card; clearing the image also requires saving. The feature reuses host configuration, locks, files and storage, adds no business table and displays an empty state before configuration.


## Data synchronization skill

Use the project [$l3dp-data-sync](../../../.agents/skills/l3dp-data-sync/SKILL.md) skill to restore a verified business snapshot into an existing deployment. Reusable preparation, isolated verification and cutover tools live under [hack/tools/data-sync](hack/tools/data-sync/README.md); target credentials, configuration and rollback data are preserved.
