// Mount the customer app directly; the host administration layout is not loaded.
import { createApp } from "vue";

import "ant-design-vue/dist/reset.css";
import App from "./App.vue";

createApp(App).mount("#app");
