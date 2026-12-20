import { requestClient } from "#/api/request";
import { printingApi } from "./catalog-client";

export interface Shipment {
  ticketId?: number;
  id: number;
  orderId: number;
  requestNo: string;
  product: string;
  trackingNo: string;
  status: string;
  lastError: string;
  handedOverAt: number;
  pickedUpAt: number;
  deliveredAt: number;
  version: number;
}
export interface ShipmentEvent {
  type: string;
  at: number;
  description: string;
}
export interface ShipmentDetail {
  shippingProduct?: string;
  shipment: Shipment;
  events: ShipmentEvent[];
}
export interface ShipmentInput {
  previousShipmentId?: number;
  ticketId?: number;
  product: string;
  package: { weightKg: string; parcelQty: number; cargoName: string };
  pickupStart: number;
  pickupEnd: number;
}
export const getShipment = (
  merchant: boolean,
  orderId: number,
  ticketId?: number,
) =>
  requestClient.get<ShipmentDetail>(
    printingApi(`${merchant ? "shop" : "platform"}/orders/${orderId}/shipment`),
    ticketId ? { params: { ticketId } } : undefined,
  );
export const createShipment = (orderId: number, input: ShipmentInput) =>
  requestClient.post<Shipment>(
    printingApi(`platform/orders/${orderId}/shipment`),
    input,
  );
export const retryShipment = (id: number) =>
  requestClient.post<Shipment>(printingApi(`platform/shipments/${id}/retry`));
export const cancelShipment = (id: number) =>
  requestClient.delete(printingApi(`platform/shipments/${id}`));

export const recordFactoryHandover = (id: number) =>
  requestClient.put(printingApi(`platform/shipments/${id}/handover`));

// This records a verified incident. Rebooking is always a separate explicit action.
export const resolveReprintException = (
  id: number,
  input: {
    ticketId: number;
    version: number;
    action: "rebook" | "close";
    reason: string;
  },
) =>
  requestClient.put<void>(
    printingApi(`platform/shipments/${id}/reprint-exception`),
    input,
  );
