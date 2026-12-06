// Inspect only public 3MF package/build metadata. The official Three loader continues to decode all mesh coordinates.
import { unzipSync, zipSync } from "three/addons/libs/fflate.module.js";

const coreNamespace =
  "http://schemas.microsoft.com/3dmanufacturing/core/2015/02";
const materialNamespace =
  "http://schemas.microsoft.com/3dmanufacturing/material/2015/02";
const decodedLimit = 64 * 1024 * 1024,
  entryLimit = 128,
  groupLimit = 20000,
  depthLimit = 64;
const units: Record<string, number> = {
  micron: 0.001,
  millimeter: 1,
  centimeter: 10,
  inch: 25.4,
  foot: 304.8,
  meter: 1000,
};
const geometryTags = new Set(["vertex", "triangle", "vertices", "triangles"]);
const styleResources = new Set([
  "basematerials",
  "texture2d",
  "texture2dgroup",
  "colorgroup",
  "compositematerials",
  "multiproperties",
  "pbmetallicdisplayproperties",
  "displayproperties",
]);
// Three's getResourceType only builds triangle groups backed by these resources.
const trianglePropertyResources = new Set([
  "basematerials",
  "texture2dgroup",
  "colorgroup",
]);
function unsupported(reason: string): never {
  throw new Error(`此3MF${reason}，当前网页暂不支持预览；原文件仍可用于下单。`);
}
// Count every element start lexically before DOMParser allocates nodes, so unknown or metadata
// tags cannot expand a small compressed part into a multi-gigabyte DOM.
function boundElements(source: string, limit: number) {
  let count = 0;
  for (
    let index = source.indexOf("<");
    index !== -1;
    index = source.indexOf("<", index + 1)
  ) {
    const next = source.charCodeAt(index + 1);
    // Skip closing tags (/), declarations/comments (!) and processing instructions (?).
    if (next === 47 || next === 33 || next === 63) continue;
    if (++count > limit) unsupported("超过网页支持的元素数量");
  }
}
function xml(bytes: Uint8Array, elementLimit: number) {
  const source = new TextDecoder().decode(bytes);
  if (/<!DOCTYPE|<!ENTITY/i.test(source)) unsupported("包含不支持的XML声明");
  boundElements(source, elementLimit);
  const document = new DOMParser().parseFromString(source, "application/xml");
  if (document.getElementsByTagName("parsererror").length)
    unsupported("的模型元数据无法读取");
  return document;
}
function children(parent: Element, name: string) {
  return Array.from(parent.children).filter(
    (child) => child.localName === name && child.namespaceURI === coreNamespace,
  );
}
function identifier(value: string | null) {
  if (
    !value ||
    !/^[1-9]\d*$/.test(value) ||
    !Number.isSafeInteger(Number(value))
  )
    unsupported("包含无法识别的部件标识");
  return value;
}
interface ObjectInfo {
  components: string[];
  groups: number;
}
interface Cost {
  groups: number;
  depth: number;
}
export interface ThreeMFMetadata {
  data: ArrayBuffer;
  printable: boolean[];
  unitScale: number;
}

// Reject unsupported combinations before Three constructs prototypes for every resource, including non-printable ones.
export function inspectThreeMF(
  data: ArrayBuffer,
  triangleLimit: number,
): ThreeMFMetadata {
  let entries = 0,
    total = 0;
  const names = new Set<string>();
  let files: Record<string, Uint8Array>;
  try {
    // First pass reads directory metadata only, before allocating any expanded entry.
    unzipSync(new Uint8Array(data), {
      filter(entry) {
        entries++;
        total += Math.max(entry.originalSize, entry.size);
        const name = entry.name.replace(/\/$/, "");
        if (
          entries > entryLimit ||
          !Number.isSafeInteger(total) ||
          total > decodedLimit
        )
          unsupported("超过网页支持的压缩资源限制");
        if (
          !name ||
          name.startsWith("/") ||
          name.includes("\\") ||
          name
            .split("/")
            .some(
              (part) =>
                part === "." ||
                part === ".." ||
                !part ||
                ["__proto__", "constructor", "prototype"].includes(part),
            ) ||
          names.has(name.toLowerCase())
        )
          unsupported("包含不支持的文件包路径");
        names.add(name.toLowerCase());
        return false;
      },
    });
    files = unzipSync(new Uint8Array(data));
  } catch (cause) {
    if (cause instanceof Error && cause.message.startsWith("此3MF"))
      throw cause;
    unsupported("的文件包无法读取");
  }
  if (
    Object.values(files).reduce((sum, bytes) => sum + bytes.byteLength, 0) >
    decodedLimit
  )
    unsupported("超过网页支持的解压资源限制");
  const parts = Object.keys(files).filter((name) => /\.model$/i.test(name));
  if (parts.length !== 1 || !/^3D\/[^/]+\.model$/.test(parts[0]!))
    unsupported("使用多个模型部件或非核心部件布局");
  const part = parts[0]!,
    bytes = files[part]!;
  const source = new TextDecoder().decode(bytes);
  const lexical = { vertex: 0, triangle: 0, object: 0, component: 0, item: 0 };
  // Bound DOM allocation for unused/non-printable geometry as well as the measured printable build.
  for (const tag of source.matchAll(
    /<(?:[^<>\s/:]+:)?(vertex|triangle|object|component|item)(?=[\s/>])/g,
  )) {
    const name = tag[1] as keyof typeof lexical;
    lexical[name]++;
    const limit =
      name === "vertex"
        ? triangleLimit * 3
        : name === "triangle"
          ? triangleLimit
          : groupLimit;
    if (lexical[name] > limit) unsupported("超过网页支持的几何复杂度");
  }
  // Legitimate content is bounded by the vertex/triangle budget plus a fixed allowance for structure and metadata.
  const document = xml(bytes, triangleLimit * 4 + groupLimit * 2),
    model = document.documentElement;
  if (model.localName !== "model" || model.namespaceURI !== coreNamespace)
    unsupported("使用未知模型规范");
  const unit = model.getAttribute("unit") || "millimeter",
    unitScale = Object.hasOwn(units, unit) ? units[unit] : undefined;
  if (!unitScale) unsupported("使用未知长度单位");
  for (const prefix of (model.getAttribute("requiredextensions") || "")
    .trim()
    .split(/\s+/)
    .filter(Boolean)) {
    const namespace =
      model.lookupNamespaceURI?.(prefix) ||
      model.getAttribute(`xmlns:${prefix}`);
    if (namespace !== coreNamespace && namespace !== materialNamespace)
      unsupported("需要尚未支持的模型扩展");
  }
  const resources = children(model, "resources"),
    builds = children(model, "build");
  if (resources.length !== 1 || builds.length !== 1)
    unsupported("的资源或打印组合不完整");
  if (!files["_rels/.rels"]) unsupported("缺少核心模型引用");
  const relationships = Array.from(
    xml(files["_rels/.rels"]!, groupLimit).getElementsByTagName("*"),
  );
  const referenced = relationships.filter(
    (entry) =>
      entry.localName === "Relationship" &&
      /\.model$/i.test(entry.getAttribute("Target") || ""),
  );
  if (
    referenced.length !== 1 ||
    referenced[0]!.getAttribute("TargetMode") === "External" ||
    referenced[0]!.getAttribute("Target")?.replace(/^\//, "") !== part
  )
    unsupported("使用不支持的模型部件引用");
  let changed = false,
    vertices = 0,
    triangles = 0,
    metadataNodes = 0;
  const objects = new Map<string, ObjectInfo>(),
    resourceTypes = new Map<string, string>();
  for (const resource of Array.from(resources[0]!.children)) {
    if (
      (resource.localName === "object" &&
        resource.namespaceURI !== coreNamespace) ||
      (resource.localName !== "object" &&
        (!styleResources.has(resource.localName) ||
          ![coreNamespace, materialNamespace].includes(
            resource.namespaceURI || "",
          )))
    )
      unsupported("使用尚未支持的资源扩展");
    const id = identifier(resource.getAttribute("id"));
    if (resourceTypes.has(id)) unsupported("存在重复资源标识");
    resourceTypes.set(id, resource.localName);
  }
  const checkTransform = (element: Element) => {
    if (
      Array.from(element.attributes).some(
        (attribute) =>
          attribute.localName === "path" || attribute.name.endsWith(":path"),
      )
    )
      unsupported("使用Production跨部件路径");
    const value = element.getAttribute("transform");
    if (value === null) return;
    const values = value.trim().split(/\s+/);
    if (
      values.length !== 12 ||
      values.some(
        (value) =>
          !/^[+-]?(?:\d+(?:\.\d*)?|\.\d+)(?:[eE][+-]?\d+)?$/.test(value) ||
          !Number.isFinite(Number(value)),
      )
    )
      unsupported("包含无法准确显示的部件变换");
    const normalized = values.join(" ");
    if (value !== normalized) {
      element.setAttribute("transform", normalized);
      changed = true;
    }
  };
  for (const element of Array.from(resources[0]!.getElementsByTagName("*"))) {
    if (!geometryTags.has(element.localName) && ++metadataNodes > groupLimit)
      unsupported("超过网页支持的资源数量");
  }
  if (
    Array.from(resources[0]!.getElementsByTagName("*")).filter(
      (element) => element.localName === "object",
    ).length !== children(resources[0]!, "object").length
  )
    unsupported("使用非核心的嵌套对象资源");
  for (const object of children(resources[0]!, "object")) {
    const id = identifier(object.getAttribute("id")),
      meshes = children(object, "mesh"),
      components = children(object, "components");
    if (
      Array.from(object.children).some(
        (entry) =>
          entry.namespaceURI !== coreNamespace ||
          !["mesh", "components", "metadata"].includes(entry.localName),
      )
    )
      unsupported("使用尚未支持的几何扩展");
    if (meshes.length + components.length !== 1)
      unsupported("的部件几何定义不完整");
    if (meshes.length) {
      const mesh = meshes[0]!;
      if (
        Array.from(mesh.children).some(
          (entry) =>
            entry.namespaceURI !== coreNamespace ||
            !["vertices", "triangles"].includes(entry.localName),
        )
      )
        unsupported("使用尚未支持的网格扩展");
      const vertexContainers = children(mesh, "vertices"),
        triangleContainers = children(mesh, "triangles");
      if (
        vertexContainers.length !== 1 ||
        triangleContainers.length !== 1 ||
        Array.from(vertexContainers[0]!.children).some(
          (entry) =>
            entry.localName !== "vertex" ||
            entry.namespaceURI !== coreNamespace,
        ) ||
        Array.from(triangleContainers[0]!.children).some(
          (entry) =>
            entry.localName !== "triangle" ||
            entry.namespaceURI !== coreNamespace,
        )
      )
        unsupported("使用非核心的网格数据布局");
      const vertexList = mesh.getElementsByTagNameNS(coreNamespace, "vertex"),
        faceList = mesh.getElementsByTagNameNS(coreNamespace, "triangle");
      vertices += vertexList.length;
      triangles += faceList.length;
      if (
        vertices > triangleLimit * 3 ||
        triangles > triangleLimit ||
        !vertexList.length ||
        !faceList.length
      )
        unsupported("超过网页支持的网格资源限制");
      const groups = new Set<string>();
      for (const triangle of Array.from(faceList)) {
        const pid = triangle.getAttribute("pid") || object.getAttribute("pid");
        if (pid && !resourceTypes.has(pid))
          unsupported("的表面资源引用无法读取");
        if (pid && !trianglePropertyResources.has(resourceTypes.get(pid)!))
          unsupported("使用尚未支持的三角面属性资源");
        groups.add(
          `${pid || "default"}:${pid && resourceTypes.get(pid) === "basematerials" ? triangle.getAttribute("p1") || object.getAttribute("pindex") || "0" : "0"}`,
        );
        if (groups.size > groupLimit) unsupported("超过网页支持的表面分组数量");
      }
      objects.set(id, { components: [], groups: groups.size + 1 });
    } else {
      const refs: string[] = [];
      for (const child of Array.from(components[0]!.children)) {
        if (
          child.localName !== "component" ||
          child.namespaceURI !== coreNamespace
        )
          unsupported("使用尚未支持的部件组合");
        checkTransform(child);
        refs.push(identifier(child.getAttribute("objectid")));
      }
      if (!refs.length) unsupported("包含空部件组合");
      objects.set(id, { components: refs, groups: 1 });
    }
  }
  const memo = new Map<string, Cost>(),
    visiting = new Set<string>();
  function cost(id: string, level = 1): Cost {
    if (level > depthLimit || visiting.has(id))
      unsupported("的部件组合过深或循环引用");
    const cached = memo.get(id);
    if (cached) {
      if (cached.depth + level - 1 > depthLimit) unsupported("的部件组合过深");
      return cached;
    }
    const object = objects.get(id);
    if (!object) unsupported("的部件引用不存在");
    visiting.add(id);
    let groups = object.groups,
      depth = 1;
    for (const child of object.components) {
      const next = cost(child, level + 1);
      groups += next.groups;
      depth = Math.max(depth, next.depth + 1);
      if (groups > groupLimit) unsupported("的部件组合超过网页资源限制");
    }
    visiting.delete(id);
    const result = { groups, depth };
    memo.set(id, result);
    return result;
  }
  let work = 1;
  for (const id of objects.keys()) {
    work += cost(id).groups;
    if (work > groupLimit) unsupported("的全部部件资源超过网页限制");
  }
  const printable: boolean[] = [];
  for (const item of Array.from(builds[0]!.children)) {
    if (item.localName !== "item" || item.namespaceURI !== coreNamespace)
      unsupported("使用尚未支持的打印组合");
    checkTransform(item);
    work += cost(identifier(item.getAttribute("objectid"))).groups;
    if (work > groupLimit) unsupported("的打印组合超过网页资源限制");
    const flag = item.getAttribute("printable")?.trim();
    if (flag && !["true", "false", "1", "0"].includes(flag))
      unsupported("的可打印标记无法识别");
    printable.push(flag !== "false" && flag !== "0");
  }
  if (!printable.some(Boolean)) unsupported("未包含可打印部件");
  if (changed) {
    files[part] = new TextEncoder().encode(
      new XMLSerializer().serializeToString(document),
    );
    const normalized = zipSync(files, { level: 1 });
    data = normalized.buffer.slice(
      normalized.byteOffset,
      normalized.byteOffset + normalized.byteLength,
    ) as ArrayBuffer;
  }
  return { data, printable, unitScale };
}
