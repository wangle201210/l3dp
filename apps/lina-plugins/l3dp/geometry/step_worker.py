"""Read STEP bytes on stdin and output verified OCCT solid metrics as one JSON record.

The caller owns the executable path, timeout and input budget. No uploaded source is
executed. OCCT normalizes STEP source units to millimeters before volume measurement.
"""
import contextlib
import json
import math
import os
import sys
import tempfile


class InvalidGeometry(ValueError):
    """An explicit validation failure in uploaded source geometry."""


def main():
    from OCP.Bnd import Bnd_Box
    from OCP.BRepBndLib import BRepBndLib
    from OCP.BRepCheck import BRepCheck_Analyzer
    from OCP.BRepGProp import BRepGProp
    from OCP.GProp import GProp_GProps
    from OCP.IFSelect import IFSelect_RetDone
    from OCP.STEPControl import STEPControl_Reader
    from OCP.TopAbs import TopAbs_SOLID, TopAbs_FACE, TopAbs_EDGE, TopAbs_VERTEX
    from OCP.TopExp import TopExp_Explorer

    body = sys.stdin.buffer.read(500 * 1024 * 1024 + 1)
    if not body or len(body) > 500 * 1024 * 1024:
        raise InvalidGeometry("STEP input exceeds worker budget")
    if b"ISO-10303-21" not in body[:4096].upper():
        raise InvalidGeometry("STEP content header is missing")
    name = None
    try:
        with tempfile.NamedTemporaryFile(suffix=".step", delete=False) as source:
            source.write(body)
            name = source.name
        # OCCT writes native diagnostics to C stdout; isolate it from the JSON protocol.
        with tempfile.TemporaryFile(mode="w+b") as diagnostics:
            saved_stdout = os.dup(1)
            try:
                os.dup2(diagnostics.fileno(), 1)
                reader = STEPControl_Reader()
                if reader.ReadFile(name) != IFSelect_RetDone or reader.TransferRoots() <= 0:
                    raise InvalidGeometry("OCCT could not transfer STEP geometry")
                shape = reader.OneShape()
                if shape.IsNull() or not BRepCheck_Analyzer(shape).IsValid():
                    raise InvalidGeometry("STEP shape is invalid")
                solids = TopExp_Explorer(shape, TopAbs_SOLID)
                if not solids.More():
                    raise InvalidGeometry("STEP contains no closed solid")
                for kind in (TopAbs_FACE, TopAbs_EDGE, TopAbs_VERTEX):
                    if TopExp_Explorer(shape, kind, TopAbs_SOLID).More():
                        raise InvalidGeometry("STEP contains geometry outside closed solids")
                props = GProp_GProps()
                BRepGProp.VolumeProperties_s(shape, props)
                volume = abs(props.Mass()) / 1000
                bounds = Bnd_Box()
                BRepBndLib.Add_s(shape, bounds)
                x0, y0, z0, x1, y1, z1 = bounds.Get()
                dimensions = [x1-x0, y1-y0, z1-z0]
                if not all(math.isfinite(v) and v > 0 for v in [volume, *dimensions]):
                    raise InvalidGeometry("STEP metrics are not finite positive values")
            finally:
                os.dup2(saved_stdout, 1)
                os.close(saved_stdout)
        print(json.dumps({"volumeCm3": format(volume, ".12f"),
                          "dimensionsMm": [format(v, ".12f") for v in dimensions],
                          "unit": "mm", "unitAssumed": False,
                          "watertight": True, "triangles": 0}))
    finally:
        if name:
            with contextlib.suppress(FileNotFoundError):
                os.unlink(name)


if __name__ == "__main__":
    try:
        main()
    except InvalidGeometry as error:
        # Exit 2 is reserved for the explicit source-validation failures above.
        print("Invalid STEP geometry: " + str(error), file=sys.stderr)
        sys.exit(2)
    except Exception as error:
        # ImportError, OSError and unexpected OCCT/runtime failures may recover without changing the model.
        print("STEP runtime unavailable: " + str(error), file=sys.stderr)
        sys.exit(3)
