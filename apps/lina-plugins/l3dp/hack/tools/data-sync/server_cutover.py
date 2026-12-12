"""Activate a verified replacement; preserve original database/files and restore them on failure."""

import sys, datetime, hashlib, hmac, importlib.util, json, os, pathlib, re, secrets, shutil, subprocess, tarfile, time, urllib.error, urllib.parse, urllib.request

if not __debug__:
    raise SystemExit(
        "Run without Python optimization; restore checks must remain enabled"
    )


def requires_gateway_lookup(payment):
    """Local sample numbers have no corresponding Sanrun transaction."""
    return not str(payment["payment_no"]).startswith(("DEMO_", "L3DP_DEMO_"))


def main():
    if sys.argv[1:] != ["--apply"]:
        raise SystemExit(
            "Usage: server_cutover.py --apply (requires explicit replacement authorization)"
        )
    import yaml

    OPS = pathlib.Path(__file__).resolve().parent
    spec = importlib.util.spec_from_file_location("stage", OPS / "server_restore.py")
    M = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(M)
    BASE = M.BASE
    DATABASE = M.DATABASE
    APP_SERVICE = M.APP_SERVICE
    APP_CONTAINER = M.APP_CONTAINER
    assert (
        M.SETTINGS.get("replacementAuthorized") is True
    ), "Replacement scope is not authorized in this operation"
    assert (OPS / "preflight-result.json").exists()
    os.umask(0o077)
    STAMP = datetime.datetime.now(datetime.timezone.utc).strftime("%Y%m%d_%H%M%S")
    OLD_DB = "l3dp_before_sync_" + STAMP + "_" + secrets.token_hex(3)
    BEFORE = OPS / ("before-" + STAMP)
    BEFORE.mkdir(mode=0o700)
    OLD_DATA = OPS / ("original-data-" + STAMP)
    CONFIG_HASHES = {
        str(p.relative_to(BASE / "config")): hashlib.sha256(p.read_bytes()).hexdigest()
        for p in (BASE / "config").rglob("*")
        if p.is_file()
    }
    RELATED = {}
    for n in dict.fromkeys([M.PG_CONTAINER] + M.SETTINGS.get("relatedContainers", [])):
        x = json.loads(subprocess.check_output(["docker", "inspect", n]))[0]
        RELATED[n] = {"id": x["Id"], "startedAt": x["State"]["StartedAt"]}
    IMAGE = json.loads(subprocess.check_output(["docker", "inspect", APP_CONTAINER]))[
        0
    ]["Image"]
    shutil.copytree(BASE / "config", BEFORE / "config")
    shutil.copy2(BASE / "docker-compose.yml", BEFORE / "docker-compose.yml")

    def provider_cleanup():
        M.check_paid_settlements(DATABASE, M.DATA)
        M.check_financial_drift(
            M.DATA,
            M.rows(DATABASE, "plugin_l3dp_payment"),
            M.rows(DATABASE, "plugin_l3dp_refund"),
            M.rows(DATABASE, "plugin_l3dp_shipment"),
        )

        def http(method, path, body=None, headers=None):
            req = urllib.request.Request(
                cfg["baseUrl"].rstrip("/") + path,
                data=body,
                method=method,
                headers=headers or {},
            )
            try:
                with urllib.request.urlopen(req, timeout=20) as r:
                    return r.status, json.loads(r.read(2 * 1024 * 1024))
            except urllib.error.HTTPError as e:
                return e.code, json.loads(e.read(2 * 1024 * 1024))

        incoming = {p["payment_no"] for p in M.DATA["plugin_l3dp_payment"]}
        removed = [
            p
            for p in M.rows(DATABASE, "plugin_l3dp_payment")
            if p["payment_no"] not in incoming
        ]
        assert not any(
            p["status"] == "success" or p["paid_at"] for p in removed
        ), "New removed payment has received funds; cutover requires review"
        removed = [p for p in removed if requires_gateway_lookup(p)]
        if not removed:
            return []
        cfg = yaml.safe_load((BASE / "config/plugins/l3dp/config.yaml").read_text())[
            "integration"
        ]["sanrun"]
        status, reply = http(
            "POST",
            "/oauth/token",
            json.dumps(
                {"appKey": cfg["appKey"], "appSecret": cfg["appSecret"]}
            ).encode(),
            {"Content-Type": "application/json", "Accept": "application/json"},
        )
        assert (
            status == 200
            and reply.get("accessToken")
            and reply.get("tokenType") == "app"
        ), "Provider authentication unavailable"
        token = reply["accessToken"]

        def signed(method, path):
            stamp = str(int(time.time()))
            nonce = secrets.token_hex(16)
            signature = hmac.new(
                cfg["signSecret"].encode(),
                "\n".join([cfg["appId"], stamp, nonce, method, path, ""]).encode(),
                hashlib.sha256,
            ).hexdigest()
            return http(
                method,
                path,
                None,
                {
                    "Authorization": "Bearer " + token,
                    "Accept": "application/json",
                    "X-Pay-App-Id": cfg["appId"],
                    "X-Pay-Timestamp": stamp,
                    "X-Pay-Nonce": nonce,
                    "X-Pay-Signature": signature,
                },
            )

        audit = []
        for payment in removed:
            path = "/api/pay/v1/orders/" + urllib.parse.quote(
                payment["payment_no"], safe=""
            )
            status, reply = signed("GET", path)
            entry = {
                "paymentId": payment["id"],
                "orderId": payment["order_id"],
                "paymentNo": payment["payment_no"],
            }
            if status == 404:
                assert (
                    reply.get("error") == "订单不存在"
                ), "Provider absence was not canonical"
                entry["providerState"] = "absent"
            else:
                assert status == 200, "Provider query failed"

                def check_order(reply):
                    order = reply.get("order", {})
                    assert (
                        order.get("appId") == cfg["appId"]
                        and order.get("mchNo") == cfg["merchantNo"]
                    )
                    assert (
                        order.get("mchOrderNo") == payment["payment_no"]
                        and order.get("amount") == payment["amount_fen"]
                    )
                    assert (
                        order.get("state") != "success"
                    ), "New payment has received funds; cutover requires review"
                    return order

                order = check_order(reply)
                entry["before"] = order.get("state")
                if order.get("state") not in ["closed", "failed"]:
                    assert (
                        M.SETTINGS.get("allowClosePending") is True
                    ), "Closing pending payments is not authorized"
                    status, reply = signed("POST", path + "/close")
                    assert status == 200, "Provider did not confirm closure"
                    order = check_order(reply)
                    assert order.get("state") in [
                        "closed",
                        "failed",
                    ], "Provider did not close payment"
                    status, reply = signed("GET", path)
                    assert status == 200
                    order = check_order(reply)
                    assert order.get("state") in ["closed", "failed"]
                    entry["closedBySync"] = True
                entry["providerState"] = order.get("state")
            audit.append(entry)
            M.save("provider-cleanup.json", audit)
        return audit

    db_swapped = False
    data_swapped = False
    try:
        subprocess.run(
            [
                "docker",
                "compose",
                "-f",
                str(BASE / "docker-compose.yml"),
                "stop",
                "-t",
                "30",
                APP_SERVICE,
            ],
            check=True,
        )
        M.dump(DATABASE, BEFORE / "database.dump")
        with tarfile.open(BEFORE / "data.tar.gz", "w:gz") as archive:
            archive.add(BASE / "data", arcname="data")
        M.save(
            "before.json",
            {"backup": str(BEFORE), "retainedDatabase": OLD_DB, "oldImageId": IMAGE},
        )
        print("Current production database, files and config backed up", flush=True)
        cleanup = provider_cleanup()
        print(
            json.dumps(
                {
                    "removedPaymentsChecked": len(cleanup),
                    "paymentsClosed": sum(bool(p.get("closedBySync")) for p in cleanup),
                }
            ),
            flush=True,
        )
        # Restore a fresh stopped-state copy so all production users, credentials, roles and host governance survive.
        M.create_stage(BEFORE / "database.dump")
        admin = M.query(
            DATABASE,
            "SELECT to_jsonb(password) FROM sys_user WHERE username='admin' AND tenant_id=0",
        )
        sql, plan = M.build_sql(M.STAGE)
        (OPS / "final-restore.sql").write_text(sql)
        M.execute(M.STAGE, sql, "final-apply")
        checks = M.verify(M.STAGE, OPS / "staged-data")
        assert admin == M.query(
            M.STAGE,
            "SELECT to_jsonb(password) FROM sys_user WHERE username='admin' AND tenant_id=0",
        )
        M.execute(M.STAGE, "ANALYZE;", "analyze")
        M.save(
            "final-staging-verification.json",
            {**checks, **plan, "administratorCredentialPreserved": True},
        )
        M.execute(
            "postgres",
            "SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname IN ("
            + M.lit(DATABASE)
            + ","
            + M.lit(M.STAGE)
            + ") AND pid<>pg_backend_pid();",
            "disconnect",
        )
        M.execute(
            "postgres",
            "ALTER DATABASE "
            + M.ident(DATABASE)
            + " RENAME TO "
            + M.ident(OLD_DB)
            + ";",
            "retain-original-db",
        )
        M.execute(
            "postgres",
            "ALTER DATABASE "
            + M.ident(M.STAGE)
            + " RENAME TO "
            + M.ident(DATABASE)
            + ";",
            "activate-restored-db",
        )
        db_swapped = True
        (BASE / "data").rename(OLD_DATA)
        (OPS / "staged-data").rename(BASE / "data")
        data_swapped = True
        assert CONFIG_HASHES == {
            str(p.relative_to(BASE / "config")): hashlib.sha256(
                p.read_bytes()
            ).hexdigest()
            for p in (BASE / "config").rglob("*")
            if p.is_file()
        }
        subprocess.run(
            [
                "docker",
                "compose",
                "-f",
                str(BASE / "docker-compose.yml"),
                "up",
                "-d",
                "--force-recreate",
                "--no-build",
                "--no-deps",
                "--pull",
                "never",
                APP_SERVICE,
            ],
            check=True,
        )
        deadline = time.monotonic() + 45
        while True:
            try:
                with urllib.request.urlopen(
                    M.SETTINGS.get("healthURL", "http://127.0.0.1:19120/x/l3dp/h5"),
                    timeout=3,
                ) as r:
                    assert r.status == 200
                    break
            except Exception:
                if time.monotonic() > deadline:
                    raise
                time.sleep(1)
        x = json.loads(subprocess.check_output(["docker", "inspect", APP_CONTAINER]))[0]
        assert x["Image"] == IMAGE and x["State"]["Running"]
        for n, old in RELATED.items():
            x = json.loads(subprocess.check_output(["docker", "inspect", n]))[0]
            assert x["Id"] == old["id"] and x["State"]["StartedAt"] == old["startedAt"]
        result = {
            "activated": True,
            "backup": str(BEFORE),
            "retainedDatabase": OLD_DB,
            "retainedFiles": str(OLD_DATA),
            "tableCounts": checks["tableCounts"],
            "modelsVerified": checks["modelArchiveHashesVerified"],
            "fileRecordsVerified": checks["activeFileBytesVerified"],
            "administratorCredentialPreserved": True,
            "runtimeConfigPreserved": True,
            "imageUnchanged": True,
            "relatedServicesUnchanged": True,
            "sourceUserRemap": plan["userIdMap"],
            "deferredRecovery": plan["deferredRecovery"],
        }
        M.save("result.json", result)
        print(json.dumps(result), flush=True)
    except BaseException:
        # Only databases and directories owned by this operation are renamed; original production bytes are retained.
        if M.query(
            "postgres",
            "SELECT to_jsonb(exists(SELECT 1 FROM pg_database WHERE datname="
            + M.lit(OLD_DB)
            + "))",
        ):
            subprocess.run(
                [
                    "docker",
                    "compose",
                    "-f",
                    str(BASE / "docker-compose.yml"),
                    "stop",
                    "-t",
                    "30",
                    APP_SERVICE,
                ],
                check=False,
            )
            M.execute(
                "postgres",
                "SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname="
                + M.lit(DATABASE)
                + " AND pid<>pg_backend_pid();",
                "rollback-disconnect",
            )
            if db_swapped:
                M.execute(
                    "postgres",
                    "ALTER DATABASE "
                    + M.ident(DATABASE)
                    + " RENAME TO "
                    + M.ident(M.STAGE)
                    + ";",
                    "rollback-new-db",
                )
            M.execute(
                "postgres",
                "ALTER DATABASE "
                + M.ident(OLD_DB)
                + " RENAME TO "
                + M.ident(DATABASE)
                + ";",
                "rollback-original-db",
            )
        if OLD_DATA.exists():
            if (BASE / "data").exists():
                (BASE / "data").rename(OPS / ("failed-new-data-" + STAMP))
            OLD_DATA.rename(BASE / "data")
        subprocess.run(
            [
                "docker",
                "compose",
                "-f",
                str(BASE / "docker-compose.yml"),
                "up",
                "-d",
                "--force-recreate",
                "--no-build",
                "--no-deps",
                "--pull",
                "never",
                APP_SERVICE,
            ],
            check=False,
        )
        raise


if __name__ == "__main__":
    main()
