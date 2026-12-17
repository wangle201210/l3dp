"""Exercise restore decisions without importing a live Docker/SQL environment."""

import ast
import copy
import datetime
import hashlib
import io
import json
from pathlib import Path
import pathlib
import re
import shutil
import subprocess
import sys
import tarfile
import tempfile
import unittest
import urllib.parse

TOOLS = Path(__file__).resolve().parents[1] / "tools/data-sync"


def load_function(file, name, **context):
    tree = ast.parse((TOOLS / file).read_text())
    node = next(
        n for n in tree.body if isinstance(n, ast.FunctionDef) and n.name == name
    )
    namespace = {
        "pathlib": pathlib,
        "re": re,
        "urllib": urllib,
        "copy": copy,
        "json": json,
        "hashlib": hashlib,
        "tarfile": tarfile,
        "shutil": shutil,
        **context,
    }
    exec(compile(ast.Module(body=[node], type_ignores=[]), file, "exec"), namespace)
    return namespace[name]


class DataSyncChecks(unittest.TestCase):
    def setUp(self):
        self.source = {
            "plugin_l3dp_payment": [
                {
                    "id": 1,
                    "payment_no": "P1",
                    "amount_fen": 100,
                    "status": "success",
                    "paid_at": "observed",
                    "provider_trade_no": "gateway-1",
                }
            ],
            "plugin_l3dp_refund": [],
            "plugin_l3dp_shipment": [],
        }
        self.check = load_function("server_restore.py", "check_financial_drift")

    def test_pending_payment_is_reported_but_no_data_is_changed(self):
        payments = copy.deepcopy(self.source["plugin_l3dp_payment"])
        payments.append(
            {
                "id": 2,
                "payment_no": "P2",
                "amount_fen": 50,
                "status": "waiting",
                "paid_at": None,
            }
        )
        before = copy.deepcopy(payments)
        self.assertEqual(
            self.check(self.source, payments, [], [])["pendingPaymentsNotInSnapshot"], 1
        )
        self.assertEqual(payments, before)

    def test_received_funds_and_changed_payment_identity_block(self):
        for change in [
            {"payment_no": "P2"},
            {"amount_fen": 200},
            {"provider_trade_no": "other-gateway"},
        ]:
            with self.subTest(change=change):
                payment = {**self.source["plugin_l3dp_payment"][0], **change}
                with self.assertRaises(AssertionError):
                    self.check(self.source, [payment], [], [])

    def test_payment_that_succeeded_after_snapshot_blocks(self):
        source = copy.deepcopy(self.source)
        source["plugin_l3dp_payment"][0].update(status="waiting", paid_at=None)
        with self.assertRaises(AssertionError):
            self.check(source, self.source["plugin_l3dp_payment"], [], [])

    def test_new_nonterminal_or_successful_refund_blocks(self):
        for state in ["created", "processing", "waiting", "unknown", "success"]:
            with self.subTest(state=state), self.assertRaises(AssertionError):
                self.check(
                    self.source,
                    self.source["plugin_l3dp_payment"],
                    [{"refund_no": "R1", "status": state}],
                    [],
                )

    def test_existing_refund_cannot_change_its_amount_payment_or_state(self):
        refund = {
            "refund_no": "R1",
            "payment_id": 1,
            "amount_fen": 100,
            "status": "processing",
        }
        source = copy.deepcopy(self.source)
        source["plugin_l3dp_refund"] = [refund]
        payments = copy.deepcopy(source["plugin_l3dp_payment"])
        payments.append(
            {"id": 2, "payment_no": "P2", "amount_fen": 100, "status": "closed"}
        )
        for change in [
            {"amount_fen": 50},
            {"payment_id": 2},
            {"status": "success"},
            {"provider_refund_no": "new-receipt"},
        ]:
            with self.subTest(change=change), self.assertRaises(AssertionError):
                self.check(source, payments, [{**refund, **change}], [])

    def test_new_active_or_progressed_shipment_blocks(self):
        shipment = {"request_no": "S1", "status": "ordered", "tracking_no": "T1"}
        with self.assertRaises(AssertionError):
            self.check(self.source, self.source["plugin_l3dp_payment"], [], [shipment])
        source = copy.deepcopy(self.source)
        source["plugin_l3dp_shipment"] = [shipment]
        for change in [{"status": "picked_up"}, {"tracking_no": "different"}]:
            with self.subTest(change=change), self.assertRaises(AssertionError):
                self.check(
                    source, source["plugin_l3dp_payment"], [], [{**shipment, **change}]
                )

    def test_paid_statement_requires_identical_proof_and_order_lines(self):
        statement = {
            "id": 2,
            "shop_id": 1,
            "settlement_no": "S1",
            "status": "paid",
            "paid_by": "9",
            "payment_reference": "银行流水1",
            "paid_at": "2026-12-07T01:00:00+00:00",
            "cutoff_at": "2026-12-06T16:00:00+00:00",
            "period_start": "2026-11-30",
            "period_end": "2026-12-07",
            "order_count": 1,
            "goods_amount_fen": 100,
            "commission_amount_fen": 10,
            "payee_snapshot": {"account": "test"},
        }
        item = {
            "order_id": 3,
            "settlement_id": 2,
            "paid_goods_amount_fen": 100,
            "commission_rate_bps": 1000,
            "commission_amount_fen": 10,
            "order_completed_at": "2026-12-06T15:55:00+00:00",
        }
        source = {
            "plugin_l3dp_settlement": [statement],
            "plugin_l3dp_settlement_item": [item],
            "plugin_l3dp_order": [{"id": 3, "order_no": "O1", "settlement_id": 2}],
            "plugin_l3dp_shop": [{"id": 1, "code": "shop"}],
            "sys_user": [{"id": 9, "username": "admin", "tenant_id": 0}],
        }
        # The same transfer may have different internal IDs and session time zones.
        target = {
            **statement,
            "id": 12,
            "shop_id": 11,
            "shop_code": "shop",
            "paid_by": "19",
            "operator_name": "admin",
            "operator_tenant": 0,
            "paid_at": "2026-12-07T09:00:00+08:00",
        }
        line = {**item, "settlement_no": "S1", "order_no": "O1"}
        check = load_function(
            "server_restore.py",
            "check_paid_settlements",
            datetime=datetime,
            query=lambda db, sql: [line] if "settlement_item" in sql else [target],
        )
        check("test", source)
        for table, change in [
            ("plugin_l3dp_settlement", {"status": "generated", "paid_at": None}),
            ("plugin_l3dp_settlement", {"payment_reference": "other"}),
            ("plugin_l3dp_settlement", {"commission_amount_fen": 11}),
            ("plugin_l3dp_settlement", {"payee_snapshot": {}}),
            ("plugin_l3dp_settlement", {"paid_at": "2026-12-07T02:00:00+00:00"}),
            ("plugin_l3dp_shop", {"code": "other"}),
            ("sys_user", {"username": "other"}),
            ("plugin_l3dp_order", {"order_no": "O2"}),
            ("plugin_l3dp_order", {"settlement_id": None}),
            ("plugin_l3dp_settlement_item", {"commission_rate_bps": 500}),
            ("plugin_l3dp_settlement_item", None),
            ("plugin_l3dp_settlement", None),
        ]:
            snapshot = copy.deepcopy(source)
            if change is None:
                snapshot[table] = []
            else:
                snapshot[table][0].update(change)
            with self.subTest(table=table, change=change), self.assertRaises(
                AssertionError
            ):
                check("test", snapshot)

    def test_reply_only_account_is_retained_without_sessions_or_unrelated_secrets(self):
        choose = load_function("prepare_snapshot.py", "select_payload")
        data = {
            "plugin_l3dp_customer": [],
            "plugin_l3dp_shop_user": [],
            "plugin_l3dp_order_review": [{"replied_by": "77"}],
            "sys_file": [],
            "sys_user": [{"id": 77}, {"id": 88}],
            "sys_user_role": [
                {"user_id": 77, "role_id": 2},
                {"user_id": 88, "role_id": 1},
            ],
            "sys_role": [{"id": 1}, {"id": 2}],
            "sys_config": [
                {"tenant_id": 0, "key": "l3dp.pricing"},
                {"tenant_id": 0, "key": "auth.secret"},
            ],
            "sys_dict_type": [],
            "sys_dict_data": [],
            "sys_online_session": [{"token": "never-export"}],
        }
        result = choose(data)
        self.assertEqual(result["sys_user"], [{"id": 77}])
        self.assertEqual(result["sys_role"], [{"id": 2}])
        self.assertNotIn("sys_online_session", result)
        self.assertEqual([r["key"] for r in result["sys_config"]], ["l3dp.pricing"])

    def test_binding_rejects_wrong_database_mount_container_or_health_port(self):
        check = load_function("server_restore.py", "validate_target")
        with tempfile.TemporaryDirectory() as directory:
            root = str(Path(directory).resolve())
            settings = {
                "deploymentRoot": root,
                "database": "app",
                "databaseOwner": "owner",
            }
            config = {
                "database": {
                    "default": {"link": "pgsql:owner:private@tcp(pg:5432)/app"}
                },
                "upload": {"path": "/app/data/upload"},
                "plugin": {"dynamic": {"storagePath": "/app/data/plugins"}},
            }
            app = {
                "Config": {
                    "Labels": {
                        "com.docker.compose.project.working_dir": root,
                        "com.docker.compose.service": "l3dp",
                    },
                    "Env": ["GF_GCFG_PATH=/run/linapro"],
                },
                "Mounts": [
                    {
                        "Destination": "/run/linapro",
                        "Source": root + "/config",
                        "Type": "bind",
                    },
                    {
                        "Destination": "/app/data",
                        "Source": root + "/data",
                        "Type": "bind",
                    },
                ],
                "NetworkSettings": {
                    "Networks": {"shared": {}},
                    "Ports": {"9120/tcp": [{"HostPort": "19120"}]},
                },
            }
            pg = {
                "Name": "/pg",
                "Config": {"Env": []},
                "NetworkSettings": {
                    "Networks": {
                        "shared": {"Aliases": ["pg"], "IPAddress": "172.20.0.3"}
                    }
                },
            }
            check(settings, app, pg, config)
            for kind in [
                "database",
                "mount",
                "postgres",
                "health",
                "config",
                "service",
            ]:
                a, p, c, s = (
                    copy.deepcopy(app),
                    copy.deepcopy(pg),
                    copy.deepcopy(config),
                    copy.deepcopy(settings),
                )
                if kind == "database":
                    s["database"] = "other"
                if kind == "mount":
                    a["Mounts"][1]["Source"] = root + "/other"
                if kind == "postgres":
                    p["Name"] = "/other"
                    p["NetworkSettings"]["Networks"]["shared"]["Aliases"] = ["other"]
                if kind == "health":
                    s["healthURL"] = "http://127.0.0.1:19999/x/l3dp/h5"
                if kind == "config":
                    a["Config"]["Env"] = ["GF_GCFG_PATH=/unused"]
                if kind == "service":
                    s["applicationService"] = "other-service"
                with self.subTest(kind=kind), self.assertRaises(AssertionError):
                    check(s, a, p, c)

    def test_archive_traversal_and_wrong_hash_do_not_overwrite_existing_files(self):
        for name, wrong_hash in [
            ("temp/upload/../../outside", False),
            ("temp/upload/model.stl", True),
        ]:
            with self.subTest(name=name), tempfile.TemporaryDirectory() as directory:
                root = Path(directory)
                outside = root / "outside"
                outside.write_bytes(b"retain")
                blob = b"model-bytes"
                (root / "files-manifest.json").write_text(
                    json.dumps(
                        {
                            name: {
                                "sha256": (
                                    "0" * 64
                                    if wrong_hash
                                    else hashlib.sha256(blob).hexdigest()
                                )
                            }
                        }
                    )
                )
                with tarfile.open(root / "files.tar.gz", "w:gz") as archive:
                    entry = tarfile.TarInfo(name)
                    entry.size = len(blob)
                    archive.addfile(entry, io.BytesIO(blob))
                extract = load_function("server_restore.py", "prepare_files", OPS=root)
                with self.assertRaises(AssertionError):
                    extract()
                self.assertEqual(outside.read_bytes(), b"retain")

    def test_optimized_python_cannot_disable_mutation_guards(self):
        for script in ["prepare_snapshot.py", "server_restore.py", "server_cutover.py"]:
            result = subprocess.run(
                [sys.executable, "-O", str(TOOLS / script)],
                capture_output=True,
                text=True,
                timeout=10,
            )
            self.assertNotEqual(result.returncode, 0)
            self.assertIn("optimization", result.stderr)

    def test_private_and_retired_model_archives(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            digest = hashlib.sha256(b"original").hexdigest()
            key = f"models/31/{digest}/source.stl"
            path = root / "plugins/.capability-storage/plugins/l3dp/platform" / key
            path.parent.mkdir(parents=True)
            path.write_bytes(b"original")
            model = dict(customer_id=31, source_file_id="model-" + "1"*30,
                         sha256=digest, archive_storage_path=key)
            retired = dict(archive_storage_path=None, archived_at=None)
            data = {"sys_file": [], "plugin_l3dp_model": [model, retired]}
            verify = load_function("server_restore.py", "verify", DATA=data,
                                   ORDER=[], query=lambda *_: 0)
            self.assertEqual(verify("isolated", root)["modelArchiveHashesVerified"], 1)
            model["customer_id"] = 32
            with self.assertRaises(AssertionError):
                verify("isolated", root)
            model["customer_id"] = 31
            path.write_bytes(b"changed")
            with self.assertRaises(AssertionError):
                verify("isolated", root)

    def test_record_paths_cannot_read_outside_the_staged_storage(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            outside = root / "outside"
            outside.write_bytes(b"private")
            for field in ["file", "model"]:
                data = {"sys_file": [], "plugin_l3dp_model": []}
                if field == "file":
                    data["sys_file"] = [{"deleted_at": None, "path": str(outside)}]
                else:
                    data["plugin_l3dp_model"] = [
                        {
                            "archive_storage_path": str(outside),
                            "sha256": hashlib.sha256(outside.read_bytes()).hexdigest(),
                        }
                    ]
                check = load_function(
                    "server_restore.py",
                    "verify",
                    DATA=data,
                    ORDER=[],
                    query=lambda *_: 0,
                )
                with self.subTest(field=field), self.assertRaises(AssertionError):
                    check("isolated", root / "staged")

    def test_prefixed_numbers_require_the_same_financial_checks(self):
        for number in ("P1234", "DEMO_PAY_1", "L3DP_DEMO_2"):
            with self.subTest(number=number):
                payment = {"id": 2, "payment_no": number, "status": "waiting"}
                result = self.check(self.source, [payment], [], [])
                self.assertEqual(result["pendingPaymentsNotInSnapshot"], 1)
                with self.assertRaises(AssertionError):
                    self.check(self.source, [{**payment, "status": "success"}], [], [])

    def test_importing_cutover_does_not_run_an_operation(self):
        result = subprocess.run(
            [
                sys.executable,
                "-c",
                "import runpy; runpy.run_path("
                + repr(str(TOOLS / "server_cutover.py"))
                + ',run_name="inspection")',
            ],
            capture_output=True,
            text=True,
            timeout=10,
        )
        self.assertEqual(result.returncode, 0, result.stderr)


if __name__ == "__main__":
    unittest.main()
