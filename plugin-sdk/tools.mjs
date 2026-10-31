import { createSignedTransport } from './index.mjs';

// Uses the same durable lease protocol as workflow components. Completion is
// retried with the same lease/result, never by rerunning a handler.
export async function runToolWorker({ transport, handlers, signal, onError = () => {}, pollMs = 1000 }) {
  const claim = createSignedTransport({ ...transport, resource: 'workflowComponentClaim', maxAttempts: 1 });
  const complete = createSignedTransport({ ...transport, resource: 'workflowComponentComplete', maxAttempts: 3 });
  while (!signal?.aborted) {
    let step;
    try {
      ({ step } = await claim({}));
      if (step) {
        const id = step.component.slice(step.component.indexOf(':') + 1);
        const handler = handlers[id];
        let completion;
        if (!handler) completion = { error: 'Tool handler unavailable', outcome_unknown: false };
        else if (step.mode !== 'live') completion = { error: 'External tool cannot execute in simulation', outcome_unknown: false };
        else {
          try {
            const result = await handler(step.parameters, { operationId: step.operation_id, stepId: step.id, leaseToken: step.lease_token, binaryInputs: step.binary_inputs, signal });
            if (!result || typeof result !== 'object' || Array.isArray(result)) throw new TypeError('Tool result must be an object');
            if (step.file_transport === 'binary') {
              const {binary_output, preview_output, ...value} = result;
              completion = {result: value, outputs: [0], ...(binary_output ? {binary_output} : {}), ...(preview_output ? {preview_output} : {})};
            } else completion = { output: { ...step.input, context: { ...step.input.context, tool_result: result } }, outputs: [0] };
          } catch (error) {
            completion = { error: 'Tool execution failed; inspect the provider before repeating an external action', outcome_unknown: error?.outcomeUnknown !== false };
            onError(error);
          }
        }
        await complete({ step_id: step.id, lease_token: step.lease_token, ...completion });
      }
    } catch (error) { onError(error); }
    await new Promise(resolve => {
      if (signal?.aborted) return resolve();
      const done = () => { clearTimeout(timer); signal?.removeEventListener('abort', done); resolve(); };
      const timer = setTimeout(done, pollMs); signal?.addEventListener('abort', done, { once: true });
    });
  }
}
