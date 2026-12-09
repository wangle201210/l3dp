# Geometry regression sources

The checked-in `cube.step` is the existing OCCT-generated 10 mm solid cube fixture. STL cube sources in tests are constructed analytically from independent vertices and oriented triangles.

The `thin_box.stl` file is copied byte-for-byte from `testdata/regression/fixtures/thin_box.stl` at [volume3D revision 1d2c2dca9428f5e5bd666c632c6aeca4b36e1308](https://github.com/wangle201210/volume3D/tree/1d2c2dca9428f5e5bd666c632c6aeca4b36e1308). Its SDK reference volume is approximately `2.4e-9 mm³` (`2.4e-12 cm³`); the process-boundary regression checks relative precision so fixed decimal rounding cannot discard a significant part of a thin model's volume.

Upstream project and fixture attribution remain documented in its `LICENSE`, `THIRD_PARTY_NOTICES.md` and `testdata/sources.json`.
