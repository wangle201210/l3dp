import { requestClient } from "#/api/request";
import { printingApi } from "./catalog-client";

export interface Shipment {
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
  shipment: Shipment;
  events: ShipmentEvent[];
}
export interface ShipmentInput {
  product: string;
  package: { weightKg: string; parcelQty: number; cargoName: string };
  pickupStart: number;
  pickupEnd: number;
}
export const getShipment = (merchant: boolean, orderId: number) =>
  requestClient.get<ShipmentDetail>(
    printingApi(`${merchant ? "shop" : "platform"}/orders/${orderId}/shipment`),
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
