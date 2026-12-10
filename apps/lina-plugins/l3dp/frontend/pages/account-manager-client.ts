// A single platform-owned contact record is versioned independently of personal user profiles.
import { requestClient } from "#/api/request";
import { printingApi } from "./catalog-client";

export interface AccountManager {
  version: number;
  name: string;
  position: string;
  phone: string;
  email: string;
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
export const uploadManagerQRCode = (file: File, signal?: AbortSignal) => {
  return requestClient.upload<{ fileId: string }>(
    printingApi("platform/account-manager/qrcode"),
    { file },
    { signal, silentErrorMessage: true },
  );
};
export async function getManagerQRCode(signal?: AbortSignal) {
  const result = await requestClient.download<Blob>(
    printingApi("platform/account-manager/qrcode"),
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
    throw new Error("微信二维码读取失败，请重试");
  return result;
}
