<script setup lang="ts">
import "../dialog.css";
import type { Member, Shop } from "../catalog-client";

import { computed, ref } from "vue";
import { useAccess } from "@vben/access";
import { useVbenModal } from "@vben/common-ui";
import { useUserStore } from "@vben/stores";
import { message, Popconfirm } from "ant-design-vue";
import { useVbenForm } from "#/adapter/form";
import { useVbenVxeGrid } from "#/adapter/vxe-table";
import { userList } from "#/api/system/user";
import { DictTag } from "#/components/dict";
import { statusTags } from "../../shared/status-colors";
import { useDictStore } from "#/store/dict";
import { listShopMembers, setShopMember } from "../catalog-client";
import { createPagerConfig } from "../use-grid-layout";

const { hasAccessByCodes } = useAccess();
const user = useUserStore();
const shop = ref<Shop | null>(null);
const statuses = ref<Array<{ label: string; value: string }>>([]);
const displayStatuses = computed(() => statusTags(statuses.value));
const title = computed(() => `${shop.value?.name ?? "商户"} · 关联账号`);
let searchSequence = 0;
let generation = 0;
const [Form, formApi] = useVbenForm({
  showDefaultActions: false,
  schema: [
    {
      fieldName: "hostUserId",
      label: "关联账号",
      component: "Select",
      rules: "selectRequired",
      componentProps: {
        showSearch: true,
        filterOption: false,
        onSearch: searchUsers,
        options: [],
        placeholder: "输入用户名搜索已有账号",
      },
    },
  ],
  commonConfig: { labelWidth: 88, componentProps: { class: "w-full" } },
});
const [Grid, gridApi] = useVbenVxeGrid({
  gridOptions: {
    columns: [
      { field: "hostUserId", title: "账号ID", minWidth: 160 },
      {
        field: "status",
        title: "本店访问状态",
        width: 140,
        slots: { default: "status" },
      },
      {
        field: "action",
        title: "操作",
        width: 120,
        slots: { default: "action" },
      },
    ],
    height: 280,
    pagerConfig: createPagerConfig(),
    rowConfig: { keyField: "id" },
    proxyConfig: {
      autoLoad: false,
      ajax: {
        query: async ({
          page,
        }: {
          page: { currentPage: number; pageSize: number };
        }) => {
          const current = generation;
          if (!shop.value) return { items: [], total: 0 };
          const result = await listShopMembers(shop.value.id, {
            page: page.currentPage,
            pageSize: page.pageSize,
          });
          return current === generation ? result : { items: [], total: 0 };
        },
      },
    },
    id: "l3dp-shop-members-grid",
  },
});
const [Modal, modalApi] = useVbenModal({
  confirmText: "关联账号",
  showConfirmButton: hasAccessByCodes(["system:user:query"]),
  onConfirm: linkUser,
  onOpenChange: (open) => {
    generation++;
    searchSequence++;
    shop.value = open
      ? (modalApi.getData<{ shop: Shop }>()?.shop ?? null)
      : null;
  },
  onOpened: async () => {
    if (!shop.value) return;
    // Operators may manage existing memberships without access to the host user directory.
    const [options] = await Promise.all([
      useDictStore().getDictOptionsAsync("l3dp_record_status"),
      gridApi.reload(),
      hasAccessByCodes(["system:user:query"])
        ? Promise.all([formApi.resetForm(), searchUsers("")])
        : undefined,
    ]);
    statuses.value = options;
  },
});
async function searchUsers(keyword: string) {
  if (!hasAccessByCodes(["system:user:query"])) return;
  const sequence = ++searchSequence;
  const result = await userList({
    pageNum: 1,
    pageSize: 30,
    username: keyword || undefined,
    status: 1,
  });
  if (sequence !== searchSequence) return;
  formApi.updateSchema([
    {
      fieldName: "hostUserId",
      componentProps: {
        options: result.items
          .filter((item) => String(item.id) !== String(user.userInfo?.userId))
          .map((item) => ({
            label: `${item.nickname || item.username}（${item.username}）`,
            value: String(item.id),
          })),
      },
    },
  ]);
}
async function linkUser() {
  if (!shop.value || !hasAccessByCodes(["system:user:query"])) return;
  const current = generation;
  const id = shop.value.id;
  modalApi.lock(true);
  try {
    const { valid } = await formApi.validate();
    if (!valid || current !== generation) return;
    const values = await formApi.getValues<{ hostUserId: string }>();
    if (current !== generation) return;
    await setShopMember(id, {
      hostUserId: values.hostUserId,
      status: "active",
    });
    if (current !== generation) return;
    message.success("账号已关联本商户");
    await formApi.resetForm();
    await gridApi.query();
  } finally {
    modalApi.lock(false);
  }
}
async function toggle(row: Member) {
  if (!shop.value || row.shopId !== shop.value.id) return;
  const current = generation;
  await setShopMember(shop.value.id, {
    hostUserId: row.hostUserId,
    status: row.status === "active" ? "disabled" : "active",
  });
  if (current !== generation) return;
  message.success("商户账号访问状态已更新");
  await gridApi.query();
}
</script>

<template>
  <Modal
    :title="title"
    class="l3dp-dialog w-[660px] max-w-[calc(100vw-32px)]"
    data-testid="l3dp-shop-members"
    content-class="p-5 sm:p-6"
    header-class="border-b border-border px-5 py-4 sm:px-6"
    footer-class="border-t border-border px-5 py-3 sm:px-6"
  >
    <div v-if="shop" class="l3dp-dialog-summary mb-5">
      <div class="text-base font-semibold">{{ shop.name }}</div>
      <div class="l3dp-dialog-record mt-1 text-xs text-muted-foreground">
        {{ shop.code }}
      </div>
    </div>
    <p class="l3dp-dialog-note mb-5">
      关联已有账号后，该账号仅能查看本店业务。账号本身及角色权限在用户管理中维护。
    </p>
    <section v-if="hasAccessByCodes(['system:user:query'])" class="mb-5">
      <h3 class="l3dp-dialog-heading mb-4">添加关联账号</h3>
      <Form />
    </section>
    <Grid
      v-if="shop"
      :key="shop.id"
      class="h-auto overflow-hidden rounded-[10px] border border-border"
      table-title="已关联账号"
    >
      <template #status="{ row }"
        ><DictTag
          :dicts="displayStatuses"
          :value="row.status"
          :fallback="row.status"
      /></template>
      <template #action="{ row }"
        ><Popconfirm
          :title="
            row.status === 'active'
              ? '停止此账号访问本店业务？'
              : '恢复此账号访问本店业务？'
          "
          @confirm="toggle(row)"
          ><ghost-button>{{
            row.status === "active" ? "停用" : "启用"
          }}</ghost-button></Popconfirm
        ></template
      >
    </Grid>
  </Modal>
</template>
