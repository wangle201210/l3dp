// Both the mobile and admin apps use Beijing wall time, even outside China.
const shippable = new Set([
  "pending_painting",
  "pending_payment",
  "pending_review",
  "pending_production",
  "producing",
  "pending_shipment",
]);

export function canScheduleShipment(status: string) {
  return shippable.has(status);
}

// The date picker reads and writes a wall-clock string, never the browser's local offset.
export function beijingMinute(timestamp: number) {
  const date = new Date(timestamp + 8 * 60 * 60 * 1000);
  return Number.isFinite(date.getTime())
    ? date.toISOString().slice(0, 16).replace("T", " ")
    : "";
}

export function expectedShipmentText(order: {
  status: string;
  expectedShipAt?: number | null;
}) {
  const timestamp = order.expectedShipAt;
  if (!timestamp || timestamp <= 0 || !canScheduleShipment(order.status))
    return "";
  const clock = beijingMinute(timestamp);
  if (!clock) return "";
  const year = clock.slice(0, 4);
  const prefix = beijingMinute(Date.now()).startsWith(year) ? "" : year + "年";
  const minute = Number(clock.slice(14));
  return `预计${prefix}${Number(clock.slice(5, 7))}月${Number(clock.slice(8, 10))}日${Number(clock.slice(11, 13))}点${minute ? minute + "分" : ""}前发出`;
}
