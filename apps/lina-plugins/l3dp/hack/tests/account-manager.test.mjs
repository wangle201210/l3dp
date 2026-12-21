// Run the actual H5 contact/admin form scripts with isolated request timing and Blob URL ownership; no configured personal contact is submitted.
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { createRequire } from "node:module";
import test from "node:test";
import vm from "node:vm";
const clientRequire = createRequire(
  new URL("../../frontend/client/package.json", import.meta.url),
);
const formRequire = createRequire(
  new URL(
    "../../../../lina-vben/packages/@core/ui-kit/form-ui/package.json",
    import.meta.url,
  ),
);
const ts = clientRequire("typescript"),
  z = formRequire("zod").z;
const settle = async () => {
  for (let i = 0; i < 12; i++) await Promise.resolve();
};
function deferred() {
  let resolve, reject;
  const promise = new Promise((yes, no) => {
    resolve = yes;
    reject = no;
  });
  return { promise, resolve, reject };
}
function fixture(file, names, dependencies, canWrite = true) {
  const hooks = {
    mounted: [],
    unmounted: [],
    deactivated: [],
    activated: [],
    watches: [],
  };
  const forms = [],
    created = [],
    revoked = [],
    notices = [],
    states = [];
  let values = {},
    valid = true;
  const formApi = {
    setValues: async (next) => {
      values = { ...next };
    },
    getValues: async () => ({ ...values }),
    validate: async () => ({ valid }),
    setState: (value) => states.push(value),
  };
  const source = readFileSync(
    new URL(`../../frontend/${file}`, import.meta.url),
    "utf8",
  ).match(/<script setup lang="ts">([\s\S]*?)<\/script>/)[1];
  const code = ts.transpileModule(
    source + `\nglobalThis.bindings={${names.join(",")}}`,
    {
      compilerOptions: {
        target: ts.ScriptTarget.ES2022,
        module: ts.ModuleKind.CommonJS,
        esModuleInterop: true,
      },
    },
  ).outputText;
  const mocks = {
    vue: {
      ref: (value) => ({ value }),
      computed: (fn) => ({
        get value() {
          return fn();
        },
      }),
      nextTick: async () => {},
      onMounted: (cb) => hooks.mounted.push(cb),
      onBeforeUnmount: (cb) => hooks.unmounted.push(cb),
      onDeactivated: (cb) => hooks.deactivated.push(cb),
      onActivated: (cb) => hooks.activated.push(cb),
      watch: (source, cb) => hooks.watches.push({ source, cb }),
    },
    "@vben/access": { useAccess: () => ({ hasAccessByCodes: () => canWrite }) },
    "#/adapter/form": {
      z,
      useVbenForm: (options) => {
        forms.push(options);
        return [{}, formApi];
      },
    },
    "ant-design-vue": { message: { success: (text) => notices.push(text) } },
    ...dependencies,
  };
  const context = {
    exports: {},
    defineProps: () => ({}),
    defineModel: (name) => {
      assert.equal(name, "open");
      return mocks.vue.ref(false);
    },
    require: (name) => mocks[name] || {},
    AbortController,
    Blob,
    URL: {
      createObjectURL: (blob) => {
        const url = `blob:contact-${created.length + 1}`;
        created.push({ url, blob });
        return url;
      },
      revokeObjectURL: (url) => revoked.push(url),
    },
  };
  vm.runInNewContext(code, context, { filename: file });
  return {
    ...context.bindings,
    hooks,
    forms,
    states,
    notices,
    created,
    revoked,
    values: () => values,
    edit: (next) => {
      values = { ...values, ...next };
    },
    invalidate: () => {
      valid = false;
    },
  };
}
const contact = (overrides = {}) => ({
  version: 4,
  name: "测试联系人员",
  position: "客户服务",
  phone: "+86 13800000000",
  email: "contact@example.test",
  configured: true,
  hasQrcode: true,
  ...overrides,
});
const manager = (overrides = {}) => ({
  version: 4,
  name: "测试联系人员",
  position: "客户服务",
  phone: "13800000000",
  email: "contact@example.test",
  hidePhone: false,
  hideEmail: false,
  avatarFileId: "",
  qrcodeFileId: "77",
  ...overrides,
});
function contactFixture(api) {
  return fixture(
    "client/views/CustomerManager.vue",
    [
      "open",
      "load",
      "loadImage",
      "stop",
      "contact",
      "avatarURL",
      "imageURL",
      "error",
      "imageError",
      "phoneHref",
      "emailHref",
    ],
    {
      "../client": {
        account: { revision: 1 },
        api,
        errorText: (e) => e.message,
      },
    },
  );
}
function adminFixture(client, canWrite = true) {
  return fixture(
    "pages/components/account-manager-form.vue",
    ["load", "save", "qr", "avatar", "manager", "error", "saving", "loading"],
    { "../account-manager-client": client },
    canWrite,
  );
}

test("contact data is lazy, unconfigured contact stays friendly and never requests an image", async () => {
  const calls = [];
  const f = contactFixture(async (path) => {
    calls.push(path);
    return contact({ configured: false, name: "", hasQrcode: false });
  });
  assert.equal(calls.length, 0);
  f.open.value = true;
  await f.load();
  await settle();
  assert.deepEqual(calls, ["customer/account-manager"]);
  assert.equal(f.contact.value.configured, false);
  assert.equal(f.created.length, 0);
});

test("closing or changing identity cancels image work and a later open owns and revokes its Blob URL", async () => {
  const delayed = deferred(),
    requests = [];
  let imageRequest = 0;
  const f = contactFixture(async (path, options) => {
    requests.push({ path, signal: options.signal });
    if (path.endsWith("/qrcode"))
      return ++imageRequest === 1
        ? delayed.promise
        : { blob: async () => new Blob(["image"], { type: "image/png" }) };
    return contact();
  });
  f.open.value = true;
  await f.load();
  await settle();
  f.open.value = false;
  f.hooks.watches[0].cb(false);
  assert.equal(requests[1].signal.aborted, true);
  delayed.resolve({
    blob: async () => new Blob(["old"], { type: "image/png" }),
  });
  await settle();
  assert.equal(f.created.length, 0);
  f.open.value = true;
  await f.load();
  await settle();
  assert.equal(f.imageURL.value, "blob:contact-1");
  f.hooks.watches[1].cb();
  assert.equal(f.open.value, false);
  assert.equal(f.contact.value, null);
  assert.deepEqual(f.revoked, ["blob:contact-1"]);
});

test("contact retries preserve request ownership and reject non-image QR responses or dangerous link text", async () => {
  let failure = true;
  const f = contactFixture(async (path) => {
    if (failure) throw new Error("temporary outage");
    return path.endsWith("/qrcode")
      ? { blob: async () => new Blob(["<html>"], { type: "text/html" }) }
      : contact({
          phone: "javascript:alert(1)",
          email: "a@example.test\r\nBcc:x@example.test",
        });
  });
  f.open.value = true;
  await f.load();
  assert.match(f.error.value, /outage/);
  failure = false;
  await f.load();
  await settle();
  assert.equal(f.error.value, "");
  assert.match(f.imageError.value, /二维码/);
  assert.equal(f.imageURL.value, "");
  assert.equal(f.phoneHref.value, undefined);
  assert.equal(f.emailHref.value, undefined);
  f.contact.value = contact({ email: "sales+print@example.test" });
  assert.equal(f.phoneHref.value, "tel:+8613800000000");
  assert.equal(f.emailHref.value, "mailto:sales%2Bprint@example.test");
  f.hooks.unmounted.forEach((cb) => cb());
});

test("admin QR upload is a draft, clear requires save and version conflicts retain every edited field", async () => {
  const payloads = [],
    uploads = [];
  let conflict = true;
  const f = adminFixture({
    getAccountManager: async () => manager(),
    getManagerImage: async () => new Blob(["old"], { type: "image/png" }),
    uploadManagerImage: async (kind, file) => {
      assert.equal(kind, "qrcode");
      uploads.push(file);
      return { fileId: "78" };
    },
    saveAccountManager: async (value) => {
      payloads.push(value);
      if (conflict) throw { errorCode: "L3DP_CONFLICT" };
      return { ...value, version: value.version + 1 };
    },
  });
  await f.load();
  await settle();
  f.edit({ name: "编辑后姓名", position: "经理", phone: "13800000001" });
  const file = new Blob(["new"], { type: "image/webp" });
  await f.qr.upload(file);
  assert.equal(uploads.length, 1);
  assert.equal(payloads.length, 0);
  assert.equal(f.manager.value.qrcodeFileId, "77");
  assert.equal(f.qr.fileId.value, "78");
  f.qr.clear();
  assert.equal(f.qr.fileId.value, "");
  assert.equal(payloads.length, 0);
  await f.save();
  assert.match(f.error.value, /其他人更新.*编辑已保留/);
  assert.equal(f.manager.value.version, 4);
  assert.equal(f.values().name, "编辑后姓名");
  assert.equal(f.qr.fileId.value, "");
  assert.equal(payloads[0].version, 4);
  assert.equal(payloads[0].qrcodeFileId, "");
  conflict = false;
  await f.save();
  assert.equal(f.manager.value.version, 5);
  assert.equal(f.notices.length, 1);
  assert.equal(f.saving.value, false);
  f.hooks.unmounted.forEach((cb) => cb());
});

test("admin failed reload keeps both image previews attached to the draft until a successful reload", async () => {
  const retry = deferred(),
    writes = [];
  let reads = 0;
  const f = adminFixture({
    getAccountManager: async () => (++reads === 2 ? retry.promise : manager()),
    getManagerImage: async () =>
      new Blob(["published QR"], { type: "image/png" }),
    uploadManagerImage: async () => ({ fileId: "81" }),
    saveAccountManager: async (data) => {
      writes.push(data);
      return { ...data, version: 5 };
    },
  });
  await f.load();
  await f.avatar.upload(new Blob(["draft avatar"], { type: "image/png" }));
  f.edit({ name: "未保存的经理" });
  const avatar = f.avatar.url.value,
    qr = f.qr.url.value;
  assert.ok(avatar && qr);
  const reloading = f.load();
  await f.save();
  assert.equal(writes.length, 0);
  retry.reject(new Error("offline"));
  await reloading;
  assert.match(f.error.value, /读取失败/);
  assert.equal(f.avatar.url.value, avatar);
  assert.equal(f.qr.url.value, qr);
  assert.deepEqual(f.revoked, []);
  await f.save();
  assert.equal(writes[0].name, "未保存的经理");
  assert.equal(writes[0].avatarFileId, "81");
  assert.equal(writes[0].qrcodeFileId, "77");
  await f.load();
  assert.ok(f.revoked.includes(avatar) && f.revoked.includes(qr));
  f.hooks.unmounted.forEach((cb) => cb());
});

test("admin rejects invalid uploads before owner I/O, preserves failed selections and does not save twice", async () => {
  const saving = deferred();
  let writes = 0,
    uploads = 0;
  const f = adminFixture({
    getAccountManager: async () => manager({ qrcodeFileId: "" }),
    uploadManagerImage: async () => {
      uploads++;
      throw new Error("unavailable");
    },
    saveAccountManager: async (value) => {
      writes++;
      await saving.promise;
      return { ...value, version: 5 };
    },
  });
  await f.load();
  await f.qr.upload({ type: "image/svg+xml", size: 10 });
  await f.qr.upload({ type: "image/png", size: 5 * 1024 * 1024 + 1 });
  assert.equal(uploads, 0);
  await f.qr.upload({ type: "image/png", size: 30 });
  assert.match(f.qr.error.value, /原来的选择仍保留/);
  assert.equal(f.qr.fileId.value, "");
  const first = f.save();
  await f.save();
  await settle();
  assert.equal(writes, 1);
  saving.resolve();
  await first;
  const schema = f.forms[0].schema;
  assert.equal(
    schema.find((x) => x.fieldName === "name").rules.safeParse("  ").success,
    false,
  );
  assert.equal(
    schema
      .find((x) => x.fieldName === "phone")
      .rules.safeParse("javascript:bad").success,
    false,
  );
  assert.equal(
    schema
      .find((x) => x.fieldName === "email")
      .rules.safeParse("Name <contact@example.test>").success,
    false,
  );
});

test("admin late upload after page disposal cannot publish a file or allocate an orphan preview", async () => {
  const pending = deferred();
  let signal;
  const f = adminFixture({
    getAccountManager: async () => manager({ qrcodeFileId: "" }),
    uploadManagerImage: async (_kind, _file, s) => {
      signal = s;
      return pending.promise;
    },
  });
  await f.load();
  const upload = f.qr.upload(new Blob(["new"], { type: "image/png" }));
  await settle();
  f.hooks.unmounted.forEach((cb) => cb());
  assert.equal(signal.aborted, true);
  pending.resolve({ fileId: "99" });
  await upload;
  assert.equal(f.qr.fileId.value, "");
  assert.equal(f.created.length, 0);
});

test("read-only admin can view saved contact while all mutation methods reject calls", async () => {
  let writes = 0;
  const f = adminFixture(
    {
      getAccountManager: async () => manager({ qrcodeFileId: "" }),
      saveAccountManager: async () => writes++,
      uploadManagerImage: async () => writes++,
    },
    false,
  );
  await f.load();
  await f.save();
  await f.qr.upload(new Blob(["img"], { type: "image/png" }));
  f.qr.clear();
  assert.equal(f.manager.value.name, "测试联系人员");
  assert.equal(writes, 0);
});

test("admin first load aborted by navigation recovers on activation without replacing an existing draft", async () => {
  const first = deferred();
  let reads = 0;
  const f = adminFixture({
    getAccountManager: async () =>
      ++reads === 1 ? first.promise : manager({ qrcodeFileId: "" }),
  });
  const loading = f.load();
  await settle();
  assert.equal(f.loading.value, true);
  f.hooks.deactivated.forEach((cb) => cb());
  assert.equal(f.loading.value, false);
  f.hooks.activated.forEach((cb) => cb());
  await settle();
  assert.equal(reads, 2);
  assert.equal(f.manager.value.name, "测试联系人员");
  first.resolve(manager({ name: "stale", qrcodeFileId: "" }));
  await loading;
  assert.equal(f.manager.value.name, "测试联系人员");
  f.edit({ name: "unsaved draft" });
  f.hooks.deactivated.forEach((cb) => cb());
  f.hooks.activated.forEach((cb) => cb());
  await settle();
  assert.equal(reads, 2);
  assert.equal(f.values().name, "unsaved draft");
});

test("avatar and contact visibility are independent drafts, saved and removed without losing contact values or QR", async () => {
  const writes = [];
  const f = adminFixture({
    getAccountManager: async () =>
      manager({ hidePhone: true, avatarFileId: "80" }),
    getManagerImage: async (kind) => new Blob([kind], { type: "image/png" }),
    uploadManagerImage: async (kind) => {
      assert.equal(kind, "avatar");
      return { fileId: "81" };
    },
    saveAccountManager: async (value) => {
      writes.push(value);
      return { ...value, version: value.version + 1 };
    },
  });
  await f.load();
  await settle();
  assert.equal(f.values().showPhone, false);
  assert.equal(f.values().showEmail, true);
  const qr = f.qr.url.value,
    old = f.avatar.url.value;
  assert.ok(qr && old && qr !== old);
  f.edit({ showPhone: true, showEmail: false });
  await f.avatar.upload(new Blob(["new"], { type: "image/webp" }));
  assert.equal(writes.length, 0);
  assert.ok(f.revoked.includes(old));
  assert.equal(f.qr.url.value, qr);
  await f.save();
  assert.equal(writes[0].hidePhone, false);
  assert.equal(writes[0].hideEmail, true);
  assert.equal(writes[0].email, manager().email);
  assert.equal(writes[0].avatarFileId, "81");
  f.avatar.clear();
  await f.save();
  assert.equal(writes[1].avatarFileId, "");
  assert.equal(writes[1].qrcodeFileId, "77");
});
test("customer avatar and QR are independently loaded, released and never reused on a later open", async () => {
  let enabled = true;
  const f = contactFixture(async (path) =>
    path.endsWith("/account-manager")
      ? contact({ hasAvatar: enabled, phone: undefined, email: undefined })
      : { blob: async () => new Blob([path], { type: "image/png" }) },
  );
  f.open.value = true;
  await f.load();
  await settle();
  const avatar = f.avatarURL.value,
    qr = f.imageURL.value;
  assert.ok(avatar && qr && avatar !== qr);
  assert.equal(f.phoneHref.value, undefined);
  assert.equal(f.emailHref.value, undefined);
  enabled = false;
  await f.load();
  await settle();
  assert.equal(f.avatarURL.value, "");
  assert.ok(f.imageURL.value);
  assert.ok(f.revoked.includes(avatar) && f.revoked.includes(qr));
});
