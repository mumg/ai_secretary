<script setup>
import { computed } from "vue";
import { BaseEdge, EdgeLabelRenderer } from "@vue-flow/core";
import { getEdgeRenderData } from "./n8n/getEdgeRenderData";
const props = defineProps([
  "id",
  "sourceX",
  "sourceY",
  "targetX",
  "targetY",
  "sourcePosition",
  "targetPosition",
  "data",
  "selected",
]);
const render = computed(() => getEdgeRenderData(props));
</script>
<template>
  <BaseEdge
    v-for="(segment, index) in render.segments"
    :key="index"
    :id="`${id}-${index}`"
    :path="segment[0]"
    :marker-end="
      index === render.segments.length - 1 ? 'url(#workflow-arrow)' : undefined
    "
    :class="{ traversed: data?.traversed, selected }"
  />
  <EdgeLabelRenderer v-if="data?.label"
    ><span
      class="edge-label"
      :style="{
        transform: `translate(-50%,-50%) translate(${render.labelPosition[0]}px,${render.labelPosition[1]}px)`,
      }"
      >{{ data.label }}</span
    ></EdgeLabelRenderer
  >
</template>
