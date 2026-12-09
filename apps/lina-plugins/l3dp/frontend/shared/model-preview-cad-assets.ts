import wasm from "occt-import-js/dist/occt-import-js.wasm?url";
import importerLicense from "occt-import-js/dist/license.occt-import-js.txt?no-inline&url";
import occtLicense from "occt-import-js/dist/license.occt.txt?no-inline&url";
import occtException from "./licenses/OCCT-exception.txt?no-inline&url";

import gizmoLicense from "./licenses/three-viewport-gizmo-MIT.txt?no-inline&url";

export default {
  wasm,
  notices: [importerLicense, occtLicense, occtException, gizmoLicense],
};
