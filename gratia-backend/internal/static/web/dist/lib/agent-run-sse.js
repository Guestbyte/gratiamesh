/** Shared SSE consumer for POST /api/v1/agents/{id}/run?stream=1 (tokens + event: step). */
(function (global) {
  'use strict';

  function sseTextPayload(payload) {
    try {
      const v = JSON.parse(payload);
      if (typeof v === 'string') return v;
    } catch (_e) { /* raw */ }
    return payload;
  }

  function activitySteps(m) {
    if (!m) return [];
    return m.steps || m.executionSteps || [];
  }

  function progressStyle(s, fallback) {
    if (s && s.style) return s.style;
    return fallback === 'timeline' ? 'timeline' : 'chat_bubbles';
  }

  function isProgressBubble(s, fallback) {
    return !!(s && s.kind === 'progress' && progressStyle(s, fallback) === 'chat_bubbles');
  }

  function progressBubbles(m, fallback) {
    return activitySteps(m).filter((step) => isProgressBubble(step, fallback));
  }

  function timelineSteps(m, fallback) {
    return activitySteps(m).filter((step) => !isProgressBubble(step, fallback));
  }

  function applyActivityStep(msg, payload) {
    let step;
    try {
      step = JSON.parse(payload);
    } catch (_e) {
      return msg;
    }
    if (!step || !step.label) return msg;
    const steps = (msg.steps || msg.executionSteps || []).slice();
    const id = step.id || String(step.seq != null ? step.seq : steps.length);
    const idx = steps.findIndex((s) => (s.id || String(s.seq)) === id);
    if (idx >= 0) steps.splice(idx, 1, step);
    else steps.push(step);
    return Object.assign({}, msg, { steps: steps });
  }

  /**
   * @returns {Promise<string>} accumulated assistant text
   */
  async function consumeAgentRunSSE(res, handlers) {
    const onDelta = handlers && handlers.onDelta;
    const onStep = handlers && handlers.onStep;
    const signal = handlers && handlers.signal;
    if (!res.body) return '';

    const reader = res.body.getReader();
    const decoder = new TextDecoder();
    let sseBuf = '';
    let acc = '';
    let sseEvent = '';
    let done = false;

    while (!done && !(signal && signal.aborted)) {
      const { value, done: d } = await reader.read();
      done = d;
      if (value) {
        sseBuf += decoder.decode(value, { stream: !done });
        const lines = sseBuf.split('\n');
        sseBuf = lines.pop() || '';
        for (let line of lines) {
          if (line.endsWith('\r')) line = line.slice(0, -1);
          if (line.startsWith('event: ')) {
            sseEvent = line.slice(7).trim();
            continue;
          }
          if (!line.startsWith('data: ')) continue;
          const payload = line.slice(6);
          if (payload === '[DONE]') {
            done = true;
            break;
          }
          if (sseEvent === 'error') {
            throw new Error(sseTextPayload(payload));
          }
          if (sseEvent === 'step') {
            if (onStep) onStep(payload);
            sseEvent = '';
            continue;
          }
          const piece = sseTextPayload(payload);
          acc += piece;
          if (onDelta) onDelta(piece);
          sseEvent = '';
        }
      }
    }
    return acc;
  }

  global.gmAgentRunSSE = {
    sseTextPayload: sseTextPayload,
    activitySteps: activitySteps,
    progressBubbles: progressBubbles,
    timelineSteps: timelineSteps,
    applyActivityStep: applyActivityStep,
    consumeAgentRunSSE: consumeAgentRunSSE,
  };
})(typeof window !== 'undefined' ? window : globalThis);
