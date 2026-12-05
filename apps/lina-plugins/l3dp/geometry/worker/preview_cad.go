//go:build ignore

// This file uses only the public Gmsh 4.15.2 C API for CAD display triangulation; it never calls or modifies SDK internals.
package main

/*
#cgo darwin LDFLAGS: -lgmsh -lm
#cgo linux LDFLAGS: -lgmsh -lm
#include <stdlib.h>
#include <math.h>
#include "gmshc.h"

// All paths are owned by the private worker directory. Only a forced STEP importer is used: never gmshOpen or script interpretation.
static int l3dp_cad_preview(const char *source, const char *target, size_t maximum) {
  int error = 0, finalError = 0, result = 3;
  int *entities = NULL;
  size_t count = 0;
  size_t *elements = NULL, *nodes = NULL, elementCount = 0, nodeCount = 0;
  double xmin, ymin, zmin, xmax, ymax, zmax, diagonal;
  gmshInitialize(0, NULL, 0, 0, &error);
  if(error) return 3;
#define L3DP_OPTION(name, value) do { gmshOptionSetNumber(name, value, &error); if(error) goto done; } while(0)
  L3DP_OPTION("General.Terminal", 0);
  L3DP_OPTION("General.NumThreads", 1);
  L3DP_OPTION("Mesh.MaxNumThreads1D", 1);
  L3DP_OPTION("Mesh.MaxNumThreads2D", 1);
  L3DP_OPTION("Mesh.MaxNumThreads3D", 1);
  L3DP_OPTION("Mesh.Binary", 1);
  L3DP_OPTION("Mesh.SaveAll", 1);
  L3DP_OPTION("Mesh.ElementOrder", 1);
  L3DP_OPTION("Mesh.RecombineAll", 0);
  L3DP_OPTION("Mesh.MeshSizeFromCurvature", 12);
  gmshOptionSetString("Geometry.OCCTargetUnit", "MM", &error);
  if(error) goto done;
  gmshModelOccImportShapes(source, &entities, &count, 1, "step", &error);
  if(error || !count) { result = 2; goto done; }
  if(count > 256) { result = 4; goto done; }
  gmshFree(entities); entities = NULL;
  gmshModelOccSynchronize(&error);
  if(error) { result = 2; goto done; }
  // Reject overly fragmented input before meshing: at most 128 solids, 4096 faces and 20000 total entities.
  gmshModelGetEntities(&entities, &count, 3, &error);
  if(error || !count) { result = 2; goto done; }
  if(count > 256) { result = 4; goto done; }
  gmshFree(entities); entities = NULL;
  gmshModelGetEntities(&entities, &count, 2, &error);
  if(error || !count) { result = 2; goto done; }
  if(count > 8192) { result = 4; goto done; }
  gmshFree(entities); entities = NULL;
  gmshModelGetEntities(&entities, &count, -1, &error);
  if(error) { result = 2; goto done; }
  if(count > 40000) { result = 4; goto done; }
  gmshFree(entities); entities = NULL;
  gmshModelGetBoundingBox(-1, -1, &xmin, &ymin, &zmin, &xmax, &ymax, &zmax, &error);
  diagonal = sqrt((xmax-xmin)*(xmax-xmin)+(ymax-ymin)*(ymax-ymin)+(zmax-zmin)*(zmax-zmin));
  if(error || !isfinite(diagonal) || diagonal <= 0) { result = 2; goto done; }
  L3DP_OPTION("Mesh.MeshSizeMin", diagonal / 120.0);
  L3DP_OPTION("Mesh.MeshSizeMax", diagonal / 30.0);
  gmshModelMeshGenerate(2, &error);
  if(error) { result = 2; goto done; }
  gmshModelMeshGetElementTypes(&entities, &count, 2, -1, &error);
  if(error || count != 1 || entities[0] != 2) { result = 2; goto done; }
  gmshFree(entities); entities = NULL;
  gmshModelMeshGetElementsByType(2, &elements, &elementCount, &nodes, &nodeCount, -1, 0, 1, &error);
  if(error || !elementCount || nodeCount != elementCount * 3) { result = 2; goto done; }
  if(elementCount > maximum) { result = 4; goto done; }
  gmshWrite(target, &error);
  if(error) goto done;
  result = 0;
done:
  gmshFree(entities);
  gmshFree(elements);
  gmshFree(nodes);
  gmshFinalize(&finalError);
  if(finalError && result == 0) result = 3;
  return result;
#undef L3DP_OPTION
}
*/
import "C"

import "unsafe"

// renderCADPreview is single-process work; the parent enforces its 20-second deadline and serializes native execution.
func renderCADPreview(source, target string, maxTriangles int) int {
	input := C.CString(source)
	output := C.CString(target)
	defer C.free(unsafe.Pointer(input))
	defer C.free(unsafe.Pointer(output))
	return int(C.l3dp_cad_preview(input, output, C.size_t(maxTriangles)))
}
