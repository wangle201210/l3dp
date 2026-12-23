<script setup lang="ts">
import {
  computed,
  onDeactivated,
  onMounted,
  onUnmounted,
  reactive,
  ref,
  watch,
} from "vue";
import {
  Alert,
  Flex,
  Button,
  Card,
  Checkbox,
  Col,
  Collapse,
  CollapsePanel,
  Empty,
  Form,
  Input,
  InputNumber,
  Modal,
  Pagination,
  Progress,
  Radio,
  Row,
  Drawer,
  Select,
  Spin,
  Steps,
  Statistic,
  Typography,
  Tag,
  Upload,
  type UploadFile,
  message,
} from "ant-design-vue";
import {
  CloudUploadOutlined,
  FileOutlined,
  ArrowRightOutlined,
  ArrowLeftOutlined,
  PlusOutlined,
  ReloadOutlined,
  CodeSandboxOutlined,
  ExperimentOutlined,
  EnvironmentOutlined,
  ControlOutlined,
  AppstoreOutlined,
  DownOutlined,
  UpOutlined,
  SafetyCertificateOutlined,
} from "@ant-design/icons-vue";
import {
  api,
  type RequestError,
  errorText,
  forgetCheckout,
  go,
  key,
  label,
  shippingLabel,
  money,
  paintingImageLimit,
  paintingImageIssue,
  query,
  rememberCheckout,
  customerOwner,
  request,
  resumeCheckout,
  path,
  account,
  ShopBindingError,
} from "../client";
import {
  forgetPreview,
  localPreview,
  rememberPreview,
  readThumbnail,
  saveThumbnail,
} from "../preview-cache";
import ModelPreview from "../../shared/ModelPreview.vue";
import ModelThumbnail from "../../shared/ModelThumbnail.vue";
import {
  previewFile,
  type PreviewModel,
} from "../../shared/model-preview-file";
import AddressBook from "./AddressBook.vue";
import BatchMaterialDrawer from "./BatchMaterialDrawer.vue";
import QuoteNumber from "./QuoteNumber.vue";
import UploadTour from "./UploadTour.vue";
import type { PrintSelection } from "./quote-batch-materials";
import { shippingAddressIssue } from "../../shared/shipping-address";
import type {
  Address,
  CheckoutRequest,
  Material,
  MaterialLabel,
  Model,
  Order,
  Page,
  Policy,
  Quotation,
  QuoteItem,
  ShippingProduct,
} from "../types";
import {
  indexMaterialPrices,
  materialPriceKey,
  materialProcessTitle,
  type MaterialQuoteSelection,
} from "./quote-material-prices";
const step = ref(0),
  loading = ref(true),
  uploading = ref(false),
  calculating = ref(false),
  submitting = ref(false),
  error = ref("");
const quoteRoot = ref<HTMLElement>();
const showUploadTour = ref(false);
const uploadPercent = ref(0),
  uploadName = ref("");
let uploadController: AbortController | undefined;
const models = ref<Model[]>([]),
  materials = ref<Material[]>([]),
  addresses = ref<Address[]>([]),
  policy = ref<Policy | null>(null),
  quotation = ref<Quotation | null>(null);
const selected = ref<number[]>([]),
  posts = ref<string[]>([]),
  expedited = ref(false),
  shippingProduct = ref<ShippingProduct>("2"),
  addressId = ref<number>(),
  remark = ref("");
const painting = ref(false);
// The default belongs to this draft only. Keep an explicit opt-out on return or re-quote.
const guideRead = ref(true);
const references = ref<UploadFile<string>[]>([]);
const pendingReferences = computed(
  () =>
    painting.value && references.value.some((file) => file.status !== "done"),
);
const referenceController = new AbortController();
function removeReference(file: UploadFile) {
  if (uncertain.value || submitting.value || file.status === "uploading")
    return false;
  if (file.thumbUrl) URL.revokeObjectURL(file.thumbUrl);
  references.value = references.value.filter((item) => item.uid !== file.uid);
  return false;
}
async function uploadReference(file: File) {
  if (!painting.value || submitting.value || uncertain.value) return false;
  const issue = paintingImageIssue(file, references.value.length);
  if (issue) {
    message.error({ content: issue, key: "painting-image" });
    return false;
  }
  // Reserve the slot synchronously so a multi-selection cannot exceed the limit.
  const item = reactive<UploadFile<string>>({
    uid: key(),
    name: file.name,
    status: "uploading",
    percent: 0,
  });
  references.value.push(item);
  const form = new FormData();
  form.append("file", file);
  const { signal } = referenceController;
  try {
    const result = await api<{ fileId: string }>("customer/painting-images", {
      method: "POST",
      body: form,
      signal,
      onUploadProgress: (value) => {
        item.percent = value;
      },
    });
    if (signal.aborted) return false;
    if (!result?.fileId) throw new Error("未收到效果图编号，请重新上传");
    item.response = result.fileId;
    item.thumbUrl = URL.createObjectURL(file);
    item.status = "done";
  } catch (e) {
    if (!signal.aborted) {
      item.status = "error";
      message.error("效果图上传失败，请移除后重试。" + errorText(e));
    }
  }
  return false;
}
const selections = ref<Record<number, PrintSelection[]>>({});
const batchOpen = ref(false);
const materialPage = ref(1),
  materialTotal = ref(0),
  catalogLoading = ref(false);
const pinnedMaterials = ref<MaterialLabel[]>([]);
const knownMaterials = computed(
  () =>
    new Map(
      [...pinnedMaterials.value, ...materials.value].map((m) => [m.id, m]),
    ),
);
let catalogController: AbortController | undefined;
const showIndividual = ref(true);
let nextSelectionId = 0;
const names = reactive<Record<number, string>>({});
const livePrices = ref<Record<string, QuoteItem>>({}),
  optionPrices = ref<Record<string, QuoteItem>>({});
const orderPreview =
  ref<
    Pick<
      Quotation,
      | "shippingAmountFen"
      | "pricingSnapshot"
      | "rushAmountFen"
      | "totalAmountFen"
    >
  >();
const pricesLoading = ref(false),
  optionLoading = ref(false),
  priceError = ref("");
const expandedMaterialItem = ref<number>();
let priceGeneration = 0;
let priceTimer: ReturnType<typeof setTimeout> | undefined;
let selectedPriceController: AbortController | undefined;
let optionsPriceController: AbortController | undefined;
let finalQuoteController: AbortController | undefined;
const postAmounts = computed(
  () =>
    new Map(
      orderPreview.value?.pricingSnapshot.postProcesses?.map((p) => [
        p.code,
        p.amountFen,
      ]),
    ),
);
const printSubtotal = computed(() => {
  if (!printItems.value.length) return undefined;
  let total = 0;
  for (const input of printItems.value) {
    const item = selectedPrice(input.modelId, input);
    if (!item || !Number.isSafeInteger(total + item.goodsAmountFen))
      return undefined;
    total += item.goodsAmountFen;
  }
  return total;
});
function selectedPrice(modelId: number, selection: PrintSelection) {
  if (priceError.value) return undefined;
  const item =
    livePrices.value[materialPriceKey(modelId, selection.materialId || 0)];
  return item?.quantity === selection.quantity ? item : undefined;
}
function availableMaterials(
  modelId: number,
  selectionId?: number,
): MaterialLabel[] {
  return materials.value.filter(
    (material) =>
      !selections.value[modelId]?.some(
        (item) => item.id !== selectionId && item.materialId === material.id,
      ),
  );
}
function addMaterial(modelId: number) {
  if (submitting.value || uncertain.value || printItems.value.length >= 100)
    return;
  const material = availableMaterials(modelId)[0];
  if (material)
    selections.value[modelId]!.push({
      id: ++nextSelectionId,
      materialId: material.id,
      quantity: 1,
    });
}
function removeMaterial(modelId: number, selectionId: number) {
  if (
    submitting.value ||
    uncertain.value ||
    selections.value[modelId]!.length <= 1
  )
    return;
  selections.value[modelId] = selections.value[modelId]!.filter(
    (item) => item.id !== selectionId,
  );
  if (expandedMaterialItem.value === selectionId)
    materialDropdown(modelId, selectionId, false);
}
function materialOptions(modelId: number, selection: PrintSelection) {
  const groups = new Map<
    string,
    {
      label: string;
      options: Array<{
        value: number;
        label: string;
        material: string;
        amountFen?: number;
      }>;
    }
  >();
  const options = availableMaterials(modelId, selection.id);
  const current = knownMaterials.value.get(selection.materialId || 0);
  if (current && !options.some((m) => m.id === current.id))
    options.unshift(current);
  for (const item of options) {
    const group = groups.get(item.processCode) || {
      label: materialProcessTitle(
        item.processCode,
        label("print_process", item.processCode),
      ),
      options: [],
    };
    const priceKey = materialPriceKey(modelId, item.id);
    const candidate =
      (expandedMaterialItem.value === selection.id
        ? optionPrices.value[priceKey]
        : undefined) ||
      (selection.materialId === item.id
        ? selectedPrice(modelId, selection)
        : undefined);
    const price =
      candidate?.quantity === selection.quantity ? candidate : undefined;
    const material = [item.name, item.color].filter(Boolean).join(" ");
    const amount = price ? money(price.goodsAmountFen) : "待报价";
    group.options.push({
      value: item.id,
      label: `${material} · ${amount}`,
      material,
      amountFen: price?.goodsAmountFen,
    });
    groups.set(item.processCode, group);
  }
  return [...groups.values()];
}
function stopMaterialPrices() {
  priceGeneration++;
  clearTimeout(priceTimer);
  selectedPriceController?.abort();
  optionsPriceController?.abort();
  finalQuoteController?.abort();
  finalQuoteController = undefined;
  calculating.value = false;
  selectedPriceController = undefined;
  optionsPriceController = undefined;
  orderPreview.value = undefined;
  livePrices.value = {};
  optionPrices.value = {};
  pricesLoading.value = false;
  optionLoading.value = false;
}
// The catalog is paged independently of the 100-line order. Keep labels only for
// the active order and the drawer's unfinished selections when leaving a page.
async function loadMaterialPage(page: number, draft: number[] = []) {
  if (submitting.value || uncertain.value || calculating.value) return;
  catalogController?.abort();
  const controller = new AbortController();
  catalogController = controller;
  catalogLoading.value = true;
  stopMaterialPrices();
  try {
    let [result, currentPolicy] = await Promise.all([
      api<Page<Material>>(`materials?page=${page}&pageSize=100`, {
        signal: controller.signal,
      }),
      policy.value && !priceError.value
        ? policy.value
        : api<Policy>("pricing", { signal: controller.signal }),
    ]);
    if (!alive || controller.signal.aborted) return;
    // A deactivation may have removed the last page while the buyer was confirming.
    if (page > 1 && !result.items?.length) {
      page = 1;
      result = await api<Page<Material>>("materials?page=1&pageSize=100", {
        signal: controller.signal,
      });
      if (!alive || controller.signal.aborted) return;
    }
    const retained = new Set([
      ...printItems.value.map((item) => item.materialId),
      ...draft,
    ]);
    pinnedMaterials.value = Array.from(knownMaterials.value.values()).filter(
      (m) => retained.has(m.id),
    );
    materials.value = result.items || [];
    materialTotal.value = result.total;
    materialPage.value = page;
    policy.value = currentPolicy;
    error.value = "";
    const valid = posts.value.filter((code) =>
      currentPolicy.postProcesses.some((p) => p.code === code),
    );
    if (valid.length !== posts.value.length) {
      posts.value = valid;
      message.warning("已移除停用的后处理，请重新确认服务选项。");
    }
    priceError.value = "";
    if (step.value === 1) scheduleMaterialPrices();
  } catch (cause) {
    if (!controller.signal.aborted && alive) {
      priceError.value = errorText(cause);
      if (step.value === 0 || batchOpen.value) message.error(priceError.value);
    }
  } finally {
    if (catalogController === controller) {
      catalogLoading.value = false;
      catalogController = undefined;
    }
  }
}

// A new policy or material revision invalidates the complete displayed batch,
// including rows outside the current page. Never mix prices from different reads.
function checkQuote(result: Quotation, inputs: MaterialQuoteSelection[]) {
  if (result.pricingSnapshot.shippingProduct !== shippingProduct.value)
    throw new Error("配送方式与报价不一致，请重新获取报价。");
  const prices = indexMaterialPrices(result, inputs);
  const version = result.pricingSnapshot.policyVersion;
  if (
    !Number.isSafeInteger(version) ||
    version !== policy.value?.version ||
    result.items.some((line) => line.pricingSnapshot.policyVersion !== version)
  ) {
    policy.value = null;
    throw new Error("计价配置已变化，请更新材料与报价后重新确认服务。");
  }
  let changed = false;
  for (const item of result.items) {
    const material = knownMaterials.value.get(item.materialId);
    if (!material) {
      // A model added after paging can still have a default from an earlier page.
      pinnedMaterials.value.push({
        ...item.materialSnapshot,
        id: item.materialId,
      });
    } else if (material.version !== item.materialSnapshot.version) {
      Object.assign(material, item.materialSnapshot);
      changed = true;
    }
    const key = materialPriceKey(item.modelId, item.materialId);
    for (const previous of [livePrices.value[key], optionPrices.value[key]]) {
      if (
        previous?.quantity === item.quantity &&
        previous.goodsAmountFen !== item.goodsAmountFen
      )
        changed = true;
    }
  }
  if (changed) throw new Error("材料或价格已变化，请重新获取打印价。");
  return prices;
}
function rejectPrices(cause: unknown) {
  stopMaterialPrices();
  priceError.value = errorText(cause);
}
async function fetchMaterialPrices(
  inputs: MaterialQuoteSelection[],
  signal: AbortSignal,
) {
  if (inputs.length < 1 || inputs.length > 100)
    throw new Error("单次最多比较100项材料报价");
  const result = await api<Quotation>(
    `customer/quotation?${query({
      modelIds: inputs.map((input) => input.modelId),
      materialIds: inputs.map((input) => input.materialId),
      quantities: inputs.map((input) => input.quantity),
      postProcessCodes: [...posts.value],
      expedited: expedited.value,
      shippingProduct: shippingProduct.value,
    })}`,
    { signal },
  );
  if (signal.aborted) return;
  return {
    prices: checkQuote(result, inputs),
    shippingAmountFen: result.shippingAmountFen,
    rushAmountFen: result.rushAmountFen,
    totalAmountFen: result.totalAmountFen,
    pricingSnapshot: result.pricingSnapshot,
  };
}
async function refreshSelectedPrices(observed = priceGeneration) {
  if (
    !alive ||
    !policy.value ||
    catalogLoading.value ||
    calculating.value ||
    step.value !== 1 ||
    !chosen.value.length ||
    chosen.value.some((model) => model.status !== "ready")
  )
    return;
  const inputs = printItems.value.map((item) => ({
    modelId: item.modelId,
    materialId: item.materialId || 0,
    quantity: item.quantity,
  }));
  if (
    inputs.some(
      (input) =>
        !input.materialId ||
        !Number.isSafeInteger(input.quantity) ||
        input.quantity < 1 ||
        input.quantity > 10000,
    )
  )
    return;
  selectedPriceController?.abort();
  const controller = new AbortController();
  selectedPriceController = controller;
  pricesLoading.value = true;
  priceError.value = "";
  try {
    const result = await fetchMaterialPrices(inputs, controller.signal);
    if (
      alive &&
      step.value === 1 &&
      observed === priceGeneration &&
      !controller.signal.aborted &&
      result
    ) {
      livePrices.value = result.prices;
      // Only the whole selection includes the right weight. Option batches are hypothetical.
      orderPreview.value = result;
    }
  } catch (cause) {
    if (alive && observed === priceGeneration && !controller.signal.aborted)
      rejectPrices(cause);
  } finally {
    if (selectedPriceController === controller) {
      pricesLoading.value = false;
      selectedPriceController = undefined;
    }
  }
}
async function refreshOptionPrices(
  modelId: number,
  selectionId: number,
  observed = priceGeneration,
) {
  const selection = selections.value[modelId]?.find(
    (item) => item.id === selectionId,
  );
  if (
    !alive ||
    !policy.value ||
    catalogLoading.value ||
    calculating.value ||
    !selection ||
    step.value !== 1 ||
    expandedMaterialItem.value !== selectionId ||
    !chosen.value.some(
      (model) => model.id === modelId && model.status === "ready",
    )
  )
    return;
  optionsPriceController?.abort();
  const controller = new AbortController();
  optionsPriceController = controller;
  priceError.value = "";
  optionLoading.value = true;
  optionPrices.value = {};
  try {
    const inputs = materials.value.map((material) => ({
      modelId,
      materialId: material.id,
      quantity: selection.quantity,
    }));
    const result = await fetchMaterialPrices(inputs, controller.signal);
    if (
      alive &&
      step.value === 1 &&
      observed === priceGeneration &&
      expandedMaterialItem.value === selectionId &&
      !controller.signal.aborted &&
      result
    )
      optionPrices.value = result.prices;
  } catch (cause) {
    if (alive && observed === priceGeneration && !controller.signal.aborted)
      rejectPrices(cause);
  } finally {
    if (optionsPriceController === controller) {
      optionsPriceController = undefined;
      optionLoading.value = false;
    }
  }
}
function materialDropdown(modelId: number, selectionId: number, open: boolean) {
  // A closing event from the previous Select must not close the new one.
  if (!open && expandedMaterialItem.value !== selectionId) return;
  expandedMaterialItem.value = open ? selectionId : undefined;
  if (open) void refreshOptionPrices(modelId, selectionId);
  else {
    optionsPriceController?.abort();
    optionLoading.value = false;
    optionPrices.value = {};
  }
}
function scheduleMaterialPrices() {
  stopMaterialPrices();
  if (!policy.value) return;
  priceError.value = "";
  if (!alive || step.value !== 1) return;
  const observed = priceGeneration;
  pricesLoading.value = true;
  priceTimer = setTimeout(() => {
    // Keep the displayed amount while the user clears and retypes a quantity.
    pricesLoading.value = false;
    void refreshSelectedPrices(observed);
    const expanded = printItems.value.find(
      (item) => item.id === expandedMaterialItem.value,
    );
    if (expanded)
      void refreshOptionPrices(expanded.modelId, expanded.id, observed);
  }, 250);
}
const deleteTarget = ref<Model | null>(null);
const deleting = ref(false);
function modelName(model: Model) {
  return (
    model.filename || names[model.id] || `模型 #${model.id}.${model.extension}`
  );
}

async function deleteModel() {
  const target = deleteTarget.value;
  if (!target || deleting.value || uploading.value) return;
  const revision = account.revision;
  const owner = customerOwner();
  deleting.value = true;
  try {
    await api(`customer/models/${target.id}?version=${target.version}`, {
      method: "DELETE",
    });
    forgetPreview(owner, target.id);
    if (!alive || revision !== account.revision) return;
    // Discard any refresh or poll that started before the archive was removed.
    ++modelRequest;
    selectModel(target.id, false);
    delete selections.value[target.id];
    delete names[target.id];
    if (latestUpload === target.id) latestUpload = undefined;
    models.value = models.value.filter((model) => model.id !== target.id);
    error.value = "";
    message.success({ content: "模型已删除", key: "model-delete" });
  } catch (e) {
    if (!alive || revision !== account.revision) return;
    message.error({ content: errorText(e), key: "model-delete" });
  } finally {
    deleteTarget.value = null;
    deleting.value = false;
  }
}

const previewModel = ref<PreviewModel | null>(null);
function openPreview(model: Model) {
  if (model.status !== "ready") return;
  previewModel.value = {
    ...model,
    name: modelName(model),
  };
}
function thumbnailCache(model: Model) {
  const owner = customerOwner();
  if (!owner || model.status !== "ready" || !model.fileId) return;
  const { id, version, fileId, extension, sizeBytes } = model;
  const key = JSON.stringify([
    owner,
    id,
    fileId,
    version,
    extension,
    sizeBytes,
  ]);
  return {
    key,
    read: () => readThumbnail(owner, id, key),
    save: (blob: Blob) => {
      if (
        alive &&
        owner === customerOwner() &&
        models.value.some(
          (m) =>
            m.id === id &&
            m.version === version &&
            m.fileId === fileId &&
            m.status === "ready",
        )
      )
        return saveThumbnail(owner, id, key, blob);
    },
  };
}
function loadPreview(
  id: number,
  signal: AbortSignal,
): Promise<ReturnType<typeof previewFile>>;
function loadPreview(
  id: number,
  signal: AbortSignal,
  localOnly?: boolean,
): Promise<ReturnType<typeof previewFile> | undefined>;
async function loadPreview(id: number, signal: AbortSignal, localOnly = false) {
  const owner = customerOwner();
  const revision = account.revision;
  function checkActive() {
    signal.throwIfAborted();
    if (!alive || revision !== account.revision || owner !== customerOwner())
      throw new DOMException("Aborted", "AbortError");
  }
  const local = await localPreview(owner, id, signal);
  if (localOnly && !local) return;
  checkActive();
  const response = await request<Response>(
    path(`customer/models/${id}/preview`),
    {
      signal,
      responseReturn: "response",
      cache: "no-store",
      headers: local ? { "If-None-Match": local.tag } : undefined,
    },
  );
  checkActive();
  if (!(response instanceof Response))
    throw new Error("暂未收到有效模型预览，请刷新后重试。");
  const format = response.headers.get("X-L3DP-Preview-Format");
  if (response.status === 304) {
    if (!local || response.headers.get("ETag") !== local.tag)
      throw new Error("暂未收到有效模型预览，请刷新后重试。");
    return previewFile(local.data, format);
  }
  const blob = await response.blob();
  const file = previewFile(await blob.arrayBuffer(), format);
  checkActive();
  rememberPreview(owner, id, blob);
  return file;
}
const chosen = computed(() =>
  selected.value
    .map((id) => models.value.find((m) => m.id === id))
    .filter((m): m is Model => !!m),
);
const printItems = computed(() =>
  chosen.value.flatMap((model) =>
    (selections.value[model.id] || []).map((item) => ({
      ...item,
      modelId: model.id,
    })),
  ),
);
// Only hold an existing number during an actual refresh, including the debounce interval.
const previewPending = computed(
  () =>
    !priceError.value &&
    (pricesLoading.value || calculating.value || catalogLoading.value),
);
const bytes = computed(() =>
  chosen.value.reduce((sum, m) => sum + m.sizeBytes, 0),
);
const materialSummary = computed(() => {
  const groups = new Map<
    number,
    { name: string; models: number; quantity: number; amountFen: number }
  >();
  for (const item of printItems.value) {
    if (!item.materialId) continue;
    let group = groups.get(item.materialId);
    if (!group) {
      group = {
        name: knownMaterials.value.get(item.materialId)?.name || "未选材料",
        models: 0,
        quantity: 0,
        amountFen: 0,
      };
      groups.set(item.materialId, group);
    }
    group.models++;
    group.quantity += item.quantity || 0;
    if (printSubtotal.value !== undefined)
      group.amountFen += selectedPrice(item.modelId, item)!.goodsAmountFen;
  }
  return groups;
});
function applyBatch(changes: Map<number, PrintSelection[]>) {
  if (
    step.value !== 1 ||
    !batchOpen.value ||
    submitting.value ||
    uncertain.value ||
    calculating.value
  )
    return;
  // Commit once so the synchronous quote watcher only invalidates the old quote once.
  const updated = { ...selections.value };
  for (const [id, lines] of changes) {
    updated[id] = lines.map((line) =>
      line.id ? line : { ...line, id: ++nextSelectionId },
    );
  }
  expandedMaterialItem.value = undefined;
  selections.value = updated;
  error.value = "";
  batchOpen.value = false;
  message.success(`已更新 ${changes.size} 个模型的材料`);
}
const address = computed(() =>
  addresses.value.find((a) => a.id === addressId.value),
);
const uploadFileLimit = 104857600;
const orderSourceLimit = 524288000;
let timer: ReturnType<typeof setTimeout> | undefined,
  alive = true,
  polls = 0;
const checkoutKey = ref<string>(key());
const addressOpen = ref(false);
const uncertain = ref(false);
let fixedSubmission: CheckoutRequest | null = null;
const restoredSubmission = ref<CheckoutRequest | null>(null);
let modelRequest = 0;
let latestUpload: number | undefined;
function showModels(rows: Model[]) {
  models.value = rows;
  const failedIds = new Set(
    models.value
      .filter((model) => model.status === "failed")
      .map((model) => model.id),
  );
  if (selected.value.some((id) => failedIds.has(id)))
    selected.value = selected.value.filter((id) => !failedIds.has(id));
  for (const m of models.value)
    if (!selections.value[m.id])
      selections.value[m.id] = [
        {
          id: ++nextSelectionId,
          materialId: materials.value[0]?.id,
          quantity: 1,
        },
      ];
}
// In addition to the first page, retain at most 100 selections and the last upload (possibly an older ID).
async function loadModels(registered?: Model) {
  const sequence = ++modelRequest;
  const result = await api<Page<Model>>("customer/models?page=1&pageSize=100");
  if (!alive || sequence !== modelRequest) return;
  const recent = result.items || [];
  const seen = new Set(recent.map((m) => m.id));
  const pinned = () =>
    models.value.filter(
      (model) =>
        !seen.has(model.id) &&
        (selected.value.includes(model.id) || latestUpload === model.id),
    );
  if (registered) {
    if (!seen.has(registered.id)) {
      seen.add(registered.id);
      showModels([registered, ...pinned(), ...recent]);
    } else showModels([...pinned(), ...recent]);
    return;
  }
  // A manual refresh also picks up staff-initiated retries of previously failed models.
  const updated = await readModelStatuses(pinned(), sequence);
  if (!alive || sequence !== modelRequest) return;
  // Selections can change while the historical status request is in flight.
  showModels([...pinned().map((m) => updated.get(m.id) || m), ...recent]);
  return result.total;
}
async function readModelStatuses(rows: Pick<Model, "id">[], sequence: number) {
  const updates = new Map<number, Model>();
  for (let offset = 0; offset < rows.length; offset += 100) {
    if (!alive || sequence !== modelRequest) break;
    const ids = rows.slice(offset, offset + 100).map((m) => m.id);
    const page = await api<Page<Model>>(
      `customer/models?${query({ page: 1, pageSize: 100, ids })}`,
    );
    for (const model of page.items || []) updates.set(model.id, model);
  }
  return updates;
}
function parsing(model: Model) {
  return model.status === "pending" || model.status === "processing";
}
async function pollModels() {
  const sequence = ++modelRequest;
  const pending = models.value.filter(parsing);
  const updated = await readModelStatuses(pending, sequence);
  if (!alive || sequence !== modelRequest) return;
  showModels(models.value.map((m) => updated.get(m.id) || m));
}
function schedulePoll() {
  clearTimeout(timer);
  if (
    !alive ||
    step.value !== 0 ||
    uploading.value ||
    polls >= 120 ||
    !models.value.some(parsing)
  )
    return;
  timer = setTimeout(async () => {
    polls++;
    try {
      await pollModels();
    } catch (e) {
      if (alive && step.value === 0) error.value = errorText(e);
    }
    schedulePoll();
  }, 3000);
}
async function reloadModels() {
  if (uploading.value) return;
  clearTimeout(timer);
  polls = 0;
  try {
    return await loadModels();
  } catch (e) {
    if (alive && step.value === 0) error.value = errorText(e);
  } finally {
    schedulePoll();
  }
}
// A duplicate upload can resolve to an existing row that the user changed while uploading.
const deselectedDuringUpload = new Set<number>();
function selectModel(id: number, checked: boolean) {
  if (uploading.value && !checked) deselectedDuringUpload.add(id);
  selected.value = checked
    ? [...selected.value, id]
    : selected.value.filter((value) => value !== id);
}
async function upload(file: File) {
  showUploadTour.value = false;
  if (deleteTarget.value) return false;
  if (uploading.value) {
    message.info("请等待当前文件上传完成");
    return false;
  }
  error.value = "";
  if (!/\.(stl|stp|step)$/i.test(file.name)) {
    error.value = "仅支持 STL、STP、STEP 文件";
    return false;
  }
  if (file.size > uploadFileLimit) {
    error.value = "单个模型文件不得超过 100MiB";
    return false;
  }
  deselectedDuringUpload.clear();
  uploading.value = true;
  clearTimeout(timer);
  uploadPercent.value = 0;
  uploadName.value = file.name;
  const controller = new AbortController();
  const owner = customerOwner();
  const revision = account.revision;
  uploadController = controller;
  try {
    const form = new FormData();
    form.append("file", file);
    const uploaded = await api<{ fileId: string }>("customer/files", {
      method: "POST",
      body: form,
      signal: controller.signal,
      onUploadProgress: (percent) => {
        if (alive && !controller.signal.aborted) uploadPercent.value = percent;
      },
    });
    if (!alive || controller.signal.aborted || revision !== account.revision)
      return false;
    uploadPercent.value = 100;
    const model = await api<Model>("customer/models", {
      method: "POST",
      body: { fileId: uploaded.fileId },
      signal: controller.signal,
    });
    if (!alive || controller.signal.aborted || revision !== account.revision)
      return false;
    if (
      model.status !== "failed" &&
      file.size === model.sizeBytes &&
      owner === customerOwner()
    )
      rememberPreview(owner, model.id, file);
    names[model.id] = file.name;
    latestUpload = model.id;
    // Apply the default once, before a customer can change the newly displayed row.
    const existing = models.value.findIndex((m) => m.id === model.id);
    if (existing < 0) showModels([model, ...models.value]);
    else models.value[existing] = model;
    if (
      model.status !== "failed" &&
      !selected.value.includes(model.id) &&
      !deselectedDuringUpload.has(model.id)
    ) {
      if (selected.value.length >= 100)
        error.value = "模型已上传；每单最多选择100个模型，请调整选择。";
      else if (bytes.value + model.sizeBytes > orderSourceLimit)
        error.value = "模型已上传；当前订单已选文件超过500MiB，请调整选择。";
      else selected.value.push(model.id);
    }
    polls = 0;
    await loadModels(model);
    if (!alive || controller.signal.aborted || revision !== account.revision)
      return false;
    const latest = models.value.find((item) => item.id === model.id) || model;
    if (latest.status === "failed")
      message.warning("模型解析失败，请查看原因后重新上传");
    else
      message.success(
        latest.status === "ready"
          ? "模型已就绪，可预览或选择打印参数"
          : "模型已上传，正在解析",
      );
  } catch (e) {
    if (alive && !controller.signal.aborted) error.value = errorText(e);
  } finally {
    if (uploadController === controller) {
      uploadController = undefined;
      uploading.value = false;
      schedulePoll();
    }
  }
  return false;
}
async function next() {
  if (
    deleteTarget.value ||
    loading.value ||
    uploading.value ||
    calculating.value ||
    submitting.value ||
    uncertain.value
  )
    return;
  error.value = "";
  if (!chosen.value.length || chosen.value.some((m) => m.status !== "ready")) {
    error.value = "请先选择至少一个解析完成的模型";
    return;
  }
  if (chosen.value.some((m) => m.sizeBytes > uploadFileLimit)) {
    error.value = "所选模型中有文件超过100MiB，请调整选择";
    return;
  }
  if (bytes.value > orderSourceLimit) {
    error.value = "每单模型文件合计不得超过 500MiB";
    return;
  }
  if (!step.value) {
    // Discard an in-flight manual refresh before entering the material step.
    ++modelRequest;
    clearTimeout(timer);
    showIndividual.value = chosen.value.length <= 5;
    step.value = 1;
    return;
  }
  const inputs = printItems.value.map((item) => ({
    modelId: item.modelId,
    materialId: item.materialId || 0,
    quantity: item.quantity,
  }));
  if (
    !inputs.length ||
    inputs.length > 100 ||
    inputs.some(
      (item) =>
        !item.materialId ||
        !Number.isSafeInteger(item.quantity) ||
        item.quantity < 1 ||
        item.quantity > 10000,
    )
  ) {
    error.value =
      "请为每个打印项选择材料和1至10000之间的整数数量，每单最多100项";
    return;
  }
  if (catalogLoading.value || !policy.value) return;
  stopMaterialPrices();
  priceError.value = "";
  calculating.value = true;
  const observed = priceGeneration,
    controller = new AbortController();
  finalQuoteController?.abort();
  finalQuoteController = controller;
  try {
    const result = await api<Quotation>(
      `customer/quotation?${query({
        modelIds: inputs.map((item) => item.modelId),
        materialIds: inputs.map((item) => item.materialId),
        quantities: inputs.map((item) => item.quantity),
        postProcessCodes: posts.value,
        expedited: expedited.value,
        shippingProduct: shippingProduct.value,
      })}`,
      { signal: controller.signal },
    );
    if (!alive || controller.signal.aborted || observed !== priceGeneration)
      return;
    checkQuote(result, inputs);
    const book = await api<{ items: Address[] }>("customer/addresses", {
      signal: controller.signal,
    });
    if (
      !alive ||
      step.value !== 1 ||
      observed !== priceGeneration ||
      controller.signal.aborted
    )
      return;
    quotation.value = result;
    addresses.value = book.items || [];
    if (!addresses.value.some((item) => item.id === addressId.value))
      addressId.value =
        addresses.value.find((a) => a.isDefault)?.id || addresses.value[0]?.id;
    step.value = 2;
  } catch (e) {
    if (!controller.signal.aborted && observed === priceGeneration) {
      rejectPrices(e);
    }
  } finally {
    if (finalQuoteController === controller) {
      finalQuoteController = undefined;
      calculating.value = false;
    }
  }
}
function backToStep(target: number) {
  if (
    !Number.isInteger(target) ||
    target < 0 ||
    target >= step.value ||
    loading.value ||
    uploading.value ||
    submitting.value ||
    uncertain.value
  )
    return;
  error.value = "";
  step.value = target;
}
// A restored POST has selections, but no model list or prices. Only reuse the buyer's inputs.
function restorePrintItems(saved: CheckoutRequest) {
  const lines: Record<number, PrintSelection[]> = {};
  const ids = new Set<number>();
  for (const item of saved.items) {
    if (!Number.isSafeInteger(item.modelId) || item.modelId <= 0) continue;
    ids.add(item.modelId);
    (lines[item.modelId] ??= []).push({
      id: ++nextSelectionId,
      materialId: item.materialId,
      quantity: item.quantity,
    });
  }
  selections.value = lines;
  selected.value = [...ids];
  posts.value = saved.items[0]?.postProcessCodes || [];
  expedited.value = saved.expedited;
  shippingProduct.value = saved.shippingProduct || "2";
  addressId.value = saved.addressId;
  remark.value = saved.remark;
}

// Do not infer deactivation from a paged catalog. Only clear the exact IDs rejected by the server.
async function refreshRejectedQuote(
  saved: CheckoutRequest | null,
  unavailable: number[],
) {
  quotation.value = null;
  policy.value = null;
  stopMaterialPrices();
  if (saved) restorePrintItems(saved);
  if (unavailable.length) {
    const removed = new Set(unavailable);
    for (const lines of Object.values(selections.value)) {
      for (const item of lines) {
        if (item.materialId && removed.has(item.materialId))
          item.materialId = undefined;
      }
    }
    materials.value = materials.value.filter((item) => !removed.has(item.id));
    pinnedMaterials.value = pinnedMaterials.value.filter(
      (item) => !removed.has(item.id),
    );
    showIndividual.value = true;
  }
  submitting.value = false;
  if (saved) {
    await initializeQuote();
    if (
      !alive ||
      !selected.value.length ||
      chosen.value.length !== selected.value.length ||
      chosen.value.some((model) => model.status !== "ready")
    )
      return;
    step.value = 1;
    return;
  }
  step.value = 1;
  await loadMaterialPage(materialPage.value);
}
async function place() {
  if (!alive || submitting.value || pendingReferences.value) return;
  const revision = account.revision;
  if (!fixedSubmission) {
    if (!guideRead.value || !quotation.value || !address.value) return;
    const a = address.value;
    const issue = shippingAddressIssue(
      a.receiverName,
      a.receiverPhone,
      a.province,
      a.city,
      a.address,
    );
    if (issue) {
      error.value = `请修改收货地址。\n${issue}`;
      message.error({ content: error.value, key: "l3dp-checkout-error" });
      return;
    }
    fixedSubmission = {
      quoteDigest: quotation.value.quoteDigest,
      items: quotation.value.items.map((item) => ({
        modelId: item.modelId,
        materialId: item.materialId,
        quantity: item.quantity,
        unitAmountFen: item.unitAmountFen,
        goodsAmountFen: item.goodsAmountFen,
        postProcessCodes: item.pricingSnapshot.postProcesses.map((p) => p.code),
      })),
      addressId: address.value.id,
      addressDigest: address.value.digest,
      goodsAmountFen: quotation.value.goodsAmountFen,
      shippingAmountFen: quotation.value.shippingAmountFen,
      rushAmountFen: quotation.value.rushAmountFen,
      totalAmountFen: quotation.value.totalAmountFen,
      expedited: expedited.value,
      shippingProduct: quotation.value.pricingSnapshot.shippingProduct,
      ...(painting.value
        ? {
            painting: true,
            paintingFileIds: references.value.map((file) => file.response!),
          }
        : {}),
      remark: remark.value,
      idempotencyKey: checkoutKey.value,
    };
  }
  submitting.value = true;
  error.value = "";
  try {
    // Save before sending, including when the user leaves during the first request.
    if (uncertain.value) {
      if (resumeCheckout()?.idempotencyKey !== fixedSubmission.idempotencyKey)
        throw new ShopBindingError("下单账号已变化，请重新打开打印页。");
    } else rememberCheckout(fixedSubmission);
    const order = await api<Order>("customer/orders", {
      method: "POST",
      body: fixedSubmission,
    });
    if (!Number.isSafeInteger(order?.id) || order.id <= 0)
      throw new Error("响应未完整收到，请重试本次操作，或查询订单确认结果。");
    if (!alive || revision !== account.revision) return;
    forgetCheckout(fixedSubmission.idempotencyKey);
    fixedSubmission = null;
    uncertain.value = false;
    message.success(
      order.status === "pending_painting"
        ? "订单已创建，请添加专属客服微信"
        : "订单已创建，请继续支付",
    );
    go(`orders/${order.id}`);
  } catch (e) {
    if (!alive || revision !== account.revision) return;
    let reason = errorText(e);
    // A database or integration error may be from the read after commit, even on HTTP 200.
    const failure = e as Partial<RequestError> | undefined;
    const status = failure?.status ?? 0;
    const code = status > 0 && status < 500 ? failure?.errorCode || "" : "";
    const reprice = [
      "L3DP_CONFLICT",
      "L3DP_INVALID",
      "L3DP_NOT_FOUND",
      "L3DP_ZERO_QUOTE",
      "L3DP_MODEL_TOO_SMALL",
    ].includes(code);
    const rejected =
      reprice ||
      [
        "L3DP_ADDRESS_CHANGED",
        "L3DP_MODEL_SOURCE_MISSING",
        "L3DP_REGISTRATION_REQUIRED",
      ].includes(code);
    // A local block sent nothing. An earlier ambiguous submission stays frozen.
    if (rejected || (e instanceof ShopBindingError && !uncertain.value)) {
      const saved = restoredSubmission.value;
      fixedSubmission = null;
      uncertain.value = false;
      restoredSubmission.value = null;
      forgetCheckout(checkoutKey.value);
      if (reprice) {
        const ids =
          code === "L3DP_NOT_FOUND" &&
          failure?.messageParams?.unavailableMaterialIds;
        const removed = Array.isArray(ids)
          ? ids.filter(Number.isSafeInteger)
          : [];
        if (removed.length)
          reason = "部分材料已停用，请为保留的打印项重新选择材料。";
        else if (code === "L3DP_CONFLICT")
          reason = "报价或打印规格已变化，请重新确认材料与服务并获取报价。";
        else if (code === "L3DP_INVALID" || code === "L3DP_NOT_FOUND")
          reason += " 请重新检查材料与服务。";
        await refreshRejectedQuote(saved, removed);
      } else if (saved) {
        checkoutKey.value = key();
        submitting.value = false;
        await initializeQuote();
      } else if (code === "L3DP_ADDRESS_CHANGED") {
        addresses.value = [];
        addressId.value = undefined;
        addressOpen.value = true;
      } else if (code === "L3DP_MODEL_SOURCE_MISSING") {
        quotation.value = null;
        step.value = 0;
      }
    } else uncertain.value = true;
    if (!alive || revision !== account.revision) return;
    error.value = reason;
    message.error({ content: error.value, key: "l3dp-checkout-error" });
  } finally {
    submitting.value = false;
  }
}
watch(
  [
    () => selected.value.map((id) => selections.value[id]),
    posts,
    expedited,
    shippingProduct,
  ],
  () => {
    if (submitting.value || uncertain.value || fixedSubmission) return;
    quotation.value = null;
    checkoutKey.value = key();
    scheduleMaterialPrices();
  },
  { deep: true, flush: "sync" },
);
watch(
  step,
  () => {
    batchOpen.value = false;
    expandedMaterialItem.value = undefined;
    if (step.value === 0) schedulePoll();
    scheduleMaterialPrices();
  },
  { flush: "sync" },
);
watch(
  () => account.revision,
  () => {
    deleteTarget.value = null;
    stopMaterialPrices();
    expandedMaterialItem.value = undefined;
  },
  { flush: "sync" },
);
onDeactivated(stopMaterialPrices);
watch(step, () => quoteRoot.value?.scrollIntoView({ block: "start" }), {
  flush: "post",
});
async function initializeQuote() {
  loading.value = true;
  try {
    await loadMaterialPage(1);
    const total = await reloadModels();
    // On a rejected retry, selected historical models may not be among the latest 100.
    const missing = selected.value.filter(
      (id) => !models.value.some((model) => model.id === id),
    );
    if (missing.length && alive) {
      const sequence = ++modelRequest;
      const older = await readModelStatuses(
        missing.map((id) => ({ id })),
        sequence,
      );
      if (alive && sequence === modelRequest)
        showModels([...older.values(), ...models.value]);
    }
    return total;
  } catch (e) {
    error.value = errorText(e);
  } finally {
    loading.value = false;
  }
}
onMounted(async () => {
  const saved = resumeCheckout();
  if (saved) {
    fixedSubmission = saved;
    restoredSubmission.value = saved;
    painting.value = !!saved.painting;
    references.value = (saved.paintingFileIds || []).map((id, i) => ({
      uid: id,
      name: `已上传效果图 ${i + 1}`,
      status: "done",
      response: id,
    }));
    checkoutKey.value = saved.idempotencyKey;
    uncertain.value = true;
    loading.value = false;
    return;
  }
  const total = await initializeQuote();
  // Only the initial, successful empty list can start onboarding, never a retry or a deletion.
  showUploadTour.value =
    alive &&
    total === 0 &&
    !models.value.length &&
    !error.value &&
    !priceError.value &&
    !location.hash.startsWith("#/print-guide");
});
onUnmounted(() => {
  alive = false;
  referenceController.abort();
  for (const file of references.value) {
    if (file.thumbUrl) URL.revokeObjectURL(file.thumbUrl);
  }
  uploadController?.abort();
  catalogController?.abort();
  clearTimeout(timer);
  stopMaterialPrices();
});
</script>
<template>
  <div
    ref="quoteRoot"
    data-testid="l3dp-h5-page-quote"
    class="quote-page client-quote"
  >
    <Card v-if="restoredSubmission" title="确认上次提交结果">
      <Flex vertical gap="middle">
        <Alert
          type="warning"
          show-icon
          message="上次提交结果待确认。重试会沿用原订单信息，若已创建将直接打开原订单。"
        />
        <Typography.Text
          >共 {{ restoredSubmission.items.length }} 个打印项 ·
          {{ shippingLabel(restoredSubmission.shippingProduct) }} ·
          {{ restoredSubmission.painting ? "不含上色费" : "应付" }}
          {{ money(restoredSubmission.totalAmountFen) }}</Typography.Text
        >
        <Alert
          v-if="error"
          :message="error"
          type="error"
          show-icon
          data-testid="l3dp-h5-checkout-error"
        />
        <Button
          type="primary"
          block
          :loading="submitting"
          data-testid="l3dp-h5-order-submit"
          @click="place"
        >
          按原提交重试
        </Button>
        <Button block @click="go('orders')">查看我的订单</Button>
      </Flex>
    </Card>
    <Steps
      v-if="!restoredSubmission"
      :current="step"
      :items="[
        {
          title: '上传模型',
          disabled: loading || uploading || submitting || uncertain,
        },
        {
          title: '材料与服务',
          disabled: step < 1 || loading || submitting || uncertain,
        },
        { title: '确认下单', disabled: step < 2 || submitting || uncertain },
      ]"
      size="small"
      :responsive="false"
      label-placement="vertical"
      @change="backToStep"
      class="quote-steps"
    /><span
      v-if="!restoredSubmission"
      class="sr-only"
      data-testid="l3dp-h5-quote-step"
      >{{ step + 1 }}</span
    >
    <Flex v-if="!restoredSubmission" vertical gap="middle">
      <Alert
        v-if="error"
        :message="error"
        type="error"
        show-icon
        data-testid="l3dp-h5-checkout-error"
      />
      <Alert
        v-if="uncertain"
        type="warning"
        message="订单提交结果待确认，请重试本次提交，或到订单页查看。确认前收货信息及费用保持本次提交内容。"
        show-icon
      />
      <Spin :spinning="loading">
        <template v-if="step === 0">
          <Upload.Dragger
            accept=".stl,.stp,.step"
            :multiple="false"
            :show-upload-list="false"
            :disabled="uploading"
            :before-upload="upload"
            class="quote-upload"
            data-testid="l3dp-h5-model-input"
            ><Flex vertical align="center" gap="small" class="upload-copy">
              <p class="ant-upload-drag-icon"><CloudUploadOutlined /></p>
              <p class="ant-upload-text">
                {{
                  uploading
                    ? "模型上传中，请稍候"
                    : "请将文件拖拽到此上传，或点击上传"
                }}
              </p>
              <Flex align="center" wrap="wrap" justify="center">
                <Tag color="blue">STL</Tag><Tag color="cyan">STP</Tag
                ><Tag color="geekblue">STEP</Tag>
              </Flex>
              <Typography.Text type="secondary" class="small">
                单个文件最大100MiB，每单文件总计500MiB
              </Typography.Text>
              <span class="small upload-safety"
                ><SafetyCertificateOutlined />
                所有上传文件均会安全保管与保密处理</span
              >
            </Flex>
          </Upload.Dragger>
          <nav class="card-section upload-guides" aria-label="打印帮助">
            <Button
              type="primary"
              shape="round"
              size="middle"
              href="#/print-guide?section=upload"
              data-testid="l3dp-h5-upload-instructions"
              >操作说明</Button
            >
            <Button
              shape="round"
              size="middle"
              href="#/print-guide"
              data-testid="l3dp-h5-upload-print-guide"
              >打印须知</Button
            >
            <Button
              shape="round"
              size="middle"
              href="#/print-guide?section=design"
              >模型设计</Button
            >
            <Button
              shape="round"
              size="middle"
              href="#/print-guide?section=service"
              >售后说明</Button
            >
          </nav>
          <Alert
            type="info"
            show-icon
            class="card-section"
            message="优先选 STL，一个文件一个模型"
          >
            <template #description
              >建议壁厚 ≥1.2 mm，薄处 ≥0.8 mm。STP、STEP
              转换后请核对尺寸。</template
            >
          </Alert>
          <div
            v-if="uploading"
            class="card-section"
            role="status"
            aria-live="polite"
            data-testid="l3dp-h5-upload-progress"
          >
            <Flex vertical gap="small">
              <Typography.Text
                :ellipsis="true"
                :content="
                  uploadPercent < 100
                    ? `正在上传：${uploadName}`
                    : '文件已上传，正在登记模型'
                "
              />
              <Progress :percent="uploadPercent" status="active" />
              <Typography.Text type="secondary">
                文件上传后自动解析，解析完成后可选择材料
              </Typography.Text>
            </Flex>
          </div>
          <Card size="small" class="card-section quote-models">
            <template #title><CodeSandboxOutlined /> 我的模型</template>
            <template #extra>
              <Button
                type="link"
                size="small"
                :disabled="uploading"
                data-testid="l3dp-h5-refresh-models"
                @click="reloadModels"
                ><template #icon><ReloadOutlined /></template>刷新状态</Button
              >
            </template>
            <p v-if="models.length" class="muted small quote-note">
              选择本次要打印的模型，解析完成后继续
            </p>
            <Empty
              v-if="!models.length"
              description="还没有模型，上传第一份图纸吧"
            />
            <div
              v-for="m in models"
              :key="`${account.revision}:${m.id}`"
              class="model-row"
              :class="{ 'model-selected': selected.includes(m.id) }"
              :data-testid="`l3dp-h5-model-${m.id}`"
            >
              <Checkbox
                :checked="selected.includes(m.id)"
                :disabled="
                  m.status === 'failed' ||
                  submitting ||
                  (selected.length >= 100 && !selected.includes(m.id))
                "
                @change="(e) => selectModel(m.id, e.target.checked)"
              />
              <ModelThumbnail
                :model="m"
                :load="loadPreview"
                :cache="thumbnailCache(m)"
                :enabled="!previewModel"
                @preview="openPreview(m)"
              />
              <div class="model-info">
                <Flex vertical gap="small">
                  <Typography.Text strong>{{ modelName(m) }}</Typography.Text>
                  <Flex align="center" wrap="wrap">
                    <Tag
                      :color="
                        m.status === 'ready'
                          ? 'success'
                          : m.status === 'failed'
                            ? 'error'
                            : 'processing'
                      "
                      :data-testid="`l3dp-h5-model-status-${m.id}`"
                      >{{ label("model_status", m.status) }}</Tag
                    >
                    <Button
                      size="small"
                      type="primary"
                      ghost
                      v-if="m.status === 'ready'"
                      :data-testid="`l3dp-h5-preview-${m.id}`"
                      @click="openPreview(m)"
                      >预览</Button
                    >
                    <Button
                      size="small"
                      type="link"
                      danger
                      :disabled="
                        uploading || deleting || m.status === 'processing'
                      "
                      :data-testid="`l3dp-h5-model-delete-${m.id}`"
                      @click="deleteTarget = m"
                      >删除</Button
                    >
                  </Flex>
                </Flex>
                <p>
                  {{ m.extension.toUpperCase() }} ·
                  {{ (m.sizeBytes / 1024 / 1024).toFixed(2) }} MiB<span
                    v-if="m.status === 'ready'"
                  >
                    ·
                    {{
                      m.metrics.dimensionsMm
                        .map((n) => Number(n).toFixed(1))
                        .join(" × ")
                    }}
                    mm · {{ m.metrics.estimated ? "约 " : ""
                    }}{{ Number(m.metrics.volumeCm3).toFixed(2) }} cm³</span
                  >
                </p>
                <Typography.Text
                  v-if="m.status === 'ready' && m.metrics.estimated"
                  type="warning"
                  class="small"
                  >模型检测有部分缺陷，目前按估算体积计价，付款后会人工审图</Typography.Text
                >
                <span v-if="m.error" class="error-text">{{ m.error }}</span
                ><span
                  v-if="m.status === 'ready' && m.metrics.unitAssumed"
                  class="muted small"
                  >源文件无单位，按毫米解释，请核对尺寸</span
                >
              </div>
            </div>
            <p v-if="models.length" class="muted small quote-note">
              显示最近 100 个模型及刚上传、已选中的模型。所选原件合计
              {{ (bytes / 1024 / 1024).toFixed(2) }} / 500
              MiB，打印数量不重复计算文件大小。
            </p>
          </Card>
        </template>
        <template v-else-if="step === 1">
          <Flex
            v-if="materialTotal > 100 || materialPage > 1"
            wrap="wrap"
            align="center"
            justify="space-between"
            gap="small"
            class="card-section"
          >
            <Typography.Text
              >可选材料（{{ materialTotal }} 种）</Typography.Text
            >
            <Pagination
              simple
              :total="materialTotal"
              :page-size="100"
              :current="materialPage"
              :disabled="catalogLoading || calculating"
              data-testid="l3dp-h5-material-pages"
              @change="(page: number) => loadMaterialPage(page)"
            />
          </Flex>
          <Flex
            v-if="chosen.length > 1"
            vertical
            gap="small"
            class="card-section"
          >
            <Flex
              align="center"
              justify="space-between"
              gap="small"
              wrap="wrap"
            >
              <Typography.Text strong
                >{{ chosen.length }} 个模型 ·
                {{ printItems.length }} 个打印项</Typography.Text
              >
              <Button
                type="primary"
                ghost
                :disabled="calculating || catalogLoading || !materials.length"
                data-testid="l3dp-h5-batch-open"
                @click="batchOpen = true"
                ><template #icon><AppstoreOutlined /></template>批量选材</Button
              >
            </Flex>
            <Flex
              v-for="[id, group] in materialSummary"
              :key="id"
              align="center"
              justify="space-between"
              gap="small"
              wrap="wrap"
            >
              <Typography.Text class="quote-heading">
                {{ group.name }}
                <Typography.Text type="secondary" class="small">
                  · {{ group.models }} 个模型 · {{ group.quantity }} 件
                </Typography.Text>
              </Typography.Text>
              <Typography.Text strong class="print-price">
                <QuoteNumber
                  :value="
                    printSubtotal === undefined ? undefined : group.amountFen
                  "
                  :pending="previewPending"
                />
              </Typography.Text>
            </Flex>
            <Button
              block
              type="text"
              data-testid="l3dp-h5-individual-toggle"
              @click="showIndividual = !showIndividual"
            >
              <template #icon
                ><UpOutlined v-if="showIndividual" /><DownOutlined v-else
              /></template>
              {{ showIndividual ? "收起逐项设置" : "逐项设置材料与数量" }}
            </Button>
          </Flex>
          <BatchMaterialDrawer
            v-if="batchOpen"
            :models="chosen"
            :materials="materials"
            :known-materials="knownMaterials"
            :page="materialPage"
            :total="materialTotal"
            :loading="catalogLoading"
            :selections="selections"
            :names="names"
            @close="batchOpen = false"
            @apply="applyBatch"
            @page="loadMaterialPage"
          />
          <Alert
            v-if="priceError"
            class="card-section"
            :message="priceError"
            type="warning"
            data-testid="l3dp-h5-price-error"
            show-icon
            ><template #action
              ><Button
                size="small"
                :loading="catalogLoading"
                @click="loadMaterialPage(materialPage)"
                >更新材料与报价</Button
              ></template
            ></Alert
          >
          <Card
            v-for="m in showIndividual || chosen.length === 1 ? chosen : []"
            :key="m.id"
            size="small"
            class="card-section"
          >
            <template #title>
              <span class="quote-heading">
                <FileOutlined />
                {{
                  m.filename || names[m.id] || `模型 #${m.id}.${m.extension}`
                }}
              </span>
            </template>
            <Flex vertical gap="middle">
              <Flex
                v-for="(selection, index) in selections[m.id]"
                :key="selection.id"
                vertical
                gap="small"
                :data-testid="`l3dp-h5-print-item-${selection.id}`"
              >
                <Flex justify="space-between" align="center">
                  <Tag color="blue"
                    ><ExperimentOutlined /> 打印项 {{ index + 1 }}</Tag
                  >
                  <Button
                    v-if="selections[m.id]!.length > 1"
                    type="text"
                    danger
                    :data-testid="`l3dp-h5-remove-material-${selection.id}`"
                    @click="removeMaterial(m.id, selection.id)"
                    >移除</Button
                  >
                </Flex>
                <Form layout="vertical">
                  <Row :gutter="12">
                    <Col :span="16">
                      <Form.Item label="打印材料">
                        <Select
                          v-model:value="selection.materialId"
                          placeholder="请选择打印材料"
                          :disabled="catalogLoading"
                          :options="materialOptions(m.id, selection)"
                          option-label-prop="material"
                          :virtual="false"
                          :loading="
                            expandedMaterialItem === selection.id &&
                            optionLoading
                          "
                          @dropdown-visible-change="
                            (open: boolean) =>
                              materialDropdown(m.id, selection.id, open)
                          "
                          :data-testid="
                            index === 0
                              ? `l3dp-h5-material-${m.id}`
                              : `l3dp-h5-material-item-${selection.id}`
                          "
                        >
                          <template
                            #option="{
                              label: optionLabel,
                              material,
                              amountFen,
                            }"
                          >
                            <span v-if="!material">{{ optionLabel }}</span>
                            <Flex v-else vertical class="quote-heading">
                              <span>{{ material }}</span>
                              <Typography.Text strong class="print-price">
                                <QuoteNumber
                                  :value="amountFen"
                                  :pending="previewPending || optionLoading"
                                />
                              </Typography.Text>
                            </Flex>
                          </template>
                        </Select>
                      </Form.Item>
                    </Col>
                    <Col :span="8">
                      <Form.Item label="打印数量">
                        <InputNumber
                          v-model:value="selection.quantity"
                          :min="1"
                          :max="10000"
                          :precision="0"
                          class="full-width"
                          :data-testid="
                            index === 0
                              ? `l3dp-h5-quantity-${m.id}`
                              : `l3dp-h5-quantity-item-${selection.id}`
                          "
                        />
                      </Form.Item>
                    </Col>
                  </Row>
                </Form>
                <Flex
                  justify="space-between"
                  align="center"
                  gap="small"
                  wrap="wrap"
                >
                  <Typography.Text type="secondary">
                    {{ selection.quantity }}件基础打印费
                  </Typography.Text>
                  <Typography.Text
                    strong
                    class="print-price"
                    :data-testid="
                      index === 0
                        ? `l3dp-h5-material-price-${m.id}`
                        : `l3dp-h5-material-price-item-${selection.id}`
                    "
                  >
                    <QuoteNumber
                      :value="selectedPrice(m.id, selection)?.goodsAmountFen"
                      :pending="previewPending"
                    />
                  </Typography.Text>
                </Flex>
              </Flex>
              <Button
                type="dashed"
                block
                :disabled="
                  catalogLoading ||
                  !availableMaterials(m.id).length ||
                  printItems.length >= 100
                "
                :data-testid="`l3dp-h5-add-material-${m.id}`"
                @click="addMaterial(m.id)"
                ><template #icon><PlusOutlined /></template
                >添加另一种材料</Button
              >
            </Flex>
          </Card>
          <Card v-if="policy" size="small" class="card-section">
            <template #title><ControlOutlined /> 服务选项</template>
            <Flex vertical gap="middle">
              <Flex align="center" justify="space-between" gap="small">
                <Typography.Text>基础打印费（含开机费）</Typography.Text>
                <strong data-testid="l3dp-h5-preview-base">
                  <QuoteNumber
                    :value="orderPreview?.pricingSnapshot.basePrintingFen"
                    :pending="previewPending"
                  />
                </strong>
              </Flex>
              <Flex
                v-for="p in policy.postProcesses"
                :key="p.code"
                align="center"
                justify="space-between"
                gap="small"
                wrap="wrap"
              >
                <Checkbox
                  :checked="posts.includes(p.code)"
                  :data-testid="`l3dp-h5-post-process-${p.code}`"
                  @change="
                    (e) => {
                      posts = e.target.checked
                        ? [...posts, p.code]
                        : posts.filter((code) => code !== p.code);
                    }
                  "
                  >{{ p.name }}</Checkbox
                >
                <strong
                  v-if="posts.includes(p.code)"
                  :data-testid="`l3dp-h5-preview-post-${p.code}`"
                >
                  <QuoteNumber
                    :value="postAmounts.get(p.code)"
                    :pending="previewPending"
                  />
                </strong>
              </Flex>
              <Flex
                align="center"
                justify="space-between"
                gap="small"
                wrap="wrap"
              >
                <Checkbox
                  v-model:checked="expedited"
                  data-testid="l3dp-h5-expedited"
                  >加急制作</Checkbox
                >
                <strong v-if="expedited" data-testid="l3dp-h5-preview-rush">
                  <QuoteNumber
                    :value="orderPreview?.rushAmountFen"
                    :pending="previewPending"
                  />
                </strong>
              </Flex>
              <Typography.Text type="secondary">
                <span
                  v-if="policy.minimumMaterialFen > 0"
                  data-testid="l3dp-h5-minimum-material"
                  >每件材料费最低 {{ money(policy.minimumMaterialFen) }}，</span
                >开机费 {{ money(policy.startFeePerPieceFen) }} /
                件。各项服务按整单基础打印费计算，分别向上取整至 0.5 元。
              </Typography.Text>
            </Flex>
          </Card>
          <Card size="small" class="card-section" title="配送方式">
            <template #extra>
              <Typography.Text strong data-testid="l3dp-h5-shipping-price">
                运费
                <QuoteNumber
                  :value="orderPreview?.shippingAmountFen"
                  :pending="previewPending"
                />
              </Typography.Text>
            </template>
            <Flex vertical gap="small">
              <Radio.Group
                v-model:value="shippingProduct"
                option-type="button"
                button-style="solid"
                :disabled="calculating || submitting || uncertain"
                data-testid="l3dp-h5-shipping-product"
                :options="
                  ['2', '1'].map((value) => ({
                    value,
                    label: shippingLabel(value),
                  }))
                "
              />
              <Typography.Text
                type="secondary"
                data-testid="l3dp-h5-shipping-weight"
              >
                预计寄件
                <QuoteNumber
                  grams
                  :value="orderPreview?.pricingSnapshot.shippingWeightG"
                  :pending="previewPending"
                />
                g（含包装 {{ policy?.packagingWeightG ?? "—" }} g）
              </Typography.Text>
              <Typography.Text type="secondary">
                从顺丰揽收起计时，送达时间以顺丰为准。
              </Typography.Text>
            </Flex>
          </Card>
        </template>
        <template v-else-if="quotation">
          <div class="checkout-grid">
            <Card size="small" class="card-section">
              <template #title><CodeSandboxOutlined /> 打印清单</template>
              <template #extra>基础打印费</template>
              <div
                v-for="item in quotation.items"
                :key="materialPriceKey(item.modelId, item.materialId)"
                class="summary-line"
              >
                <div>
                  <strong
                    >{{
                      models.find((m) => m.id === item.modelId)?.filename ||
                      names[item.modelId] ||
                      `模型 #${item.modelId}`
                    }}
                    × {{ item.quantity }}</strong
                  >
                  <p>
                    {{ item.materialSnapshot.name }}
                    {{ item.materialSnapshot.color }}
                    {{ item.materialSnapshot.processCode }}
                    · {{ Number(item.estimatedWeightG).toFixed(2) }} g / 件
                  </p>
                  <Tag v-if="item.printSpec?.metrics?.estimated" color="warning"
                    >按估算体积计价</Tag
                  >
                  <p v-if="item.pricingSnapshot.postProcesses.length">
                    后处理：{{
                      item.pricingSnapshot.postProcesses
                        .map((p) => p.name)
                        .join("、")
                    }}
                  </p>
                </div>
                <strong>{{ money(item.goodsAmountFen) }}</strong>
              </div>
            </Card>
            <Card size="small" class="card-section">
              <template #title><EnvironmentOutlined /> 收货地址</template>
              <template #extra>
                <Button
                  type="link"
                  data-testid="l3dp-h5-nav-address"
                  :disabled="uncertain || submitting"
                  @click="addressOpen = true"
                  >管理地址</Button
                >
              </template>
              <Radio.Group
                v-if="addresses.length"
                v-model:value="addressId"
                class="address-options"
                :disabled="uncertain || submitting"
                data-testid="l3dp-h5-address-select"
                ><Radio v-for="a in addresses" :key="a.id" :value="a.id"
                  ><strong
                    >{{ a.receiverName }}
                    <span>{{ a.receiverPhone }}</span></strong
                  >
                  <p>
                    {{ a.province }} {{ a.city }} {{ a.district }}
                    {{ a.address }}
                  </p></Radio
                ></Radio.Group
              ><Empty v-else description="请先添加一个收货地址"
                ><Button
                  type="primary"
                  :disabled="uncertain || submitting"
                  @click="addressOpen = true"
                  ><template #icon><PlusOutlined /></template>添加地址</Button
                ></Empty
              >
              <p class="muted small quote-note">
                {{ shippingLabel(quotation.pricingSnapshot.shippingProduct) }} ·
                {{ money(quotation.shippingAmountFen) }} · 预计寄件
                {{ quotation.pricingSnapshot.shippingWeightG }} g（含包装）
              </p>
              <label class="field-label">订单备注（选填）</label
              ><Input.TextArea
                v-model:value="remark"
                :maxlength="1000"
                :rows="2"
                placeholder="可填写包装、装配等需求"
                :disabled="uncertain || submitting"
              />
            </Card>
            <Card
              size="small"
              class="card-section"
              data-testid="l3dp-h5-painting"
            >
              <Flex vertical gap="small">
                <Flex
                  justify="space-between"
                  align="center"
                  wrap="wrap"
                  gap="small"
                >
                  <Checkbox
                    v-model:checked="painting"
                    :disabled="uncertain || submitting"
                    data-testid="l3dp-h5-painting-toggle"
                    >需要上色</Checkbox
                  >
                  <Tag color="blue">单独报价</Tag>
                </Flex>
                <template v-if="painting">
                  <Alert
                    type="info"
                    show-icon
                    message="下单后请添加专属客服微信"
                    description="确认需求后通常 30 分钟内报价，刷新订单即可一起支付。手工上色通常需额外 5–7 天。"
                  />
                  <Typography.Text type="secondary"
                    >效果图（选填）· 最多3张 JPG 或
                    PNG，每张不超过5MB</Typography.Text
                  >
                  <Upload
                    accept=".png,.jpg,.jpeg"
                    multiple
                    list-type="picture"
                    :file-list="references"
                    :disabled="uncertain || submitting"
                    :before-upload="uploadReference"
                    :show-upload-list="{
                      showPreviewIcon: false,
                      showRemoveIcon: !uncertain && !submitting,
                    }"
                    @remove="removeReference"
                    data-testid="l3dp-h5-painting-upload"
                  >
                    <Button
                      v-if="references.length < paintingImageLimit"
                      :disabled="uncertain || submitting"
                      ><template #icon><PlusOutlined /></template>上传效果图（{{
                        references.length
                      }}/3）</Button
                    >
                  </Upload>
                  <Typography.Text
                    v-if="references.some((file) => file.status === 'error')"
                    type="danger"
                    >请移除上传失败的效果图后再下单。</Typography.Text
                  >
                </template>
              </Flex>
            </Card>
            <Card size="small" class="card-section checkout-summary">
              <Collapse
                :default-active-key="[]"
                :bordered="false"
                data-testid="l3dp-h5-quote-fees"
              >
                <CollapsePanel key="fees" header="费用明细">
                  <template
                    v-if="
                      quotation.pricingSnapshot.materialGoodsAmountFen !==
                      undefined
                    "
                  >
                    <div class="fee-row">
                      <span>材料费</span
                      ><strong>{{
                        money(quotation.pricingSnapshot.materialGoodsAmountFen)
                      }}</strong>
                    </div>
                    <div class="fee-row">
                      <span>开机费</span
                      ><strong>{{
                        money(quotation.pricingSnapshot.startFeeFen)
                      }}</strong>
                    </div>
                  </template>
                  <div class="fee-row">
                    <span>基础打印费</span>
                    <strong data-testid="l3dp-h5-quote-base">{{
                      money(quotation.pricingSnapshot.basePrintingFen)
                    }}</strong>
                  </div>
                  <div
                    v-for="p in quotation.pricingSnapshot.postProcesses"
                    :key="p.code"
                    class="fee-row"
                  >
                    <span>{{ p.name }}</span>
                    <strong :data-testid="`l3dp-h5-quote-post-${p.code}`">{{
                      money(p.amountFen)
                    }}</strong>
                  </div>
                  <div class="fee-row">
                    <span>商品金额（含开机及后处理）</span
                    ><strong data-testid="l3dp-h5-quote-goods">{{
                      money(quotation.goodsAmountFen)
                    }}</strong>
                  </div>
                  <div class="fee-row">
                    <span
                      >{{
                        shippingLabel(
                          quotation.pricingSnapshot.shippingProduct,
                        )
                      }}运费</span
                    ><strong data-testid="l3dp-h5-quote-shipping">{{
                      money(quotation.shippingAmountFen)
                    }}</strong>
                  </div>
                  <div class="fee-row">
                    <span>制作加急费</span
                    ><strong data-testid="l3dp-h5-quote-rush">{{
                      money(quotation.rushAmountFen)
                    }}</strong>
                  </div>
                </CollapsePanel>
              </Collapse>
              <div class="fee-total">
                <span>{{ painting ? "小计（不含上色费）" : "应付合计" }}</span
                ><strong data-testid="l3dp-h5-quote-total">{{
                  money(quotation.totalAmountFen)
                }}</strong>
              </div>
              <Alert
                message="先付款，后人工审图"
                description="审图结果提交前可申请全额退款，审图未通过全额退。通过后不能取消或退款。运输受损可在顺丰签收后 72 小时内申请免费补印。"
                type="info"
                show-icon
              />
            </Card>
          </div>
        </template>
        <Card size="small" class="quote-actions">
          <Flex vertical gap="small">
            <Flex align="center" justify="space-between" gap="small">
              <Flex vertical gap="small">
                <template v-if="step === 0">
                  <Typography.Text strong
                    >已选 {{ chosen.length }} 个模型</Typography.Text
                  >
                  <Typography.Text type="secondary"
                    >解析完成后选择材料与服务</Typography.Text
                  >
                </template>
                <template v-else-if="step === 1">
                  <Typography.Text strong data-testid="l3dp-h5-print-subtotal"
                    >预计合计
                    <QuoteNumber
                      :value="orderPreview?.totalAmountFen"
                      :pending="previewPending"
                    />
                  </Typography.Text>
                  <Typography.Text type="secondary">
                    {{ previewPending ? "报价更新中…" : "含已选服务及运费" }}
                  </Typography.Text>
                </template>
                <template v-else-if="quotation">
                  <Statistic
                    :title="painting ? '小计（不含上色费）' : '应付合计'"
                    :value-style="{ color: 'var(--blue)' }"
                    :value="quotation.totalAmountFen / 100"
                    :precision="2"
                    prefix="¥"
                  />
                </template>
              </Flex>
              <Button
                v-if="step === 1"
                size="small"
                data-testid="l3dp-h5-quote-back"
                @click="backToStep(0)"
              >
                <template #icon><ArrowLeftOutlined /></template>返回上传
              </Button>
              <Button
                v-else-if="step === 2"
                size="small"
                :disabled="uncertain || submitting"
                data-testid="l3dp-h5-quote-back"
                @click="backToStep(1)"
                >返回修改</Button
              >
            </Flex>
            <Flex
              v-if="step === 2 && quotation"
              align="center"
              gap="small"
              wrap="wrap"
            >
              <Checkbox
                v-model:checked="guideRead"
                :disabled="submitting || uncertain"
                data-testid="l3dp-h5-guide-read"
                >已阅读打印须知</Checkbox
              >
              <Typography.Link
                href="#/print-guide"
                data-testid="l3dp-h5-checkout-print-guide"
                >查看须知</Typography.Link
              >
            </Flex>
            <Button
              v-if="step === 0"
              type="primary"
              block
              :disabled="!chosen.length || uploading"
              data-testid="l3dp-h5-quote-next"
              @click="next"
              >选择材料<ArrowRightOutlined
            /></Button>
            <Button
              v-else-if="step === 1"
              type="primary"
              block
              :loading="calculating"
              :disabled="catalogLoading || !policy"
              data-testid="l3dp-h5-quote-next"
              @click="next"
              >获取报价<ArrowRightOutlined
            /></Button>
            <Button
              v-else-if="quotation"
              type="primary"
              size="large"
              block
              :disabled="!guideRead || !address || pendingReferences"
              :loading="submitting"
              data-testid="l3dp-h5-order-submit"
              @click="place"
              >{{
                painting ? "提交订单，等待上色报价" : "提交订单，继续支付"
              }}</Button
            >
          </Flex>
        </Card>
      </Spin>
    </Flex>
    <UploadTour
      v-if="
        showUploadTour &&
        quoteRoot &&
        account.registration?.customerId &&
        step === 0 &&
        !models.length
      "
      :root="quoteRoot"
      :customer-id="account.registration.customerId"
    />
    <Drawer
      v-model:open="addressOpen"
      title="收货地址"
      width="min(580px, 100vw)"
      :destroy-on-close="true"
      ><AddressBook
        @changed="
          (items) => {
            addresses = items;
            if (!items.some((a) => a.id === addressId))
              addressId = items.find((a) => a.isDefault)?.id || items[0]?.id;
          }
        "
      /><Button block type="primary" @click="addressOpen = false"
        >返回确认订单</Button
      ></Drawer
    >
  </div>
  <Modal
    :open="!!deleteTarget"
    title="删除模型"
    ok-text="确认删除"
    cancel-text="取消"
    :ok-button-props="{ danger: true }"
    :confirm-loading="deleting"
    :cancel-button-props="{ disabled: deleting }"
    :closable="!deleting"
    :mask-closable="!deleting"
    :keyboard="!deleting"
    @ok="deleteModel"
    @cancel="deleteTarget = null"
  >
    <Typography.Paragraph v-if="deleteTarget">
      确认删除“{{
        modelName(deleteTarget)
      }}”吗？模型原件将被移除，再次打印需重新上传。
    </Typography.Paragraph>
  </Modal>
  <ModelPreview
    :model="previewModel"
    :load="loadPreview"
    @close="previewModel = null"
  />
</template>

<style scoped>
/* Keep all four shortcuts on one line, including 320px WeChat viewports. */
.upload-guides {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 92px));
  justify-content: center;
  gap: clamp(4px, 1.6vw, 8px);
}
.upload-guides .ant-btn {
  padding-inline: 0;
}
.upload-copy {
  padding-inline: 12px;
}
.upload-safety {
  color: var(--teal);
}
.print-price {
  color: var(--blue);
}

.client-quote .quote-steps {
  padding: 12px 0 16px;
}

.client-quote .card-section {
  margin-bottom: 12px;
}

.quote-heading {
  overflow-wrap: anywhere;
  white-space: normal;
}

.client-quote .model-row {
  display: grid;
  grid-template-columns: auto auto minmax(0, 1fr);
  gap: 10px;
  padding: 12px 0;
}

.client-quote .model-info {
  min-width: 0;
  font-size: 13px;
}

.quote-note {
  margin: 8px 0 0;
}

.model-selected .model-info strong {
  color: var(--blue);
}

.client-quote .checkout-grid {
  grid-template-columns: minmax(0, 1fr);
  gap: 12px;
}

.checkout-grid .card-section {
  margin-bottom: 0;
}

.client-quote .checkout-summary {
  position: static;
}

.client-quote .summary-line {
  gap: 12px;
  padding: 10px 0;
}

.client-quote .address-options {
  gap: 10px;
}

.client-quote .field-label {
  margin: 12px 0 6px;
}

.client-quote .fee-row {
  margin: 10px 0;
  font-size: 13px;
}

.client-quote .fee-total {
  padding: 12px 0;
  margin-top: 12px;
}

.client-quote .fee-total strong {
  font-size: 22px;
}

/* Native card and block buttons remain in flow so no content is covered. */
.client-quote .quote-actions {
  margin-top: 12px;
}
</style>
