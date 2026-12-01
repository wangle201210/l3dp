# Geometry regression sources

The files `overlap_components.3mf`, `overlap_build.3mf`, `reversed_disconnected.obj` and `inward_shell.3mf` are copied without geometry changes from [volume3D revision 1d2c2dca9428f5e5bd666c632c6aeca4b36e1308](https://github.com/wangle201210/volume3D/tree/1d2c2dca9428f5e5bd666c632c6aeca4b36e1308).

| Local file                  | Upstream path                                      | Expected result                 |
| --------------------------- | -------------------------------------------------- | ------------------------------- |
| `overlap_components.3mf`    | `testdata/regression/audit/overlap_components.3mf` | `15 mm³` union                  |
| `overlap_build.3mf`         | `testdata/regression/audit/overlap_items.3mf`      | `15 mm³` union                  |
| `reversed_disconnected.obj` | `testdata/regression/audit/disjoint_reversed.obj`  | `9 mm³` normalized shells       |
| `inward_shell.3mf`          | `testdata/samples/cube_grid.3mf`                   | Rejected inward 3MF outer shell |

The checked-in `cube.step` is the existing OCCT-generated 10 mm solid cube fixture. Mesh cube sources in tests are constructed analytically and wrapped in valid core 3MF package relationships. Upstream project and fixture attribution remain documented in its `LICENSE`, `THIRD_PARTY_NOTICES.md` and `testdata/sources.json`.

The `thin_box.obj` and `thin_box.stl` files are copied byte-for-byte from `testdata/regression/fixtures/` at the same pinned SDK revision. Their SDK reference volumes are approximately `2.4e-9 mm³` (`2.4e-12 cm³`); the process-boundary regression checks relative precision so fixed decimal rounding cannot discard a significant part of a thin model's volume.
