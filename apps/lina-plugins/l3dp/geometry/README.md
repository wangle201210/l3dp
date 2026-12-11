# volume3D geometry worker

All three accepted source extensions (`stl`, `stp`, `step`) use one trusted Go executable calling the actual [volume3D SDK](https://github.com/wangle201210/volume3D/tree/11a0b84db49d19fc4671e2aef2b2e12e3b414aa2). The pinned SDK revision is `11a0b84db49d19fc4671e2aef2b2e12e3b414aa2`, requiring `Go 1.26+`, mandatory `CGO`, `Gmsh 4.15.2` / `OpenCASCADE`, and `Manifold 3.3.2`.

`Manifold` validates closed mesh shells and computes Boolean union volume. `Gmsh` imports and unions CAD solids before measurement. STL uses the current business assumption of millimeters, passed explicitly as `UnitMillimeter`; STP and STEP use source-declared units. Metrics return decimal cubic centimeters and millimeter dimensions. They describe solid geometry, not slicer infill/support/purge consumption.

The pinned revision skips already-visited face indices during STL self-intersection checks while retaining all original geometric predicates. A 210,692-face private acceptance model improved from 67.003s to 1.857s on macOS ARM64 with identical measurements and source hash; timings depend on geometry and hardware.

The pinned SDK now also uses exact hierarchical bounds for dense candidate filtering and a fixed 17-axis contact buffer. Cheap sparse sweeps finish before index construction. Midpoint partitioning with balanced fallback and reuse of an already validated single-shell volume further reduce setup work. The final local cow-model median is 0.801s against a 2.143s baseline with identical results; this is model-specific rather than a universal runtime bound.

The CAD worker enables Gmsh 4.15.2 fast unbinding for Boolean operations after all source solids are consumed. The union kernel, result simplification and mass integration remain unchanged; only recursive topology-tag bookkeeping is avoided. The 10.77MiB local acceptance sample retains identical output and measures about 1.90s.

## Build and deploy

Prepare a separate checkout of the pinned SDK with its native dependencies according to its upstream README. The SDK checkout and generated native artifacts remain outside the delivered plugin source tree; do not modify the SDK module cache. On the currently verified macOS ARM64 environment the pinned native artifacts were reused from an existing identical SDK checkout and its full tests rerun successfully. The upstream dependency setup also supports macOS x86_64 and Linux x86_64. Linux AMD64 has been verified in the container image build; macOS x86_64 remains unverified. Windows native linking is currently unsupported by the pinned SDK and this builder rejects it explicitly.

From the repository root, run the plugin-owned Go build tool with an explicitly prepared absolute checkout path:

```text
go run apps/lina-plugins/l3dp/geometry/build/main.go -sdk-dir /absolute/volume3D -output .runtime/geometry-worker/l3dp-geometry
```

`L3DP_VOLUME3D_SDK` can supply the same SDK directory to an ordinary project build command without shell interpolation. The tool verifies the exact clean tracked SDK revision, stages worker sources into a temporary Go 1.26 module, runs real SDK-backed worker tests with `-race`, then builds the binary. It packages dynamic Gmsh libraries under the output directory's `native/` and retains SDK and dependency notices. Deploy the whole output directory; Manifold is statically linked. A test with the checkout's Gmsh directory temporarily absent confirmed that the packaged binary uses its adjacent libraries.

Worker source files use `//go:build ignore` only to exclude an independently compiled tool from the host's Go 1.25 workspace. `module.mod` pins the worker dependency. The builder removes that source marker in its temporary module. There is no optional geometry backend, native-capability switch or pure-Go/Python fallback, and no change to the host's Go module is required.

Configure plugin `model.workerCommand` as an array containing the deployed binary's absolute path. Uploaded source arrives on stdin; the host adds only trusted format/triangle-limit flags, enforces a deadline, caps stdout/stderr to 64 KiB, and verifies SDK revision, actual source SHA-256, backend and metrics. The single-file source ceiling is exactly `100 MiB` (`104857600` bytes), never raised by worker arguments; the separate `500 MiB` total per order is enforced by the host. Explicit SDK source rejection exits `2` and fails immediately. Source-specific execution failures (worker timeout, signal termination or malformed metric output) retry after `2s`, then `5s`, and stop after three file failures. Missing executables, storage failures, runtime/configuration failures and provenance mismatch remain platform faults with increasing minute backoff (capped at 15 minutes per interval), without consuming the file failure budget. The once-per-minute host task remains crash/restart/admission recovery; normal file retries use direct delayed dispatch. Other worker failures exit `3`. Error paths never return substitute volume.

## Client display preview

The worker only measures geometry for quotations. STL, STP and STEP previews are decoded by the browser from authorized original files; CAD display uses the separately packaged OpenCascade WebAssembly library in a Web Worker. No native preview process, derived STL cache or preview stdout protocol is used. Browser results never supply quotation metrics.

## Validation

```text
L3DP_GEOMETRY_WORKER=/absolute/l3dp-geometry GOWORK=off go -C apps/lina-plugins/l3dp test -race ./backend/internal/service/modeling/... -count=1
```

Set these environment values using your shell's normal syntax. Without `L3DP_GEOMETRY_WORKER`, real process-dependent integration tests explicitly skip; quota and pure contract checks still run. Deployment requires a built worker for every supported format.

Plugin tests cover all three formats, source-unit conversion, missing runtime/retry behavior and invalid-source rejection. Regression samples retain thin STL precision, closed-shell validation and source-declared CAD units. Sample provenance is recorded in `backend/internal/service/modeling/internal/geometry/testdata/SOURCES.md`. The SDK itself was separately verified with its 47-file reference suite and race tests. The current worker runs its supported SDK-backed measurement and rejection tests; browser preview has separate WebAssembly and lifecycle validation.

## Licenses

The selected SDK is `GPL-3.0-or-later`; Gmsh and Manifold retain their own upstream licenses. The build artifact includes the SDK `LICENSE`, `NOTICE`, `THIRD_PARTY_NOTICES.md` and dependency notices. See the pinned SDK's [third-party notices](https://github.com/wangle201210/volume3D/blob/11a0b84db49d19fc4671e2aef2b2e12e3b414aa2/THIRD_PARTY_NOTICES.md). This worker reuses official file and storage capabilities and introduces no file center, account, queue or scheduler.
