<script setup>
// Adapted from n8n CanvasNodeDefault.vue; see NOTICE.md and LICENSE.md.
import {computed,ref} from 'vue';
import {Handle,Position} from '@vue-flow/core';
const props=defineProps(['id','data','selected']);
const failedIcon=ref(false);
const classes=computed(()=>({node:true,selected:props.selected,success:props.data.state==='COMPLETED',error:props.data.state==='FAILED',running:props.data.state==='RUNNING',waiting:props.data.state?.startsWith('WAITING'),skipped:props.data.state==='SKIPPED',trigger:props.data.component==='core.trigger'}));
</script>
<template>
 <div :class="classes" :title="data.error||data.label">
  <Handle v-if="data.component!=='core.trigger'" type="target" :position="Position.Left" />
  <img v-if="data.icon&&!failedIcon" :src="data.icon" alt="" @error="failedIcon=true"><span v-else class="wf-fallback-icon">◇</span>
  <span class="node-name">{{data.label}}</span><small>{{data.stateLabel||data.subtitle}}</small>
  <template v-for="(output,index) in data.outputs" :key="index">
   <Handle type="source" :id="String(index)" :position="Position.Right" :style="{top:`${(index+1)/(data.outputs.length+1)*100}%`}" />
   <span v-if="data.outputs.length>1" class="port-label" :style="{top:`${(index+1)/(data.outputs.length+1)*100}%`}">{{output}}</span>
  </template>
 </div>
</template>
