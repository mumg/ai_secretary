import { createSignedTransport, withComponentCancellation } from './index.mjs';
import { createFileWorkspace } from './workspace.mjs';

// Explicitly opt in only for validation messages safe to show to the caller.
// Unexpected provider/library exceptions keep the generic, non-disclosing error.
export class ToolInputError extends Error {
  constructor(message) {
    super(String(message).replace(/[\x00-\x1f\x7f]/g, ' ').slice(0, 800));
    this.name = 'ToolInputError';
    this.outcomeUnknown = false;
  }
}

// Uses the same durable lease protocol as workflow components. Completion is
// retried with the same lease/result, never by rerunning a handler.
export async function runToolWorker({ transport, handlers, signal, onError = () => {}, pollMs = 1000 }) {
  const claim = createSignedTransport({ ...transport, resource: 'workflowComponentClaim', maxAttempts: 1 });
  const complete = createSignedTransport({ ...transport, resource: 'workflowComponentComplete', maxAttempts: 3 });
  let pending = null;
  while (!signal?.aborted) {
    let step = pending?.step;
    try {
      if (!step) ({ step } = await claim({}));
      if (step) {
        const id = step.component.slice(step.component.indexOf(':') + 1);
        const handler = handlers[id];
        let completion = pending?.completion;
        if (!completion) {
        if (!handler) completion = { error: 'Tool handler unavailable', outcome_unknown: false };
        else if (step.mode !== 'live') completion = { error: 'External tool cannot execute in simulation', outcome_unknown: false };
        else {
          try {
            completion = await withComponentCancellation(step, transport, signal, async stepSignal => {
              const workspace = step.workspace ? createFileWorkspace(step.workspace, stepSignal) : null;
              const result = await handler(step.parameters, { operationId: step.operation_id, stepId: step.id, leaseToken: step.lease_token, binaryInputs: step.binary_inputs, workspace, signal: stepSignal });
              stepSignal?.throwIfAborted();
              if (!result || typeof result !== 'object' || Array.isArray(result)) throw new TypeError('Tool result must be an object');
              if (step.file_transport === 'binary') {
                const {binary_output, preview_output, file_output, ...value} = result;
                const file = workspace && binary_output ? await workspace.writeOutput(binary_output.bytes || Buffer.from(binary_output.data_base64, 'base64')) : file_output;
                return {result: value, outputs: [0], ...(file ? {file_output:file} : binary_output ? {binary_output} : {}), ...(preview_output ? {preview_output} : {})};
              }
              return { output: { ...step.input, context: { ...step.input.context, tool_result: result } }, outputs: [0] };
            });
          } catch (error) {
            completion = { error: error instanceof ToolInputError ? `Invalid tool input: ${error.message}` : 'Tool execution failed; inspect the provider before repeating an external action', outcome_unknown: error?.outcomeUnknown !== false };
            onError(error);
          }
        }
        }
        pending = {step, completion};
        try {
          await complete({ step_id: step.id, lease_token: step.lease_token, ...completion });
          pending = null;
        } catch(error) {
          // A rejected result must become a visible operation failure rather
          // than leave the chat waiting for lease expiry and repeat generation.
          if ([400, 403, 404, 410, 413, 415, 422, 507].includes(error.status) && !completion.error) {
            pending.completion = {error:`Core rejected the tool result (HTTP ${error.status}): ${String(error.message).slice(0,500)}`,outcome_unknown:step.file_transport !== 'binary'};
            await complete({step_id:step.id,lease_token:step.lease_token,...pending.completion});
            pending = null;
            onError(error);
          } else {if(error.status === 409) pending = null; throw error;}
        }
      }
    } catch (error) { onError(error); }
    await new Promise(resolve => {
      if (signal?.aborted) return resolve();
      const done = () => { clearTimeout(timer); signal?.removeEventListener('abort', done); resolve(); };
      const timer = setTimeout(done, pollMs); signal?.addEventListener('abort', done, { once: true });
    });
  }
}
