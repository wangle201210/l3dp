// A single platform-owned contact record is versioned independently of personal user profiles.
import { requestClient } from "#/api/request";
import { printingApi } from "./catalog-client";

export interface AccountManager {
  version: number;
  name: string;
  position: string;
  phone: string;
  email: string;
  hidePhone: boolean;
  hideEmail: boolean;
  avatarFileId: string;
  qrcodeFileId: string;
}
export const getAccountManager = (signal?: AbortSignal) =>
  requestClient.get<AccountManager>(printingApi("platform/account-manager"), {
    signal,
    silentErrorMessage: true,
  });
export const saveAccountManager = (manager: AccountManager) =>
  requestClient.put<AccountManager>(
    printingApi("platform/account-manager"),
    manager,
    { silentErrorMessage: true },
  );
export type ManagerImage = "avatar" | "qrcode";
export const uploadManagerImage = (
  kind: ManagerImage,
  file: File,
  signal?: AbortSignal,
) => {
  return requestClient.upload<{ fileId: string }>(
    printingApi(`platform/account-manager/${kind}`),
    { file },
    { signal, silentErrorMessage: true },
  );
};
export async function getManagerImage(
  kind: ManagerImage,
  signal?: AbortSignal,
) {
  const result = await requestClient.download<Blob>(
    printingApi(`platform/account-manager/${kind}`),
    { signal, silentErrorMessage: true },
  );
  if (
    !(result instanceof Blob) ||
    !["image/png", "image/jpeg", "image/webp"].includes(
      result.type.split(";")[0] || "",
    ) ||
    result.size < 1 ||
    result.size > 5 * 1024 * 1024
  )
    throw new Error("图片读取失败，请重试");
  return result;
}
