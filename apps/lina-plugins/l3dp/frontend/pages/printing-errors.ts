// Supply only this single-language plugin's messages to the host translator received by the existing page layouts.
import type { i18n as HostI18n } from "@vben/locales";
import { previewTooLargeMessage } from "../shared/model-preview-file";

// Keep the host's authentication, interceptor and English protocol fallback; only l3dp display keys are supplied here.
const printingErrors = {
  error: {
    l3dp: {
      invalid: "提交内容有误，请检查输入后重试",
      denied: "无权访问该打印业务资源",
      not: { found: "打印业务记录不存在或无权访问" },
      conflict: "记录已更新或当前状态不允许此操作，请刷新后重试",
      database: "数据操作未完成，请稍后重试",
      shop: {
        active: { members: "请先停用该商户的全部成员，再删除商户" },
        self: { grant: "不能将当前管理员账号关联为商户，请选择独立的商户账号" },
      },
      unavailable: "服务未配置或暂时不可用，请联系平台",
      registration: { required: "请先确认开通打印服务" },
      model: {
        too: { small: "模型重量低于计价精度，请检查文件单位及尺寸" },
        source: { missing: "模型原件不可用，请联系客户重新上传或检查存储" },
      },
      preview: {
        too: { large: previewTooLargeMessage },
        busy: "模型预览正在准备中，请稍后重试。",
      },
      payment: {
        channel: {
          conflict: "该订单已有未结束的支付，请先处理原支付方式的付款",
        },
      },
    },
  },
};

// The layouts pass the shared instance before mounting business content; no new translator, requests or global service lookup.
export function registerPrintingErrorMessages(i18n: typeof HostI18n) {
  i18n.global.mergeLocaleMessage(i18n.global.locale.value, printingErrors);
}
