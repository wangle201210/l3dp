# l3dp source plugin

`l3dp` contains the printing business backend and the platform/merchant Web pages. The Mini Program pages are outside this iteration; customer APIs are included. Business rules come from the repository's [requirements](../../../需求.md).

## Scope

- Shops, merchant account mappings, factories, materials, customer attribution and owned address books.
- WeChat login followed by explicit registration confirmation; optional nickname uses the host self-profile API, and phone belongs to the shipping address. Upload and checkout require confirmed registration.
- Actual `STL`, `OBJ`, core `3MF`, `STP` and `STEP` geometry; exact-decimal weight/price calculation and one immutable model archive.
- Confirmed quotation checkout, `WeChat Pay v3`, human review, pre-review/rejected full refunds and persisted recovery.
- Platform-created `SF` pickup requests, factory handover, production progress and explicit completion after delivery.
- Goods-paid commission snapshots, Shanghai natural-week settlements, missed-order catch-up and separate payout references.
- Customer-service conversations, after-sales tickets, order reviews, platform and merchant workspaces.

## Official capability boundary

Host accounts, sessions, permissions, files, object storage, dictionaries, scheduling and logs remain official capabilities. The plugin adds no parallel identity, file, announcement or job system. `linapro-extlogin-core` supplies the shared external-identity domain. Merchant announcements consume only the published-content API owned by `linapro-content-notice`; disabling that optional plugin hides the announcement tab.

All business tables use `plugin_l3dp_`; generated `DAO`, `DO` and entities must be regenerated through the native command. This is a single-platform, Chinese-only source plugin with `i18n.enabled: false`.

## Native commands

Run commands from the repository root; see the [host setup](../../../README.md) for database and frontend prerequisites. On Windows use the corresponding `make.cmd` entry.

```text
make dao dir=apps/lina-plugins/l3dp/backend
make ctrl dir=apps/lina-plugins/l3dp/backend
make plugins.check
make lint dir=apps/lina-plugins/l3dp plugins=1
make dev LINA_CORE_PORT=19120 LINA_VBEN_PORT=15667
```

Set the official runtime parameter `sys.upload.maxSize` to `500` in system parameter settings. This parameter overrides static `upload.maxSize`, so a static fallback alone does not override a fresh database's default. Both a single model upload and the sum of distinct model source files in one order are limited to `500 MiB` (`524288000` bytes); repeated selections and print quantities do not multiply source bytes. The plugin cannot be configured above this ceiling.

Copy the plugin's `manifest/config/config.example.yaml` to its ignored `config.yaml` and supply deployment credentials there. Never commit real application secrets, payment keys or `SF` credentials. Charges and payment expiry are deployment configuration; no unconfirmed timeout is enabled by default.

`STP`/`STEP` require the [isolated geometry worker](geometry/README.md). Backend tests use the isolated database named `l3dp_test` on port `55494` by default; override `L3DP_TEST_DATABASE` for another dedicated test database. Install the business schema there before running database tests. The tests roll back their fixtures.

```text
go -C apps/lina-plugins/l3dp test ./backend/... -count=1
```

Set `L3DP_STEP_PYTHON` to the isolated interpreter to include real `STEP` tests. Plugin-local browser cases live in `hack/tests/e2e/`; use the official `lina-e2e` runner and a dedicated test database.

## Remaining integration boundaries

Actual WeChat login/payment/refunds, production `SF` credentials and published Mini Program codes need live account validation. Local protocol tests exercise genuine signatures and encrypted callbacks against controlled HTTP fixtures; they do not move real funds. `SF` progress uses authenticated queries; unverified pushes are rejected.

The file owner now publishes `OpenMine` and `EnsureMineVisible`. Customer upload uses the existing host upload capability; model registration and customer attachment references require exact uploader and tenant ownership. These operations grant no management role. Announcement attachment IDs still do not grant ordinary readers file-download permission.

This iteration uses Chinese only. Per the user's instruction, the official i18n scanner's single-language false positives are recorded and its implementation is left untouched.

See [implementation progress](../../../实现进度.md) for current acceptance evidence and open items.
