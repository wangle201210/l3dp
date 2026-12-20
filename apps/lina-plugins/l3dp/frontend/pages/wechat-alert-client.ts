// One optimistic, platform-only settings document and a separate read-only template catalogue.
import { requestClient } from "#/api/request";
import { printingApi } from "./catalog-client";

// Use this account-specific preset only when WeChat returns the exact template and schema.
export const newOrderTemplate = "UohfdqWkiouz0IvC5nqWtJ9LKG3WuW6aIIvXvm_NsWg";
export const newOrderFields: Record<string, string> = {
  character_string2: "reference",
  thing3: "task",
  time6: "submittedAt",
};
export const categories = {
  painting: "待上色报价",
  paid: "支付成功待审图",
  consultation: "新客服咨询",
  reprint: "受损件补印申请",
};
export type Category = keyof typeof categories;
export interface Staff {
  name: string;
  openId: string;
}
export interface Rule {
  kind: Category;
  enabled: boolean;
  templateId: string;
  recipients: string[];
  fields: Record<string, string>;
}
export interface Settings {
  version: number;
  appId: string;
  staff: Staff[];
  rules: Rule[];
}
export interface Template {
  id: string;
  title: string;
  fields: { key: string; label: string }[];
}

const endpoint = () => printingApi("platform/wechat-alerts");
export const getSettings = (signal: AbortSignal) =>
  requestClient.get<Settings>(endpoint(), { signal, silentErrorMessage: true });
export const getTemplates = (signal: AbortSignal) =>
  requestClient.get<{ items: Template[] }>(endpoint() + "/templates", {
    signal,
    silentErrorMessage: true,
  });
export const saveSettings = (input: Settings) =>
  requestClient.put<Settings>(endpoint(), input, { silentErrorMessage: true });

// Never map untrusted customer text into a notification.
export function choices(key: string, kind: Category, templateId?: string) {
  const preset = templateId === newOrderTemplate;
  const order = kind === "painting" || kind === "paid";
  switch (key.replace(/\d+$/, "")) {
    case "thing":
    case "short_thing":
      return [
        { value: "task", label: preset ? "事项名称" : "待办事项" },
        { value: "service", label: "服务名称（3D打印）" },
      ];
    case "time":
      return preset
        ? [
            { value: "submittedAt", label: "提交时间" },
            { value: "time", label: "发生时间" },
          ]
        : [
            { value: "time", label: "发生时间" },
            { value: "submittedAt", label: "提交时间" },
          ];
    case "character_string":
      return [
        {
          value: "reference",
          label: preset
            ? "业务编号"
            : order
              ? "订单号"
              : "工单号（不含前缀 T）",
        },
      ];
    case "amount":
      return kind === "paid" ? [{ value: "amount", label: "实付金额" }] : [];
    case "const":
    case "phrase":
      return [{ value: "status", label: "处理状态" }];
    case "number":
      return [{ value: "id", label: order ? "订单 ID" : "工单 ID" }];
    default:
      return [];
  }
}
