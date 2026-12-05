<script setup lang="ts">
// The admin shell uses the host's native nested-modal/focus lifecycle; rendering remains shared with H5.
import { computed, ref } from "vue";
import { useVbenModal } from "@vben/common-ui";
import type { PreviewModel } from "../../shared/model-preview-file";
import ModelPreviewContent from "../../shared/ModelPreviewContent.vue";
import { loadCustomerModelPreview } from "../catalog-client";

const model = ref<PreviewModel | null>(null);
const title = computed(() => model.value?.name || "模型预览");
const [Modal, modalApi] = useVbenModal({
  showConfirmButton: false,
  cancelText: "关闭",
  onOpenChange(open) {
    model.value = open
      ? (modalApi.getData<{ model: PreviewModel }>()?.model ?? null)
      : null;
  },
});
</script>

<template>
  <Modal
    :title="title"
    class="w-[960px] max-w-[calc(100vw-32px)]"
    data-testid="l3dp-platform-model-preview"
  >
    <ModelPreviewContent :model="model" :load="loadCustomerModelPreview" />
  </Modal>
</template>
