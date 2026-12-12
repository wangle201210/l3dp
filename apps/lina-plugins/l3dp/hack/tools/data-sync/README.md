# L3DP data snapshot replacement

These tools restore a verified L3DP snapshot into an existing deployment. They preserve host governance, existing account passwords, deployment configuration and the application image. They replace all 20 printing tables, file metadata and notices, and copy pricing, account-manager settings and printing dictionaries. They do not merge live transactions.

Preparation runs on Windows, macOS or Linux with Python 3.11+, compatible PostgreSQL client tools, and an existing PostgreSQL instance where the operator can create a temporary database. Use `PGPASSWORD` or `PGPASSFILE`; passwords never become command arguments. Server steps are explicitly Linux Docker Compose operations using Python 3.11+, PyYAML, an existing PostgreSQL container, and deployment `config/` and `data/` bind mounts. The runtime config source, PostgreSQL container/network, database, image user and storage roots are checked against the operation parameters; the current adapter uses the plugin image's root user. Custom config sources or non-root file ownership require an explicit adapter. This reuses the verified Python restore flow without adding a server build toolchain. POSIX output is private; Windows callers should use a directory with an existing private ACL.

```text
python3 apps/lina-plugins/l3dp/hack/tools/data-sync/prepare_snapshot.py --snapshot SNAPSHOT_DIRECTORY --output NEW_PRIVATE_DIRECTORY --pg-host 127.0.0.1 --pg-port 55494 --pg-user postgres
```

The snapshot contains `database.dump`, `files.tar.gz`, `files-manifest.json`, `metadata.json`, `verification.json` and `checksums.sha256`. Verification must report `databaseRestore: passed`, no `missingBusinessFiles` and no `unresolvedFileIds`. Its file manifest maps project-relative paths to `sha256` and `size`. Archive paths map `temp/upload/` to `data/upload/` and `temp/output/.capability-storage/` to `data/plugins/.capability-storage/`. Other layouts require an explicit adapter before proceeding.

Copy the prepared payload, archive and manifest, plus both server scripts, into a new private operation directory. Create `operation.json` using **discovered target values**, for example:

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
  "replacementAuthorized": false,
  "allowClosePending": false
}
```

`relatedContainers` records existing Redis/OpenResty containers so their unchanged state can be checked. All records use the same business rules. Payment, refund and shipment retries retain their snapshot timestamps. Preflight and cutover verify paid statements, payout references and order lines. Cutover checks each removed payment with the gateway using its original number. Authorization flags reflect the current user instruction. Preflight does not require them. Missing role keys, incompatible business identities and schema drift block preflight.

Run in the Linux operation directory:

```text
python3 server_restore.py preflight
python3 server_cutover.py --apply
```

Review `preflight-result.json` before the authorized apply. Apply backs up the stopped deployment, checks payment identity and confirmed closure, restores a fresh staging copy, then switches the database and files. Received funds, changed refund facts, a new active shipment or an unconfirmed close block replacement. It never creates payments, issues refunds, flushes shared Redis, builds images or starts an application against staging.

After apply, verify materials, factories, pricing, contact images, orders, customer original-file access and merchant isolation through public application APIs. Regenerate existing merchant QR codes through the plugin API to use the target domain. Retain the original database, files and `before-*` backup; clean only this operation's disposable databases. Payloads and logs can contain sensitive records and stay outside Git.
