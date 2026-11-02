import {runToolWorker, ToolInputError} from '../../plugin-sdk/tools.mjs';
import {createRenderer} from './renderer.mjs';

export function handlers(render = createRenderer(typeof PLANTUML_RESOURCES === 'undefined' ? null : PLANTUML_RESOURCES)) {
  return {
    async preview_plantuml(args, {signal} = {}) {
      try {
        if (!args || typeof args !== 'object') throw new ToolInputError('Expected PlantUML arguments');
        const title = args.title ?? 'PlantUML';
        if (typeof title !== 'string' || [...title].length > 500) throw new ToolInputError('title must contain at most 500 characters');
        const {png, width, height} = await render(args.source, {dark: args.dark ?? false, width: args.width ?? 1600, signal});
        return {
          width, height,
          preview_output: {format: 'pages', pages: [{key: 'diagram', position: 0, title,
            notes: '', media_type: 'image/png', data_base64: png.toString('base64')}]},
        };
      } catch (error) {
        error.outcomeUnknown = false;
        throw error;
      }
    },
  };
}

if (process.env.SECRETARY_PLUGIN_ID) {
  runToolWorker({
    transport: {baseUrl: process.env.SECRETARY_PLUGIN_BASE_URL,
      pluginId: process.env.SECRETARY_PLUGIN_ID, secret: process.env.SECRETARY_PLUGIN_SECRET},
    handlers: handlers(),
    onError: error => console.error(JSON.stringify({event: 'PlantUML tool failed', error_type: error.name})),
  }).catch(() => {process.exitCode = 1;});
}
