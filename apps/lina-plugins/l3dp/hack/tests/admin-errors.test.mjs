// Verify the plugin's Chinese error display through the same Vue I18n engine used by Vben, without replacing host messages.
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { createRequire } from "node:module";
import test from "node:test";
import vm from "node:vm";

const clientRequire = createRequire(
  new URL("../../frontend/client/package.json", import.meta.url),
);
const localesRequire = createRequire(
  new URL(
    "../../../../lina-vben/packages/locales/package.json",
    import.meta.url,
  ),
);
const ts = clientRequire("typescript");
const { createI18n } = localesRequire("vue-i18n");
const previewMessages = {};
vm.runInNewContext(
  ts.transpileModule(
    readFileSync(
      new URL("../../frontend/shared/model-preview-file.ts", import.meta.url),
      "utf8",
    ),
    {
      compilerOptions: {
        target: ts.ScriptTarget.ES2022,
        module: ts.ModuleKind.CommonJS,
      },
    },
  ).outputText,
  { exports: previewMessages },
);
const compiled = ts.transpileModule(
  readFileSync(
    new URL("../../frontend/pages/printing-errors.ts", import.meta.url),
    "utf8",
  ),
  {
    compilerOptions: {
      target: ts.ScriptTarget.ES2022,
      module: ts.ModuleKind.CommonJS,
    },
  },
).outputText;

// Every test owns its translator, locale and compiled plugin module.
function createMessages() {
  const i18n = createI18n({
    legacy: false,
    locale: "zh-CN",
    messages: {
      "zh-CN": {
        error: { host: "宿主原错误", another: { plugin: "其他插件" } },
      },
    },
  });
  const exports = {};
  vm.runInNewContext(compiled, {
    exports,
    require(name) {
      if (name === "../shared/model-preview-file") return previewMessages;
      assert.equal(name, "@vben/locales");
      return { i18n };
    },
  });
  return { i18n, register: () => exports.registerPrintingErrorMessages(i18n) };
}

test("all printing errors render in Chinese while host and other plugins retain their messages", () => {
  const { i18n, register } = createMessages();
  register();
  for (const key of [
    "invalid",
    "denied",
    "not.found",
    "conflict",
    "database",
    "unavailable",
    "registration.required",
    "model.too.small",
    "payment.channel.conflict",
    "preview.too.large",
    "preview.busy",
  ]) {
    const message = i18n.global.t(`error.l3dp.${key}`);
    assert.match(message, /[\u4e00-\u9fff]/u);
    assert.ok(!message.includes("error.l3dp."));
  }
  assert.equal(i18n.global.t("error.host"), "宿主原错误");
  assert.equal(i18n.global.t("error.another.plugin"), "其他插件");
});

test("requests after a locale switch or bundle reload keep the single-language plugin readable", () => {
  const { i18n, register } = createMessages();
  register();
  i18n.global.locale.value = "en-US";
  register();
  assert.equal(
    i18n.global.t("error.l3dp.invalid"),
    "提交内容有误，请检查输入后重试",
  );
  i18n.global.setLocaleMessage("en-US", { error: { host: "Host error" } });
  register();
  register();
  assert.equal(
    i18n.global.t("error.l3dp.conflict"),
    "记录已更新或当前状态不允许此操作，请刷新后重试",
  );
  assert.equal(i18n.global.t("error.host"), "Host error");
});
