"""Extract an existing verified snapshot using temporary PostgreSQL storage only."""

import argparse
import hashlib
import json
import os
from pathlib import Path
import shutil
import subprocess
import uuid

if not __debug__:
    raise SystemExit(
        "Run without Python optimization; restore checks must remain enabled"
    )


def select_payload(data):
    data = {
        table: rows
        for table, rows in data.items()
        if table.startswith("plugin_l3dp_")
        or table
        in [
            "sys_user",
            "sys_role",
            "sys_user_role",
            "sys_file",
            "sys_config",
            "sys_dict_type",
            "sys_dict_data",
            "plugin_linapro_content_notice",
        ]
    }
    users = {
        str(r["host_user_id"])
        for r in data["plugin_l3dp_customer"] + data["plugin_l3dp_shop_user"]
    }
    for table, rows in data.items():
        if table.startswith("plugin_l3dp_") or table == "sys_file":
            for row in rows:
                for key in [
                    "created_by",
                    "updated_by",
                    "reviewed_by",
                    "replied_by",
                    "paid_by",
                    "operator_id",
                    "assigned_to",
                    "user_id",
                ]:
                    if row.get(key) is not None:
                        users.add(str(row[key]))
    data["sys_user"] = [r for r in data["sys_user"] if str(r["id"]) in users]
    data["sys_user_role"] = [
        r for r in data["sys_user_role"] if str(r["user_id"]) in users
    ]
    roles = {r["role_id"] for r in data["sys_user_role"]}
    data["sys_role"] = [r for r in data["sys_role"] if r["id"] in roles]
    data["sys_config"] = [
        r
        for r in data["sys_config"]
        if r["tenant_id"] == 0 and r["key"] in ["l3dp.pricing", "l3dp.account_manager"]
    ]
    data["sys_dict_type"] = [
        r for r in data["sys_dict_type"] if r["type"].startswith("l3dp_")
    ]
    data["sys_dict_data"] = [
        r for r in data["sys_dict_data"] if r["dict_type"].startswith("l3dp_")
    ]
    return data


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--snapshot", type=Path, required=True)
    parser.add_argument("--output", type=Path, required=True)
    parser.add_argument("--pg-host", default=os.environ.get("PGHOST", "127.0.0.1"))
    parser.add_argument("--pg-port", default=os.environ.get("PGPORT", "5432"))
    parser.add_argument("--pg-user", default=os.environ.get("PGUSER", "postgres"))
    args = parser.parse_args()
    os.umask(0o077)
    snapshot = args.snapshot.resolve()
    out = args.output.resolve()
    assert (
        snapshot.is_dir() and not out.exists()
    ), "Use an existing snapshot and a new output directory"
    for line in (snapshot / "checksums.sha256").read_text().splitlines():
        digest, name = line.split(maxsplit=1)
        path = (snapshot / name.lstrip("*")).resolve()
        assert path.is_relative_to(snapshot) and path.is_file()
        with path.open("rb") as stream:
            assert (
                hashlib.file_digest(stream, "sha256").hexdigest() == digest
            ), "Snapshot checksum mismatch"
    metadata = json.loads((snapshot / "metadata.json").read_text())
    verified = json.loads((snapshot / "verification.json").read_text())
    assert verified.get("databaseRestore") == "passed"
    assert (
        verified.get("missingBusinessFiles") == 0
        and verified.get("unresolvedFileIds") == 0
    ), "Snapshot file coverage verification is incomplete"
    out.mkdir(parents=True, mode=0o700)
    connection = ["-h", args.pg_host, "-p", args.pg_port, "-U", args.pg_user]
    temporary = "l3dp_sync_source_" + uuid.uuid4().hex[:20]
    created = False

    def run(command):
        result = subprocess.run(command, text=True, capture_output=True)
        if result.returncode:
            (out / "prepare-error.log").write_text(result.stdout + result.stderr)
            raise RuntimeError("PostgreSQL preparation failed; private log recorded")
        return result.stdout

    def query(sql):
        return json.loads(
            run(
                [
                    "psql",
                    *connection,
                    "-d",
                    temporary,
                    "-XAtq",
                    "-v",
                    "ON_ERROR_STOP=1",
                    "-c",
                    sql,
                ]
            )
        )

    try:
        run(["createdb", *connection, temporary])
        created = True
        run(
            [
                "pg_restore",
                *connection,
                "-d",
                temporary,
                "--no-owner",
                "--no-acl",
                "--exit-on-error",
                str(snapshot / "database.dump"),
            ]
        )
        names = query(
            "SELECT json_agg(tablename ORDER BY tablename) FROM pg_tables WHERE schemaname='public' AND (tablename LIKE 'plugin_l3dp_%' OR tablename IN ('sys_user','sys_role','sys_user_role','sys_file','sys_config','sys_dict_type','sys_dict_data','plugin_linapro_content_notice'))"
        )
        data = {}
        for name in names:
            assert name.replace("_", "").isalnum()
            data[name] = query(
                "SELECT coalesce(json_agg(t),'[]') FROM \"" + name + '" t'
            )
        data = select_payload(data)
        (out / "payload-private.json").write_text(
            json.dumps(data, ensure_ascii=False, indent=2)
        )
        for name in ["files.tar.gz", "files-manifest.json"]:
            shutil.copyfile(snapshot / name, out / name)
        summary = {
            "snapshotId": metadata["snapshotId"],
            "businessTables": {
                t: len(r) for t, r in data.items() if t.startswith("plugin_l3dp_")
            },
        }
    finally:
        if created:
            run(["dropdb", *connection, temporary])
    summary["temporaryDatabaseDropped"] = True
    (out / "source-summary.json").write_text(json.dumps(summary, indent=2))
    print(json.dumps(summary))


if __name__ == "__main__":
    main()
