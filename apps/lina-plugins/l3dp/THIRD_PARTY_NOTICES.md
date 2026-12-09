# Browser preview dependency notices

Browser model previews use these upstream components. Framework-owned Vue and Ant dependencies continue to use the host's existing copies and notices.

| Component | Version | License | Use |
|---|---|---|---|
| Three.js | 0.187.0 | MIT | STL decoding and WebGL display |
| occt-import-js | 0.0.23 | LGPL-2.1 | Browser STEP/STP import through its public API |
| Open CASCADE Technology | 7.6.1, source commit `d2abb6d844231cb8f29be6894440874a4700e4a5` | LGPL-2.1 with the Open CASCADE exception | CAD kernel in the upstream WebAssembly artifact |

The `occt-import-js` JavaScript and WebAssembly are used without modifying their source or binary. Bundling rewrites the JavaScript module wrapper and asset URLs; the WebAssembly bytes remain unchanged. The build publishes the package's original `dist/license.occt-import-js.txt` and `dist/license.occt.txt`, plus the upstream Open CASCADE exception, alongside the worker/WASM assets. The source exception text is retained in `frontend/shared/licenses/OCCT-exception.txt`.

Source and build materials:

- [occt-import-js 0.0.23](https://github.com/kovacsv/occt-import-js/tree/0.0.23)
- [Open CASCADE pinned source](https://github.com/Open-Cascade-SAS/OCCT/tree/d2abb6d844231cb8f29be6894440874a4700e4a5)
- [Open CASCADE exception](https://github.com/Open-Cascade-SAS/OCCT/blob/d2abb6d844231cb8f29be6894440874a4700e4a5/OCCT_LGPL_EXCEPTION.txt)
- [Three.js license](https://github.com/mrdoob/three.js/blob/r187/LICENSE)

The browser importer is separate from the server's pinned `volume3D` measurement worker. Browser geometry is used only for display and never determines prices. Server worker notices remain in `geometry/README.md` and its deployed license directory.
