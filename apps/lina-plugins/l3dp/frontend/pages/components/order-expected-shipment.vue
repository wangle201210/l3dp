<script setup lang="ts">
// The parent limits this editor to writable platform orders and keys it by order and version.
import type { Order } from "../order-client";
import type { Dayjs } from "dayjs";

import { onBeforeUnmount, ref } from "vue";
import { useVbenModal } from "@vben/common-ui";
import { Button, Popconfirm, message } from "ant-design-vue";
import { useVbenForm, z } from "#/adapter/form";
import { beijingMinute } from "../../shared/expected-shipment";
import { setExpectedShipment } from "../order-client";

const props = defineProps<{ order: Order; disabled: boolean }>();
const emit = defineEmits<{ saved: [id: number] }>();
const busy = ref(false);
const pattern = "YYYY-MM-DD HH:mm";
let generation = 0;
let opened = false;
onBeforeUnmount(() => {
  opened = false;
  generation++;
});

// The operator enters a Beijing wall time, even if their device is in another zone.
function parseDeadline(value: string) {
  const stamp = Date.parse(`${value.replace(" ", "T")}:00+08:00`);
  return stamp > Date.now() && beijingMinute(stamp) === value
    ? stamp
    : undefined;
}
const [Form, formApi] = useVbenForm({
  showDefaultActions: false,
  wrapperClass: "grid-cols-1",
  commonConfig: { labelWidth: 110, componentProps: { class: "w-full" } },
  schema: [
    {
      fieldName: "deadline",
      label: "预计发货时间",
      component: "DatePicker",
      componentProps: {
        "data-testid": "l3dp-expected-ship-input",
        placeholder: "请选择预计发货时间",
        format: pattern,
        valueFormat: pattern,
        showTime: { format: "HH:mm" },
        showNow: false,
        allowClear: false,
        disabledDate: (date: Dayjs) =>
          date.format("YYYY-MM-DD") < beijingMinute(Date.now()).slice(0, 10),
      },
      rules: z
        .string()
        .nullish()
        .refine(
          (value) => !!value && !!parseDeadline(value),
          "请选择晚于当前时间的北京时间",
        ),
    },
  ],
});
const [Modal, modalApi] = useVbenModal({
  title: "预计发货时间",
  confirmText: "保存时间",
  onOpenChange: async (open: boolean) => {
    const current = ++generation;
    opened = open;
    if (!open) return;
    await formApi.resetForm();
    if (current !== generation || !props.order.expectedShipAt) return;
    await formApi.setValues({
      deadline: beijingMinute(props.order.expectedShipAt),
    });
  },
  onConfirm: () => save(false),
});

async function save(clear: boolean) {
  if (
    !opened ||
    busy.value ||
    props.disabled ||
    (clear && !props.order.expectedShipAt)
  )
    return;
  const target = props.order;
  const current = generation;
  busy.value = true;
  modalApi.lock(true);
  try {
    let stamp = 0;
    if (!clear) {
      const { valid } = await formApi.validate();
      if (!valid || current !== generation) return;
      const { deadline } = await formApi.getValues<{ deadline: string }>();
      const parsed = parseDeadline(deadline);
      if (!parsed) {
        message.warning("请重新选择未来的发货时间");
        return;
      }
      stamp = parsed;
    }
    if (current !== generation || props.order !== target || props.disabled)
      return;
    await setExpectedShipment(target, stamp);
    if (current !== generation) return;
    message.success(clear ? "已清除预计发货时间" : "已保存预计发货时间");
    emit("saved", target.id);
    modalApi.close();
  } finally {
    if (current === generation || !opened) {
      busy.value = false;
      modalApi.lock(false);
    }
  }
}
</script>

<template>
  <Button
    :disabled="disabled"
    data-testid="l3dp-expected-ship-edit"
    @click="modalApi.open()"
  >
    {{ order.expectedShipAt ? "修改预计发货时间" : "设置预计发货时间" }}
  </Button>
  <Modal
    data-testid="l3dp-expected-ship-modal"
    class="l3dp-dialog w-[480px] max-w-[calc(100vw-32px)]"
    content-class="p-5"
    header-class="border-b border-border px-5 py-4"
    footer-class="border-t border-border px-5 py-3"
  >
    <div class="l3dp-dialog-record mb-4 font-medium">{{ order.orderNo }}</div>
    <Form />
    <p class="mb-0 text-sm text-muted-foreground">
      按北京时间填写，保存后客户和商户可见。此时间指发货期限，不代表送达时间。
    </p>
    <template #prepend-footer>
      <Popconfirm
        v-if="order.expectedShipAt"
        title="清除后客户和商户将不再看到预计发货时间，确认清除？"
        @confirm="save(true)"
      >
        <Button
          danger
          class="mr-auto"
          :disabled="busy || disabled"
          data-testid="l3dp-expected-ship-clear"
          >清除时间</Button
        >
      </Popconfirm>
    </template>
  </Modal>
</template>
