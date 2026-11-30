# STEP geometry worker

The plugin parses STL, OBJ and core 3MF geometry natively. STP and STEP files use this isolated Open CASCADE worker; it measures transferred B-Rep solids and source units instead of guessing volume from text coordinates.

Install Python 3.12 and create an isolated environment, then install the pinned requirements:

```text
python -m venv .runtime/geometry
python -m pip install -r apps/lina-plugins/l3dp/geometry/requirements.txt
```

Run the second command with that environment's Python executable. The application receives a deployment-owned command array containing the interpreter and the absolute `step_worker.py` path. Linux/macOS interpreters are usually under `bin/python`; Windows uses `Scripts/python.exe`. Uploaded content is sent on stdin and is never executed.

The worker returns one JSON record with decimal cubic-centimeter volume, millimeter dimensions and solid validation. Unsupported/open geometry exits unsuccessfully. The Go caller enforces its input budget, a processing timeout and bounded output; an absent worker fails closed.

Exit code `2` is reserved for explicitly rejected source geometry. Missing modules and other worker/runtime failures exit with code `3`; startup failures, timeouts and unknown exit codes are also retryable. The model remains pending with its original archive and a bounded delay of one to fifteen minutes. Invalid geometry remains failed. The caller never substitutes a volume when processing is unavailable.

Use `L3DP_STEP_PYTHON` when running the geometry tests to exercise the real checked-in 10 mm cube fixture through OCCT for both STP and STEP extensions. Without that interpreter, only the STEP integration test is skipped; native-format and database tests still run.

File-center upload, metadata and storage providers remain official host capabilities. This component does not introduce another file center, authentication service, queue or task scheduler.
