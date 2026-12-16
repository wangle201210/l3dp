// Ant preset colors are shared by H5 and the workspace. Host dictionary styles take priority.
export const statusColors: Record<string, string> = {
  pending_painting: "purple",
  pending_payment: "orange",
  pending_review: "blue",
  pending_production: "blue",
  producing: "geekblue",
  pending_shipment: "blue",
  shipped: "cyan",
  completed: "success",
  refunding: "orange",
  cancelled: "default",
  expired: "default",
  refunded: "default",
  open: "orange",
  processing: "blue",
  resolved: "success",
  closed: "default",
  active: "success",
  disabled: "default",
  generated: "orange",
  confirmed: "blue",
  paid: "success",
  visible: "success",
  hidden: "default",
  created: "blue",
  ordered: "blue",
  picked_up: "cyan",
  delivered: "success",
  unknown: "orange",
  failed: "error",
  pending: "orange",
  ready: "success",
};

export function statusTags(
  options: Array<{ label: string; value: string; tagStyle?: string }>,
) {
  return options.map((item) => ({
    ...item,
    tagStyle: item.tagStyle || statusColors[item.value],
  }));
}
