// LAB ONLY: show already saved PNG bytes, without rendering the source again.
import {runToolWorker, ToolInputError} from '../../../../plugin-sdk/tools.mjs';

runToolWorker({
  transport: {baseUrl: process.env.SECRETARY_PLUGIN_BASE_URL,
    pluginId: process.env.SECRETARY_PLUGIN_ID, secret: process.env.SECRETARY_PLUGIN_SECRET},
  handlers: {
    async show_png(args, {workspace, binaryInputs, signal}) {
      signal?.throwIfAborted();
      const file = workspace?.input(args.file_id);
      const bytes = workspace ? await workspace.read(args.file_id)
        : Buffer.from(binaryInputs?.[args.file_id]?.data_base64 || '', 'base64');
      if ((file && file.media_type !== 'image/png') || bytes.length < 24 || bytes.length > 4 * 1024 * 1024
          || bytes.subarray(0, 8).toString('hex') !== '89504e470d0a1a0a') {
        throw new ToolInputError('Expected a saved PNG artifact, at most 4 MiB');
      }
      signal?.throwIfAborted();
      return {preview_output: {format: 'pages', pages: [{key: 'image', position: 0,
        title: args.title || 'Сохранённая диаграмма', notes: '', media_type: 'image/png',
        data_base64: bytes.toString('base64')}]}};
    },
  },
}).catch(() => {process.exitCode = 1;});
