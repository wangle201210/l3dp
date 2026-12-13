// Customer-service work records stay plugin-owned and use text-only conversations.
import { requestClient } from "#/api/request";
import { printingApi } from "./catalog-client";

export interface Ticket {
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
export const listTickets = (params: TicketQuery) =>
  requestClient.get<{ items: Ticket[]; total: number }>(
    printingApi("platform/tickets"),
    { params },
  );
export const getTicket = (id: number) =>
  requestClient.get<{
    ticket: Ticket;
    editToken: string;
    messages: ServiceMessage[];
    nextBeforeId: number;
  }>(printingApi(`platform/tickets/${id}`));
export const olderMessages = (id: number, beforeId: number) =>
  requestClient.get<{ messages: ServiceMessage[]; nextBeforeId: number }>(
    printingApi(`platform/tickets/${id}/messages`),
    { params: { beforeId, limit: 50 } },
  );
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
