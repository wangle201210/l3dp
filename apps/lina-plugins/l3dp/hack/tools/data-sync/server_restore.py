"""Prepare and verify an isolated L3DP restore on an existing Linux Docker/PostgreSQL host."""

import copy, datetime, hashlib, json, os, pathlib, re, shutil, subprocess, sys, tarfile
import urllib.parse

if not __debug__:
    raise SystemExit(
        "Run without Python optimization; restore checks must remain enabled"
    )

import yaml


def validate_target(settings, app, postgres, config):
    root = pathlib.Path(settings["deploymentRoot"]).resolve()
    assert app["Config"].get("User", "") in [
        "",
        "0",
        "root",
        "0:0",
        "root:root",
    ], "Non-root application needs an explicit file-ownership adapter"
    labels = app["Config"].get("Labels") or {}
    assert (
        pathlib.Path(labels.get("com.docker.compose.project.working_dir", "")).resolve()
        == root
    ), "Application belongs to another Compose deployment"
    assert labels.get("com.docker.compose.service") == settings.get(
        "applicationService", "l3dp"
    ), "Application container and Compose service differ"
    mounts = {m["Destination"]: m for m in app.get("Mounts", [])}
    for destination, relative in [("/run/linapro", "config"), ("/app/data", "data")]:
        mount = mounts.get(destination, {})
        assert (
            mount.get("Type") == "bind"
            and pathlib.Path(mount.get("Source", "")).resolve() == root / relative
        ), "Deployment bind mount differs from operation target"
    env = dict(v.split("=", 1) for v in app["Config"].get("Env", []) if "=" in v)
    assert not env.get(
        "GF_GCFG_DATA"
    ), "Inline config override needs an explicit adapter"
    assert not any(
        k.startswith("GF_DATABASE_DEFAULT_") and k != "GF_DATABASE_DEFAULT_LINK"
        for k in env
    ), "Database component overrides need an explicit adapter"
    assert (
        env.get("GF_GCFG_PATH", "").rstrip("/") == "/run/linapro"
    ), "Application config source is not the inspected mount"
    assert env.get("GF_GCFG_FILE", "config.yaml") in [
        "config",
        "config.yaml",
    ], "Unsupported config file override"
    link = env.get("GF_DATABASE_DEFAULT_LINK") or config["database"]["default"]["link"]
    match = re.fullmatch(r"pgsql:([^:]+):.*@tcp\(([^)]+)\)/([^?]+)(?:\?.*)?", link)
    assert (
        match
        and match[1] == settings["databaseOwner"]
        and match[3] == settings["database"]
    ), "Operation database differs from runtime configuration"
    host, port = match[2].rsplit(":", 1)
    names = {postgres.get("Name", "").lstrip("/")}
    shared = set(app.get("NetworkSettings", {}).get("Networks", {})) & set(
        postgres.get("NetworkSettings", {}).get("Networks", {})
    )
    for network in shared:
        info = postgres["NetworkSettings"]["Networks"][network]
        names.update(info.get("Aliases") or [])
        names.add(info.get("IPAddress", ""))
    pg_env = dict(
        v.split("=", 1) for v in postgres["Config"].get("Env", []) if "=" in v
    )
    assert (
        shared and host in names and port == pg_env.get("PGPORT", "5432")
    ), "PostgreSQL container differs from runtime connection"
    assert (
        env.get("GF_UPLOAD_PATH") or config.get("upload", {}).get("path")
    ) == "/app/data/upload", "Upload root needs an explicit layout adapter"
    assert (
        config.get("plugin", {}).get("dynamic", {}).get("storagePath")
        == "/app/data/plugins"
    ), "Plugin storage root needs an explicit layout adapter"
    health = urllib.parse.urlsplit(
        settings.get("healthURL", "http://127.0.0.1:19120/x/l3dp/h5")
    )
    ports = {
        int(v["HostPort"])
        for group in app.get("NetworkSettings", {}).get("Ports", {}).values()
        if group
        for v in group
    }
    assert (
        health.scheme == "http"
        and health.hostname in ["localhost", "127.0.0.1", "::1"]
        and health.port in ports
        and health.path == "/x/l3dp/h5"
    ), "Health check is not bound to the application port"


os.umask(0o077)
OPS = pathlib.Path(__file__).resolve().parent
SETTINGS = json.loads((OPS / "operation.json").read_text())
BASE = pathlib.Path(SETTINGS["deploymentRoot"]).resolve()
DATABASE = SETTINGS["database"]
PG_CONTAINER = SETTINGS["postgresContainer"]
DB_OWNER = SETTINGS["databaseOwner"]
APP_SERVICE = SETTINGS.get("applicationService", "l3dp")
APP_CONTAINER = SETTINGS.get("applicationContainer", APP_SERVICE)
STAGE = SETTINGS["stageDatabase"]
assert BASE.is_absolute() and (BASE / "docker-compose.yml").is_file()
assert re.fullmatch(r"[a-z0-9_]{1,63}", DATABASE) and DATABASE not in [
    "postgres",
    "template0",
    "template1",
]
assert re.fullmatch(r"l3dp_sync_[a-z0-9_]{1,53}", STAGE) and STAGE != DATABASE
PG = json.loads(subprocess.check_output(["docker", "inspect", PG_CONTAINER]))[0]
ADMIN = dict(v.split("=", 1) for v in PG["Config"]["Env"])["POSTGRES_USER"]
APP = json.loads(subprocess.check_output(["docker", "inspect", APP_CONTAINER]))[0]
validate_target(
    SETTINGS, APP, PG, yaml.safe_load((BASE / "config/config.yaml").read_text())
)
DATA = json.loads((OPS / "payload-private.json").read_text())
ORDER = [
    "plugin_l3dp_shop",
    "plugin_l3dp_factory",
    "plugin_l3dp_material",
    "plugin_l3dp_customer",
    "plugin_l3dp_shop_user",
    "plugin_l3dp_address",
    "plugin_l3dp_model",
    "plugin_l3dp_settlement",
    "plugin_l3dp_order",
    "plugin_l3dp_order_item",
    "plugin_l3dp_order_event",
    "plugin_l3dp_payment",
    "plugin_l3dp_refund",
    "plugin_l3dp_shipment",
    "plugin_l3dp_shipment_event",
    "plugin_l3dp_settlement_item",
    "plugin_l3dp_service_ticket",
    "plugin_l3dp_service_message",
    "plugin_l3dp_order_review",
    "plugin_l3dp_order_read",
]
assert set(ORDER) == {t for t in DATA if t.startswith("plugin_l3dp_")}


def ident(s):
    assert re.fullmatch(r"[a-z0-9_]+", s)
    return '"' + s + '"'


def lit(s):
    return "'" + str(s).replace("'", "''") + "'"


def command(args, **kwargs):
    r = subprocess.run(args, capture_output=True, **kwargs)
    if r.returncode:
        (OPS / "operation-error.log").write_bytes(
            r.stdout + r.stderr
            if isinstance(r.stdout, bytes)
            else (r.stdout + r.stderr).encode()
        )
        raise RuntimeError("Operation failed; details saved privately")
    return r.stdout


def query(db, sql):
    return json.loads(
        command(
            [
                "docker",
                "exec",
                PG_CONTAINER,
                "psql",
                "-U",
                ADMIN,
                "-d",
                db,
                "-XAtq",
                "-v",
                "ON_ERROR_STOP=1",
                "-c",
                sql,
            ],
            text=True,
        )
    )


def rows(db, t):
    return query(db, "SELECT coalesce(json_agg(t),'[]') FROM " + ident(t) + " t")


def save(name, value):
    (OPS / name).write_text(json.dumps(value, ensure_ascii=False, indent=2))


def execute(db, sql, label):
    r = subprocess.run(
        [
            "docker",
            "exec",
            "-i",
            PG_CONTAINER,
            "psql",
            "-U",
            ADMIN,
            "-d",
            db,
            "-Xq",
            "-v",
            "ON_ERROR_STOP=1",
        ],
        input=sql,
        text=True,
        capture_output=True,
    )
    (OPS / (label + ".log")).write_text(r.stdout + r.stderr)
    if r.returncode:
        raise RuntimeError(
            "SQL stage failed; details saved privately in " + label + ".log"
        )


def dump(db, path):
    with path.open("wb") as f:
        subprocess.run(
            [
                "docker",
                "exec",
                PG_CONTAINER,
                "pg_dump",
                "-U",
                ADMIN,
                "-d",
                db,
                "-Fc",
                "--no-owner",
                "--no-acl",
            ],
            stdout=f,
            check=True,
        )


def create_stage(path):
    exists = query(
        "postgres",
        "SELECT to_jsonb(exists(SELECT 1 FROM pg_database WHERE datname="
        + lit(STAGE)
        + "))",
    )
    if exists:
        assert (OPS / "stage-owned.json").exists() and json.loads(
            (OPS / "stage-owned.json").read_text()
        ).get("database") == STAGE, "Refusing to replace an unowned database"
        command(
            ["docker", "exec", PG_CONTAINER, "dropdb", "-U", ADMIN, "--force", STAGE]
        )
    command(
        [
            "docker",
            "exec",
            PG_CONTAINER,
            "createdb",
            "-U",
            ADMIN,
            "-O",
            DB_OWNER,
            "-T",
            "template0",
            STAGE,
        ]
    )
    save("stage-owned.json", {"database": STAGE})
    with path.open("rb") as f:
        r = subprocess.run(
            [
                "docker",
                "exec",
                "-i",
                PG_CONTAINER,
                "pg_restore",
                "-U",
                ADMIN,
                "-d",
                STAGE,
                "--role=" + DB_OWNER,
                "--no-owner",
                "--no-acl",
                "--exit-on-error",
            ],
            stdin=f,
            capture_output=True,
        )
    (OPS / "stage-restore.log").write_bytes(r.stdout + r.stderr)
    assert r.returncode == 0, "Restore failed; private log recorded"


def prepare_files():
    dest = OPS / "staged-data"
    if dest.exists():
        shutil.rmtree(dest)
    dest.mkdir(mode=0o700)
    manifest = json.loads((OPS / "files-manifest.json").read_text())
    with tarfile.open(OPS / "files.tar.gz", "r:gz") as archive:
        names = set()
        for member in archive.getmembers():
            if member.isdir():
                continue
            assert member.isfile() and member.name in manifest
            if member.name.startswith("temp/upload/"):
                relative = "upload/" + member.name[len("temp/upload/") :]
            elif member.name.startswith("temp/output/.capability-storage/"):
                relative = (
                    "plugins/.capability-storage/"
                    + member.name[len("temp/output/.capability-storage/") :]
                )
            else:
                raise AssertionError("Unexpected archive root")
            target = (dest / relative).resolve()
            assert target.is_relative_to(dest.resolve())
            data = archive.extractfile(member).read()
            assert hashlib.sha256(data).hexdigest() == manifest[member.name]["sha256"]
            target.parent.mkdir(parents=True, exist_ok=True)
            target.write_bytes(data)
            names.add(member.name)
        assert names == set(manifest)
    return dest


def check_financial_drift(source, payments, refunds, shipments):
    incoming = {r["payment_no"]: r for r in source["plugin_l3dp_payment"]}
    pending = 0
    for row in payments:
        prior = incoming.get(row["payment_no"])
        if prior:
            assert (
                prior["amount_fen"] == row["amount_fen"]
            ), "Payment amount differs from snapshot"
            if row["status"] == "success" or row.get("paid_at"):
                assert prior["status"] == "success" and prior.get(
                    "paid_at"
                ), "A payment received funds after the snapshot"
                assert (
                    not row.get("provider_trade_no")
                    or prior.get("provider_trade_no") == row["provider_trade_no"]
                ), "Payment receipt identity differs from snapshot"
        else:
            assert row["status"] != "success" and not row.get(
                "paid_at"
            ), "A new payment has received funds"
            pending += row["status"] in ["created", "waiting", "unknown"]
    incoming_refunds = {r["refund_no"]: r for r in source["plugin_l3dp_refund"]}
    source_payment_ids = {
        r["id"]: r["payment_no"] for r in source["plugin_l3dp_payment"]
    }
    target_payment_ids = {r["id"]: r["payment_no"] for r in payments}
    for row in refunds:
        prior = incoming_refunds.get(row["refund_no"])
        if not prior:
            assert row["status"] in ["closed", "failed"] and not row.get(
                "refunded_at"
            ), "A new refund may still succeed"
            continue
        assert (
            prior["amount_fen"] == row["amount_fen"]
            and source_payment_ids[prior["payment_id"]]
            == target_payment_ids[row["payment_id"]]
        ), "Refund amount or original payment differs from snapshot"
        assert prior["status"] == row["status"], "Refund progressed after snapshot"
        for key in ["provider_refund_no", "resolution_refund_no"]:
            assert (
                not row.get(key) or prior.get(key) == row[key]
            ), "Refund receipt identity changed after snapshot"
    requests = {r["request_no"]: r for r in source["plugin_l3dp_shipment"]}
    for row in shipments:
        prior = requests.get(row["request_no"])
        if not prior:
            assert row["status"] in [
                "cancelled",
                "failed",
                "delivered",
            ], "A new shipment is still active"
        elif row["status"] not in ["cancelled", "failed"]:
            assert (
                prior["status"] == row["status"]
            ), "Shipment progressed after snapshot"
            for key in ["carrier_order_no", "tracking_no"]:
                assert (
                    not row.get(key) or prior.get(key) == row[key]
                ), "Shipment identity changed after snapshot"
    return {
        "paymentsNotInSnapshot": sum(r["payment_no"] not in incoming for r in payments),
        "pendingPaymentsNotInSnapshot": pending,
    }


def check_paid_settlements(db, source):
    """Never roll back an actual payout, even when replacement is authorized."""
    paid = query(
        db,
        """
        SELECT coalesce(json_agg(p),'[]') FROM (
            SELECT s.*, shop.code AS shop_code, u.username AS operator_name,
                   u.tenant_id AS operator_tenant
            FROM plugin_l3dp_settlement s
            JOIN plugin_l3dp_shop shop ON shop.id = s.shop_id
            LEFT JOIN sys_user u ON u.id::text = s.paid_by
            WHERE s.status = 'paid' OR s.paid_at IS NOT NULL OR s.payment_reference <> ''
        ) p
    """,
    )
    if not paid:
        return
    statements = {r["settlement_no"]: r for r in source["plugin_l3dp_settlement"]}
    shops = {r["id"]: r["code"] for r in source["plugin_l3dp_shop"]}
    users = {str(r["id"]): (r["tenant_id"], r["username"]) for r in source["sys_user"]}
    orders = {r["id"]: r for r in source["plugin_l3dp_order"]}
    by_id = {}
    for row in paid:
        prior = statements.get(row["settlement_no"])
        assert (
            prior and prior["status"] == row["status"] == "paid"
        ), "A paid settlement would be removed or reopened"
        assert shops[prior["shop_id"]] == row["shop_code"] and users.get(
            str(prior["paid_by"])
        ) == (
            row["operator_tenant"],
            row["operator_name"],
        ), "Settlement merchant or payout operator differs from snapshot"
        for key in (
            "period_start",
            "period_end",
            "order_count",
            "goods_amount_fen",
            "commission_amount_fen",
            "payee_snapshot",
            "payment_reference",
        ):
            assert (
                prior[key] == row[key]
            ), "Settlement payout facts differ from snapshot"
        for key in ("cutoff_at", "paid_at"):
            assert datetime.datetime.fromisoformat(
                prior[key]
            ) == datetime.datetime.fromisoformat(
                row[key]
            ), "Settlement timestamp differs from snapshot"
        by_id[prior["id"]] = prior["settlement_no"]

    # Internal IDs may differ across installations. Compare the actual paid orders
    # and their frozen commission basis, not just the statement's aggregate amount.
    def line(item):
        return (
            datetime.datetime.fromisoformat(item["order_completed_at"]),
            item["paid_goods_amount_fen"],
            item["commission_rate_bps"],
            item["commission_amount_fen"],
        )

    expected = {}
    for item in source["plugin_l3dp_settlement_item"]:
        number = by_id.get(item["settlement_id"])
        if number is not None:
            order = orders[item["order_id"]]
            assert (
                order["settlement_id"] == item["settlement_id"]
            ), "Snapshot lost a paid order reservation"
            expected[number, order["order_no"]] = line(item)
    actual = query(
        db,
        """
        SELECT coalesce(json_agg(i),'[]') FROM (
            SELECT s.settlement_no, o.order_no, si.order_completed_at,
                   si.paid_goods_amount_fen, si.commission_rate_bps, si.commission_amount_fen
            FROM plugin_l3dp_settlement_item si
            JOIN plugin_l3dp_settlement s ON s.id = si.settlement_id
            JOIN plugin_l3dp_order o ON o.id = si.order_id
            WHERE s.status = 'paid'
        ) i
    """,
    )
    assert expected == {
        (r["settlement_no"], r["order_no"]): line(r) for r in actual
    }, "Paid settlement orders differ from snapshot"


def build_sql(db):
    check_paid_settlements(db, DATA)
    drift = check_financial_drift(
        DATA,
        rows(db, "plugin_l3dp_payment"),
        rows(db, "plugin_l3dp_refund"),
        rows(db, "plugin_l3dp_shipment"),
    )
    sql = [
        "BEGIN;",
        "SET LOCAL standard_conforming_strings=on;",
        "SET LOCAL lock_timeout='15s';",
    ]
    columns = {}

    def insert(table, rs, keep_id=True):
        if not rs:
            return
        if table not in columns:
            columns[table] = query(
                db,
                "SELECT coalesce(json_agg(column_name ORDER BY ordinal_position),'[]') FROM information_schema.columns WHERE table_schema='public' AND table_name="
                + lit(table)
                + " AND is_generated='NEVER'",
            )
        all_columns = query(
            db,
            "SELECT json_agg(column_name) FROM information_schema.columns WHERE table_schema='public' AND table_name="
            + lit(table),
        )
        assert set(rs[0]).issubset(all_columns), (
            "Source/target schema differs: " + table
        )
        cols = [c for c in columns[table] if c in rs[0] and (keep_id or c != "id")]
        fields = ",".join(map(ident, cols))
        override = " OVERRIDING SYSTEM VALUE" if "id" in cols else ""
        sql.append(
            "INSERT INTO "
            + ident(table)
            + "("
            + fields
            + ")"
            + override
            + " SELECT "
            + fields
            + " FROM jsonb_populate_recordset(NULL::"
            + ident(table)
            + ","
            + lit(json.dumps(rs, ensure_ascii=False))
            + "::jsonb);"
        )

    def update(table, row_id, values):
        cols = ",".join(ident(k) + "=r." + ident(k) for k in values)
        sql.append(
            "UPDATE "
            + ident(table)
            + " SET "
            + cols
            + " FROM jsonb_populate_record(NULL::"
            + ident(table)
            + ","
            + lit(json.dumps(values, ensure_ascii=False))
            + "::jsonb) r WHERE "
            + ident(table)
            + ".id="
            + str(row_id)
            + ";"
        )

    target_users = rows(db, "sys_user")
    by_name = {(u["tenant_id"], u["username"]): u for u in target_users}
    used = {u["id"] for u in target_users}
    next_id = max(used | {u["id"] for u in DATA["sys_user"]}) + 1
    user_map = {}
    added_users = []
    for source in DATA["sys_user"]:
        u = copy.deepcopy(source)
        existing = by_name.get((u["tenant_id"], u["username"]))
        if existing:
            user_map[str(u["id"])] = str(existing["id"])
            if existing["username"] != "admin":
                update(
                    "sys_user",
                    existing["id"],
                    {k: u[k] for k in ["nickname", "avatar", "remark"]},
                )
        else:
            original = u["id"]
            if u["id"] in used:
                u["id"] = next_id
                next_id += 1
            used.add(u["id"])
            user_map[str(original)] = str(u["id"])
            added_users.append(u)
    insert("sys_user", added_users)
    target_roles = rows(db, "sys_role")
    role_map = {}
    # Existing accounts retain credentials and roles, so incompatible business identities must stop in staging.
    assignments = rows(db, "sys_user_role")
    role_menus = rows(db, "sys_role_menu")
    menus = {r["id"]: r for r in rows(db, "sys_menu")}
    platform_roles = {r["id"] for r in target_roles if r["key"] == "admin"}
    for grant in role_menus:
        permission = menus.get(grant["menu_id"], {}).get("perms") or ""
        if permission.startswith("l3dp:") and permission != "l3dp:shop:view":
            platform_roles.add(grant["role_id"])
    platform_users = {
        r["user_id"] for r in assignments if r["role_id"] in platform_roles
    }
    customers = {
        int(user_map[r["host_user_id"]])
        for r in DATA["plugin_l3dp_customer"]
        if r.get("registered_at")
    }
    merchants = {
        int(user_map[r["host_user_id"]])
        for r in DATA["plugin_l3dp_shop_user"]
        if r["status"] == "active"
    }
    assert (
        not customers & merchants
    ), "Snapshot combines customer and merchant identities"
    assert (
        not (customers | merchants) & platform_users
    ), "Existing platform roles conflict with incoming business identities"
    for source in DATA["sys_role"]:
        match = next(
            (
                r
                for r in target_roles
                if (r["tenant_id"], r["key"]) == (source["tenant_id"], source["key"])
            ),
            None,
        )
        assert match, "Expected existing host role is absent"
        role_map[source["id"]] = match["id"]
        if source["key"] == "l3dp_demo_merchant":
            update("sys_role", match["id"], {"name": source["name"]})
    existing_roles = {
        (r["tenant_id"], r["user_id"], r["role_id"]) for r in rows(db, "sys_user_role")
    }
    memberships = []
    for r in DATA["sys_user_role"]:
        item = {
            "tenant_id": r["tenant_id"],
            "user_id": int(user_map[str(r["user_id"])]),
            "role_id": role_map[r["role_id"]],
        }
        key = tuple(item.values())
        if key not in existing_roles:
            memberships.append(item)
            existing_roles.add(key)
    insert("sys_user_role", memberships)
    for table, keyfields, fields in [
        (
            "sys_dict_type",
            ["tenant_id", "type"],
            ["name", "status", "remark", "deleted_at"],
        ),
        (
            "sys_dict_data",
            ["tenant_id", "dict_type", "value"],
            [
                "label",
                "sort",
                "tag_style",
                "css_class",
                "status",
                "remark",
                "deleted_at",
            ],
        ),
        (
            "sys_config",
            ["tenant_id", "key"],
            ["name", "value", "value_type", "remark", "deleted_at"],
        ),
    ]:
        lookup = {tuple(r[k] for k in keyfields): r for r in rows(db, table)}
        for source in DATA[table]:
            match = lookup.get(tuple(source[k] for k in keyfields))
            if match:
                update(table, match["id"], {k: source[k] for k in fields})
            else:
                insert(table, [source], False)

    def remap(r):
        r = copy.deepcopy(r)
        for k in [
            "host_user_id",
            "created_by",
            "updated_by",
            "reviewed_by",
            "replied_by",
            "paid_by",
            "operator_id",
            "assigned_to",
            "user_id",
        ]:
            if r.get(k) is not None and str(r[k]) in user_map:
                value = user_map[str(r[k])]
                r[k] = int(value) if isinstance(r[k], int) else value
        return r

    replace = ORDER + ["sys_file", "plugin_linapro_content_notice"]
    sql.append("TRUNCATE " + ",".join(map(ident, replace)) + ";")
    insert("sys_file", [remap(r) for r in DATA["sys_file"]])
    deferred = {}
    for table in ORDER:
        rs = [remap(r) for r in DATA[table]]
        if SETTINGS.get("deferRecovery", False) and table in [
            "plugin_l3dp_payment",
            "plugin_l3dp_refund",
            "plugin_l3dp_shipment",
        ]:
            n = 0
            for r in rs:
                if r["status"] not in [
                    "success",
                    "closed",
                    "failed",
                    "cancelled",
                    "delivered",
                ]:
                    r["next_action_at"] = "2099-01-01T00:00:00Z"
                    n += 1
            deferred[table] = n
        insert(table, rs)
        sql.append(
            "DO $verify$ BEGIN IF (SELECT count(*) FROM "
            + ident(table)
            + ") <> "
            + str(len(rs))
            + " THEN RAISE EXCEPTION 'Restored table count mismatch'; END IF; END $verify$;"
        )
    insert(
        "plugin_linapro_content_notice",
        [remap(r) for r in DATA["plugin_linapro_content_notice"]],
    )
    for table in replace + [
        "sys_user",
        "sys_role",
        "sys_config",
        "sys_dict_type",
        "sys_dict_data",
    ]:
        seq = query(
            db, "SELECT to_jsonb(pg_get_serial_sequence(" + lit(table) + ",'id'))"
        )
        if seq:
            high = query(
                db,
                "SELECT to_jsonb(last_value) FROM "
                + ".".join(ident(x) for x in seq.split(".")),
            )
            sql.append(
                "SELECT setval("
                + lit(seq)
                + ",greatest("
                + str(high)
                + ",(SELECT coalesce(max(id),1) FROM "
                + ident(table)
                + ")),true);"
            )
    sql.append("COMMIT;")
    return "\n".join(sql), {
        "userIdMap": user_map,
        "usersAdded": len(added_users),
        "membershipsAdded": len(memberships),
        "deferredRecovery": deferred,
        "financialDrift": drift,
    }


def verify(db, files):
    counts = {
        table: query(db, "SELECT count(*) FROM " + ident(table)) for table in ORDER
    }
    assert counts == {t: len(DATA[t]) for t in ORDER}
    for f in DATA["sys_file"]:
        if f["deleted_at"] is None:
            root = (files / "upload").resolve()
            path = (root / f["path"]).resolve()
            assert (
                path.is_relative_to(root) and path.is_file()
            ), "Active upload missing or outside storage root"
    model_count = 0
    for m in DATA["plugin_l3dp_model"]:
        root = (files / "plugins/.capability-storage/plugins/l3dp/platform").resolve()
        path = (root / m["archive_storage_path"]).resolve()
        assert (
            path.is_relative_to(root)
            and path.is_file()
            and hashlib.sha256(path.read_bytes()).hexdigest() == m["sha256"]
        )
        model_count += 1
    assert (
        query(
            db,
            "SELECT count(*) FROM plugin_l3dp_model m JOIN plugin_l3dp_customer c ON c.id=m.customer_id LEFT JOIN sys_file f ON f.id::text=m.source_file_id WHERE f.id IS NULL OR f.created_by::text<>c.host_user_id",
        )
        == 0
    ), "Model owner/file mismatch"
    return {
        "tableCounts": counts,
        "modelArchiveHashesVerified": model_count,
        "activeFileBytesVerified": sum(
            r["deleted_at"] is None for r in DATA["sys_file"]
        ),
    }


if __name__ == "__main__":
    assert sys.argv[1] == "preflight"
    OPS.mkdir(parents=True, exist_ok=True, mode=0o700)
    for p in OPS.iterdir():
        if p.is_file():
            p.chmod(0o600)
    files = prepare_files()
    dump(DATABASE, OPS / "preflight-target.dump")
    create_stage(OPS / "preflight-target.dump")
    admin_before = query(
        STAGE,
        "SELECT to_jsonb(password) FROM sys_user WHERE username='admin' AND tenant_id=0",
    )
    sql, plan = build_sql(STAGE)
    (OPS / "planned-restore.sql").write_text(sql)
    execute(STAGE, sql, "preflight-apply")
    assert admin_before == query(
        STAGE,
        "SELECT to_jsonb(password) FROM sys_user WHERE username='admin' AND tenant_id=0",
    )
    result = verify(STAGE, files)
    result.update(plan)
    result.update(
        {
            "stageDatabase": STAGE,
            "administratorCredentialPreserved": True,
            "applicationStartedOnStage": False,
        }
    )
    save("preflight-result.json", result)
    print(json.dumps(result), flush=True)
