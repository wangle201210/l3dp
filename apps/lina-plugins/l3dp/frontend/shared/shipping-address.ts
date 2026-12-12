// SF measures contact and detail limits in UTF-8 bytes. Keep both forms and checkout aligned.
export function shippingAddressIssue(
  name: string,
  phone: string,
  province: string,
  city: string,
  address: string,
) {
  const encoder = new TextEncoder();
  if (!name.trim() || encoder.encode(name).length > 100)
    return "请填写联系人，最多 100 字节（约 33 个汉字）";
  if (!phone.trim() || encoder.encode(phone).length > 20)
    return "请填写联系电话，最多 20 字节";
  if (!province.trim() || !city.trim()) return "请填写省份和城市";
  if (!address.trim() || encoder.encode(address).length > 200)
    return "请填写详细地址，最多 200 字节（约 66 个汉字）";
  return "";
}
