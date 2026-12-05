# volume3D geometry worker

All five accepted source extensions (`stl`, `obj`, `3mf`, `stp`, `step`) use one trusted Go executable calling the actual [volume3D SDK](https://github.com/wangle201210/volume3D/tree/1d2c2dca9428f5e5bd666c632c6aeca4b36e1308). The pinned SDK revision is `1d2c2dca9428f5e5bd666c632c6aeca4b36e1308`, requiring `Go 1.26+`, mandatory `CGO`, `Gmsh 4.15.2` / `OpenCASCADE`, and `Manifold 3.3.2`.

`Manifold` validates closed mesh shells and computes Boolean union volume. `Gmsh` imports and unions CAD solids before measurement. STL/OBJ use the current business assumption of millimeters, passed explicitly as `UnitMillimeter`; 3MF and STEP use source-declared units. Metrics return decimal cubic centimeters and millimeter dimensions. They describe solid geometry, not slicer infill/support/purge consumption.

## Build and deploy

Prepare a separate checkout of the pinned SDK with its native dependencies according to its upstream README. The SDK checkout and generated native artifacts remain outside the delivered plugin source tree; do not modify the SDK module cache. On the currently verified macOS ARM64 environment the pinned native artifacts were reused from an existing identical SDK checkout and its full tests rerun successfully. The upstream dependency setup also supports macOS x86_64 and Linux x86_64. Linux AMD64 has been verified in the container image build; macOS x86_64 remains unverified. Windows native linking is currently unsupported by the pinned SDK and this builder rejects it explicitly.

From the repository root, run the plugin-owned Go build tool with an explicitly prepared absolute checkout path:

```text
go run apps/lina-plugins/l3dp/geometry/build/main.go -sdk-dir /absolute/volume3D -output .runtime/geometry-worker/l3dp-geometry
```

`L3DP_VOLUME3D_SDK` can supply the same SDK directory to an ordinary project build command without shell interpolation. The tool verifies the exact clean tracked SDK revision, stages worker sources into a temporary Go 1.26 module, runs real SDK-backed worker tests with `-race`, then builds the binary. It packages dynamic Gmsh libraries under the output directory's `native/` and retains SDK and dependency notices. Deploy the whole output directory; Manifold is statically linked. A test with the checkout's Gmsh directory temporarily absent confirmed that the packaged binary uses its adjacent libraries.

Worker source files use `//go:build ignore` only to exclude an independently compiled tool from the host's Go 1.25 workspace. `module.mod` pins the worker dependency. The builder removes that source marker in its temporary module. There is no optional geometry backend, native-capability switch or pure-Go/Python fallback, and no change to the host's Go module is required.

Configure plugin `model.workerCommand` as an array containing the deployed binary's absolute path. Uploaded source arrives on stdin; the host adds only trusted format/triangle-limit flags, enforces a deadline, caps stdout/stderr to 64 KiB, and verifies SDK revision, actual source SHA-256, backend and metrics. The single-file source ceiling is exactly `100 MiB` (`104857600` bytes), never raised by worker arguments; the separate `500 MiB` total per order is enforced by the host. Explicit SDK source rejection exits `2` and fails immediately. Source-specific execution failures (worker timeout, signal termination or malformed metric output) retry after `2s`, then `5s`, and stop after three file failures. Missing executables, storage failures, runtime/configuration failures and provenance mismatch remain platform faults with increasing minute backoff (capped at 15 minutes per interval), without consuming the file failure budget. The once-per-minute host task remains crash/restart/admission recovery; normal file retries use direct delayed dispatch. Other worker failures exit `3`. Error paths never return substitute volume.

## CAD display preview

The same trusted executable accepts `--preview --format=step` (or `stp`) and `--max-triangles=200000`. This branch uses only the public Gmsh C API already provided by the pinned dependency: `gmshModelOccImportShapes` forces STEP interpretation, `Geometry.OCCTargetUnit=MM` normalizes coordinates, surface meshing creates triangles, and `gmshWrite` creates a binary STL in a private temporary directory. It does not call `CalculateReader`, recompute quoted volume, alter source archives, write model fields, or supply metrics to pricing. STL, OBJ and 3MF browser display use the original models and their frontend loaders instead.

Preview stdin is limited to `32 MiB`; measurement of one source is limited to `100 MiB`, independently from the host’s `500 MiB` total order budget. Preview meshing is single-threaded and rejects more than 128 solids, 4096 faces or 20000 total entities before meshing. Preview output is limited to 200000 triangles and `10000084` bytes. The parent process enforces a 20-second execution deadline and shares its native-execution permit with model parsing. The CAD entry accepts no source or output path arguments: its fixed filenames are created within a private worker-owned directory and removed afterward, and uploaded text is never opened as a Gmsh script.

The two stdout contracts are independent:

| Mode | Successful stdout | Limit |
|---|---|---|
| Measurement, without `--preview` | Original JSON metrics, revision and source hash | Host caps stdout/stderr at 64 KiB |
| CAD display preview | Binary STL; first 16 bytes are `L3DP_PREVIEW_V1 ` including its trailing space, followed by 64 lowercase hex source SHA-256 bytes; standard triangle count starts at byte 80 | `84 + 50 * triangleCount`, at most 10000084 bytes |

The preview branch validates the whole binary STL and every float before writing stdout. Exit `4` means a preview resource budget was exceeded, `2` means an invalid/unsupported CAD source or invalid resulting display mesh, and `3` means runtime/configuration/I/O failure. Parent cancellation is separate. A preview failure affects only display; it cannot change parsing status, quotation or commercial snapshots. The HTTP preview is a read-only derived response without database or private-storage caching.

The builder adds the verified SDK's public header/library search paths to `CGO_CFLAGS` and `CGO_LDFLAGS`; no SDK source change, private import, overlay or linkname is used. Existing macOS/Linux library packaging and notices apply unchanged. The new CAD preview requires its own target-platform build verification; prior Linux measurement acceptance alone is not preview acceptance.

## Validation

```text
L3DP_GEOMETRY_WORKER=/absolute/l3dp-geometry L3DP_PREVIEW_WORKER=/absolute/l3dp-geometry GOWORK=off go -C apps/lina-plugins/l3dp test -race ./backend/internal/service/modeling/... -count=1
```

Set these environment values using your shell's normal syntax. Without `L3DP_GEOMETRY_WORKER`, real process-dependent integration tests explicitly skip; quota and pure contract checks still run. The real CAD-preview wrapper check also requires `L3DP_PREVIEW_WORKER` pointing to that same freshly built binary. Deployment requires a built worker for every supported format.

Plugin tests cover all five formats, source-unit conversion, missing runtime/retry behavior and invalid-source rejection. Regression samples prove overlapping 3MF components/build items produce `15 mm³` instead of a duplicated `16 mm³`, disconnected reversed OBJ shells produce `9 mm³`, and inward 3MF shells are rejected. Sample provenance is recorded in `backend/internal/service/modeling/internal/geometry/testdata/SOURCES.md`. The SDK itself was separately verified with its 47-file reference suite and race tests. Local preview changes run only the worker’s existing eight SDK-backed measurement cases plus preview-specific CAD/unit, malformed-source, source/triangle-budget and binary-validation tests; they do not rerun the upstream 47-file suite.

## Licenses

The selected SDK is `GPL-3.0-or-later`; Gmsh and Manifold retain their own upstream licenses. The build artifact includes the SDK `LICENSE`, `NOTICE`, `THIRD_PARTY_NOTICES.md` and dependency notices. See the pinned SDK's [third-party notices](https://github.com/wangle201210/volume3D/blob/1d2c2dca9428f5e5bd666c632c6aeca4b36e1308/THIRD_PARTY_NOTICES.md). This worker reuses official file and storage capabilities and introduces no file center, account, queue or scheduler.
