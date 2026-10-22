import { createApp } from "vue";
import Editor from "./Editor.vue";
import "@vue-flow/core/dist/style.css";
import "@vue-flow/core/dist/theme-default.css";
import "@vue-flow/controls/dist/style.css";
import "./style.css";
const host = document.getElementById("workflow-editor");
if (host) createApp(Editor).mount(host);
