// Customer-service work records stay plugin-owned and use text-only conversations.
import { requestClient } from "#/api/request";
import { printingApi } from "./catalog-client";

export interface TicketAttention {
  ticketId: number;
  messageId: number;
}
export interface TicketSummary extends TicketAttention {
  pageIds: number[] | null;
  total: number;
  unread: Record<number, number> | null;
}
export interface Ticket {
  reprintShipmentRevision?: string;
  afterSaleType?: "reprint";
  afterSaleState?:
    | "pending"
    | "approved"
    | "rejected"
    | "ready"
    | "done"
    | "stopped";
  afterSaleItems?: Array<{
    orderItemId: number;
    modelId: number;
    modelFilename: string;
    materialName: string;
    quantity: number;
  }>;
  unreadMessageId?: number;
  id: number;
  ticketNo: string;
  customerId: number;
  orderId: number;
  orderNo: string;
  kind: string;
  title: string;
  status: string;
  assignedTo: string;
  resolution: string;
  resolvedAt: number;
  closedAt: number;
  createdAt: number;
  updatedAt: number;
}
export interface ServiceMessage {
  id: number;
  ticketId: number;
  senderType: string;
  customerId: number;
  operatorId: string;
  content: string;
  createdAt: number;
}
export interface Review {
  editToken: string;
  id: number;
  orderId: number;
  orderNo: string;
  customerId: number;
  score: number;
  content: string;
  visibility: string;
  reply: string;
  repliedBy: string;
  repliedAt: number;
  createdAt: number;
}
export interface TicketQuery {
  page?: number;
  pageSize?: number;
  keyword?: string;
  status?: string;
  kind?: string;
  orderNo?: string;
}
// The optional page uses exactly the last submitted filters. The menu still observes all tickets.
export const getUnreadTicket = (signal: AbortSignal, params?: TicketQuery) =>
  requestClient.get<TicketSummary>(printingApi("platform/tickets/unread"), {
    params,
    signal,
    silentErrorMessage: true,
  });
export const markTicketRead = (
  id: number,
  messageId: number,
  signal?: AbortSignal,
) =>
  requestClient.put(
    printingApi(`platform/tickets/${id}/read`),
    { messageId },
    { signal, silentErrorMessage: true },
  );
export const listTickets = (params: TicketQuery, signal?: AbortSignal) =>
  requestClient.get<{ items: Ticket[]; total: number }>(
    printingApi("platform/tickets"),
    { params, signal, silentErrorMessage: !!signal },
  );
export const getTicket = (id: number) =>
  requestClient.get<{
    ticket: Ticket;
    firstUnreadMessageId?: number;
    editToken: string;
    messages: ServiceMessage[];
    nextBeforeId: number;
  }>(printingApi(`platform/tickets/${id}`));
export const olderMessages = (id: number, beforeId: number) =>
  requestClient.get<{ messages: ServiceMessage[]; nextBeforeId: number }>(
    printingApi(`platform/tickets/${id}/messages`),
    { params: { beforeId, limit: 50 } },
  );
export const decideTicket = (
  id: number,
  data: {
    editToken: string;
    state: "approved" | "rejected" | "ready";
    resolution: string;
  },
) => requestClient.put(printingApi(`platform/tickets/${id}/after-sale`), data);
export const updateTicket = (
  id: number,
  data: {
    editToken: string;
    status?: string;
    assignedTo?: string;
    resolution?: string;
  },
) => requestClient.put(printingApi(`platform/tickets/${id}`), data);
export const sendMessage = (
  id: number,
  data: {
    content: string;
    clientMessageKey: string;
  },
) =>
  requestClient.post<{ id: number }>(
    printingApi(`platform/tickets/${id}/messages`),
    data,
  );
export const listReviews = (params: {
  page?: number;
  pageSize?: number;
  orderNo?: string;
  customerId?: number;
  visibility?: string;
}) =>
  requestClient.get<{ items: Review[]; total: number }>(
    printingApi("platform/reviews"),
    { params },
  );
export const updateReview = (
  id: number,
  data: { editToken: string; reply?: string; visibility?: string },
) => requestClient.put(printingApi(`platform/reviews/${id}`), data);
