// Keep the draft separate from the active quote until all affected lines pass validation.
export interface PrintSelection {
  id: number;
  materialId: number | undefined;
  quantity: number;
}

export interface MaterialBatch {
  modelIds: number[];
  mode: "replace" | "append";
  materialIds: number[];
}

export function planMaterialBatch(
  selections: Record<number, PrintSelection[]>,
  orderIds: number[],
  batch: MaterialBatch,
) {
  const targets = new Set(batch.modelIds);
  const materials = [...new Set(batch.materialIds)];
  const changes = new Map<number, PrintSelection[]>();
  let merged = 0,
    skipped = 0,
    count = 0,
    issue = "";
  for (const id of orderIds) {
    const lines = selections[id] || [];
    count += lines.length;
    if (!targets.has(id) || !materials.length || !lines.length) continue;
    if (batch.mode === "replace") {
      if (lines.length === 1 && lines[0]!.materialId === materials[0]) continue;
      if (lines.length > 1) merged++;
      const quantity = lines.reduce((sum, line) => sum + line.quantity, 0);
      if (
        lines.some(
          (line) => !Number.isSafeInteger(line.quantity) || line.quantity < 1,
        ) ||
        quantity > 10000
      )
        issue = "每个模型合并后需为 1 至 10000 件，请先调整数量。";
      count -= lines.length - 1;
      changes.set(id, [
        { id: lines[0]!.id, materialId: materials[0], quantity },
      ]);
    } else {
      const existing = new Set(lines.map((line) => line.materialId));
      const additions = materials.filter(
        (materialId) => !existing.has(materialId),
      );
      skipped += materials.length - additions.length;
      if (!additions.length) continue;
      count += additions.length;
      changes.set(id, [
        ...lines,
        ...additions.map((materialId) => ({ id: 0, materialId, quantity: 1 })),
      ]);
    }
  }
  if (count > 100)
    issue = `应用后共 ${count} 项，每单最多 100 项，请减少模型或材料。`;
  return { changes, count, merged, skipped, issue };
}
