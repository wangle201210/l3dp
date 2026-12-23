# In-process geometry SDK

The plugin backend calls `volume3D.Calculate` directly for `STL`, `STP` and `STEP`, linking the SDK into the `lina` application. The pinned revision is [`0badf4a6c341b968c66ba89743a1a05b0c797613`](https://github.com/wangle201210/volume3D/tree/0badf4a6c341b968c66ba89743a1a05b0c797613). The adapter passes already verified source bytes without copying them into a child process. Model ownership, private archives, persisted claims, registration and quotation remain in the existing modeling service and official capabilities.

## Measurements and limits

The build requires `Go 1.26+`, mandatory `CGO`, `Gmsh 4.15.2` / `OpenCASCADE` and `Manifold 3.3.2`. In strict mode, Manifold validates mesh solids and measures their union; Gmsh imports CAD solids and merges them only in strict mode. STL explicitly assumes millimeters; STP/STEP use declared source units. Output preserves decimal round-trip precision for cubic-centimeter volume and millimeter dimensions, including thin positive solids. These measurements describe solid geometry rather than slicer infill, supports or material changes.

The single-source ceiling remains `100 MiB` (`104857600` bytes), with `500 MiB` (`524288000` bytes) per order counted across distinct models. The configured triangle budget remains independent. File calculation timeouts or invalid measurements use the existing two-second/five-second retries and three-file-failure limit. Storage and SDK runtime faults retain increasing minute-based platform backoff, capped at 15 minutes per interval; they do not consume file-failure attempts. Immediate dispatch and minute-based recovery remain owned by the modeling service and official scheduler.

Seekable uploads are hashed and archived as streams. The parser checks the stored size and digest before measuring the source. When the binary `STL` face count matches the file length, the plugin checks the triangle budget before invoking the SDK. In non-strict mode an odd face count or a degenerate triangle rules out the closed-shell fast path before allocating topology maps. Projection processes 128 faces per batch and the estimate still includes every original face. Strict measurement and repair still expand the mesh, so process memory can exceed the file size limit.

The plugin defaults to fast STL measurement. Set `model.strictSTL: true` in the plugin configuration and restart the backend for strict validation of subsequent parses. A single closed shell with consistent winding, paired edges and a plausible volume is priced using absolute signed volume. Its parser version ends in `-fast`. Skipping intersection tests may overestimate or underestimate volume. Manual review remains necessary. `STP` and `STEP` are unaffected.

If fast measurement fails, non-strict mode first attempts an estimate for STL files with up to 2,000,000 faces. A successful estimate returns immediately. Otherwise strict measurement runs, followed by bounded local repair if needed. The maximum spread across two grid resolutions, three axes and overlap-corrected signed volumes is 1%. This checks consistency only. The intended design volume of a damaged mesh is unknown. These quotes carry `estimated=true`, `watertight=false` and a parser version ending in `-estimate`. Review the original after payment.

`STP` and `STEP` share the independent `model.strictCAD` setting. By default the plugin imports solids directly and sums their volumes, counting overlap multiple times in quotes. Set it to `true` and restart the backend to measure the Boolean union for subsequent parses. Existing model measurements and order snapshots remain unchanged.

Only STL files with at most 1,000,000 original triangles are eligible for local repair after strict parsing fails. The SDK handles repeated or degenerate facets, small attached fragments, tiny triangular gaps and localized intersections in memory. The repaired mesh must pass the original solid checks before pricing. Valid inputs retain the existing triangle budget.

A successful repair sets `repaired=true` in private `base_metrics`. Volume and closure describe the measured solid. Dimensions, triangle count and digest refer to the original. Archives, previews and review downloads keep the uploaded bytes. Manufacturing still requires operator review. Existing failed models can be retried from the platform customer model list.

## Native execution boundary

The native SDK provides no cancellation API. Calls remain synchronous, with context checks before calculation and after it returns. An expired result is discarded before persistence. The service keeps its single parsing permit until the native call actually ends; it does not return early and leave detached calculations running. The deadline is therefore a soft execution budget, not a forced native termination guarantee.

The parsing permit applies to one host instance, matching the current single-instance deployment. With multiple instances, a native call that outlives its persistent claim lease can be claimed by another instance. Row-version checks still prevent an old result from overwriting a newer claim. Lease renewal for long-running multi-instance calculations is outside this single-instance delivery.

The SDK shares the host process. A native segmentation fault can terminate the host; Go recovery does not provide a process boundary. Whole-file snapshots and native geometry allocations also consume host memory. Deployment capacity and restart handling must account for this boundary.

## Build and deployment

The plugin [Dockerfile](../../../../../../hack/docker/Dockerfile) prepares the pinned SDK and native libraries, then uses the official `make build` entry for the application, plugin and frontend assets. The final Debian image contains `/app/lina`, dynamic Gmsh at `/usr/local/lib/libgmsh.so.4.15` and SDK/dependency notices under `/opt/l3dp/licenses/`. Manifold is statically linked. The runtime starts the single `lina` application executable.

The `L3DP Image` workflow builds and publishes `linux/amd64` on GitHub Actions. Production servers only pull and run that image; no server-side builds are performed. Native local development targets macOS/Linux with the prepared upstream toolchain. The pinned SDK does not support Windows native linking; no alternate parsing backend is provided.

## Local development and tests

Prepare a clean checkout at the pinned SDK revision and its native dependencies according to the SDK's own instructions. Keep this checkout and generated native artifacts outside the plugin source. Do not edit the Go module cache to add headers or libraries.

For local macOS development, copy the plugin's `go.mod` and `go.sum` to an ignored temporary modfile pair. Convert the plugin's existing relative `replace` targets to absolute paths for this temporary file, and replace `github.com/wangle201210/volume3D` with the absolute prepared checkout. This links the SDK's existing include/library settings without committing a machine-specific dependency override.

From the repository root, the following macOS/Linux shell example assumes `/absolute/l3dp-native.mod` is prepared as above:

```text
GOWORK=off CGO_ENABLED=1 go -C apps/lina-plugins/l3dp test -modfile=/absolute/l3dp-native.mod -race ./backend/internal/service/modeling/... -count=1
```

Database-dependent cases require a dedicated installed schema and use `L3DP_TEST_DATABASE` for a nondefault test database. Geometry test sources and their provenance remain under [testdata](testdata/SOURCES.md). Native dependencies are build prerequisites; geometry coverage is not enabled by a separate executable variable.

## Browser display and licensing

Browser previews remain independent: authorized source files are decoded and displayed by browser Web Workers, with OpenCascade WebAssembly for STP/STEP. Preview meshes never supply quotation measurements, and the server does not generate a preview mesh or derived cache.

The SDK is `GPL-3.0-or-later`; Gmsh and Manifold retain their upstream licenses. The image includes `volume3D-LICENSE`, `volume3D-NOTICE`, `volume3D-THIRD_PARTY_NOTICES.md`, `Gmsh-LICENSE.txt` and `Manifold-Apache-2.0.txt`. See the pinned SDK's [third-party notices](https://github.com/wangle201210/volume3D/blob/0badf4a6c341b968c66ba89743a1a05b0c797613/THIRD_PARTY_NOTICES.md).
