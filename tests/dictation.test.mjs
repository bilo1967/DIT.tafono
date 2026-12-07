import assert from "node:assert/strict";
import test from "node:test";
import { createDictation, createInsertionQueue } from "../frontend/dictation.js";

test("buffers audio while loading, drains the recorder and accepts the last final", async t => {
  const microphone = {getTracks: () => [{stop() {}}]};
  const microphoneRequests = [];
  Object.defineProperty(globalThis, "navigator", {
    configurable: true,
    value: {mediaDevices: {getUserMedia: async ({audio}) => {
      microphoneRequests.push(audio.deviceId);
      if (audio.deviceId) throw new DOMException("Device disconnected", "OverconstrainedError");
      return microphone;
    }}}
  });
  let worklet;
  const node = () => ({connect: other => other, disconnect() {}});
  t.mock.method(globalThis, "setTimeout", () => 1);
  globalThis.AudioContext = class {
    destination = {};
    audioWorklet = {async addModule() {}};
    createGain() {return {...node(), gain: {value: 1}};}
    createMediaStreamSource() {return node();}
    async resume() {}
    async close() {}
  };
  globalThis.AudioWorkletNode = class {
    constructor() {worklet = this;}
    connect = node().connect;
    disconnect = node().disconnect;
    port = {postMessage: message => assert.equal(message, "flush")};
  };
  const writes = [];
  const statuses = [];
  const final = [];
  const partials = [];
  const endings = [];
  const stream = {
    bufferedAmount: 0,
    send: frame => writes.push([...new Uint8Array(frame)]),
    close() {}
  };
  const session = createDictation({
    openStream: () => stream,
    getCommands: () => [{t: "punto fermo", r: "."}],
    onStatus: message => statuses.push(message),
    onFinal: text => final.push(text),
    onPartial: text => partials.push(text),
    onLevel() {},
    onEnd: (error, text) => endings.push({error, text})
  });
  assert.equal(session.start("usb"), true);
  assert.equal(session.start(""), false);
  await new Promise(resolve => setImmediate(resolve));
  assert.deepEqual(microphoneRequests, [{exact: "usb"}, undefined]);
  worklet.port.onmessage({data: new Uint8Array([5, 6]).buffer});
  assert.deepEqual(writes, []);
  session.stop();
  worklet.port.onmessage({data: new Uint8Array([7, 8]).buffer});
  worklet.port.onmessage({data: "flushed"});

  function fromKroko(value) {
    stream.onmessage({data: new TextEncoder().encode(JSON.stringify(value))});
  }
  fromKroko({type: "ready"});
  assert.deepEqual(writes, [[5, 6], [7, 8], [1]]);
  fromKroko({type: "interim", text: "una pro"});
  assert.equal(partials.at(-1), "una pro");
  fromKroko({type: "final", text: "una prova punto fermo"});
  assert.equal(partials.at(-1), "");
  assert.deepEqual(final, ["Una prova."]);
  fromKroko({type: "done"});
  assert.deepEqual(endings, [{error: undefined, text: "Una prova."}]);
  assert.equal(session.busy, false);
  assert.ok(statuses.includes("Finishing…"));
});

test("incremental insertion writes only new text and flushes the final tail", async () => {
  const calls = [];
  let release;
  const first = new Promise(resolve => { release = resolve; });
  const queue = createInsertionQueue(async delta => {
    calls.push(delta);
    if (calls.length === 1) await first;
  });
  queue.update("In fondo al via", "In fondo al");
  await Promise.resolve();
  assert.deepEqual(calls, ["In fondo al"]);
  queue.update("In fondo al viale d'ingresso", "In fondo al viale");
  queue.update("In fondo al viale d'ingresso. Poi", "In fondo al viale d'ingresso");
  const done = queue.finish("In fondo al viale d'ingresso. Poi");
  release();
  assert.equal(await done, null);
  assert.equal(calls.join(""), "In fondo al viale d'ingresso. Poi");
  assert.equal(queue.written, calls.join(""));
});

test("unexpected revision never deletes or resends already committed text", async () => {
  const calls = [], errors = [];
  const queue = createInsertionQueue(async text => calls.push(text), error => errors.push(error));
  queue.update("Una frase finale", "Una frase");
  await Promise.resolve();
  await Promise.resolve();
  queue.update("Una storia nuova", "Una storia");
  assert.ok(await queue.finish("Una storia nuova"));
  assert.deepEqual(calls, ["Una frase"]);
  assert.equal(errors.length, 1);
});

test("a failed destination stops queued writes; ASR failure does not flush", async () => {
  const calls = [];
  const queue = createInsertionQueue(async text => { calls.push(text); throw new Error("focus lost"); });
  queue.update("Prima parte", "Prima");
  assert.ok(await queue.finish("Prima parte"));
  assert.equal(calls.length, 1);
  const stopped = createInsertionQueue(async text => calls.push(text));
  assert.equal(await stopped.finish("Not inserted", false), null);
  assert.equal(calls.length, 1);
});

test("modifier deferral retains unsent text and final flush retries it", async () => {
  const calls = [];
  const queue = createInsertionQueue(async (text, final) => {
    calls.push({text, final});
    return final;
  });
  queue.update("Una frase finale", "Una frase");
  await Promise.resolve();
  await Promise.resolve();
  assert.equal(queue.written, "");
  assert.equal(queue.deferred, true);
  // A deferred prefix was never written and can be revised safely.
  queue.update("Una storia nuova", "Una storia");
  assert.equal(await queue.finish("Una storia nuova"), null);
  assert.equal(queue.written, "Una storia nuova");
  assert.equal(queue.deferred, false);
  assert.deepEqual(calls.at(-1), {text: "Una storia nuova", final: true});
});

function manualTailTimer() {
  let next = 0;
  const timers = new Map();
  return {
    options: {
      setTimer(callback, delay) {
        assert.equal(delay, 1500);
        const id = ++next;
        timers.set(id, callback);
        return id;
      },
      clearTimer(id) { timers.delete(id); }
    },
    fire() {
      const current = [...timers.values()];
      timers.clear();
      current.forEach(callback => callback());
    },
    get size() { return timers.size; }
  };
}

test("a paused final releases the remaining word after 1500 ms without ending the session", async () => {
  const clock = manualTailTimer(), calls = [];
  const queue = createInsertionQueue(async (delta, final, prefix) => {
    calls.push({delta, final, prefix});
    return true;
  }, undefined, clock.options);
  queue.update("Una frase", "Una");
  await new Promise(resolve => setImmediate(resolve));
  assert.equal(queue.written, "Una");
  assert.equal(clock.size, 1);
  // Unchanged packets do not postpone the timer.
  queue.update("Una frase", "Una");
  assert.equal(clock.size, 1);
  clock.fire();
  await new Promise(resolve => setImmediate(resolve));
  assert.equal(queue.written, "Una frase");
  assert.equal(calls.at(-1).final, false);
  queue.update("Una frase. Poi continuo", "Una frase. Poi");
  assert.equal(await queue.finish("Una frase. Poi continuo"), null);
  assert.equal(calls.map(x => x.delta).join(""), "Una frase. Poi continuo");
  assert.equal(calls.at(-1).prefix, "Una frase. Poi continuo");
  assert.equal(clock.size, 0);
});

test("a newer final replaces the pending tail and timeout never emits trailing spaces", async () => {
  const clock = manualTailTimer(), calls = [];
  const queue = createInsertionQueue(async delta => { calls.push(delta); }, undefined, clock.options);
  queue.update("Una storia. Punto", "Una storia");
  await new Promise(resolve => setImmediate(resolve));
  queue.update("Una storia. ", "Una storia");
  clock.fire();
  await new Promise(resolve => setImmediate(resolve));
  assert.equal(calls.join(""), "Una storia.");
  queue.update("Una storia. Ricomincio", "Una storia.");
  await queue.finish("Una storia. Ricomincio");
  assert.equal(calls.join(""), "Una storia. Ricomincio");
});

test("timeout and stop during an in-flight write share a single cumulative pump", async () => {
  const clock = manualTailTimer(), calls = [];
  let release;
  const blocked = new Promise(resolve => { release = resolve; });
  const queue = createInsertionQueue(async (delta, final, prefix) => {
    calls.push({delta, final, prefix});
    if (calls.length === 1) await blocked;
    return true;
  }, undefined, clock.options);
  queue.update("Una frase", "Una");
  await Promise.resolve();
  clock.fire();
  const finished = queue.finish("Una frase");
  release();
  assert.equal(await finished, null);
  assert.deepEqual(calls.map(x => x.delta), ["Una", " frase"]);
  assert.equal(calls.at(-1).final, true);
  assert.equal(clock.size, 0);
  clock.fire();
  assert.equal(calls.length, 2);
});

test("a revision after a timed release cannot duplicate or delete external text", async () => {
  const clock = manualTailTimer(), calls = [], errors = [];
  const queue = createInsertionQueue(async delta => { calls.push(delta); }, error => errors.push(error), clock.options);
  queue.update("Una frase a", "Una frase");
  clock.fire();
  await new Promise(resolve => setImmediate(resolve));
  assert.equal(calls.join(""), "Una frase a");
  queue.update("Una frase\nsegue", "Una frase");
  assert.ok(await queue.finish("Una frase\nsegue"));
  assert.equal(calls.join(""), "Una frase a");
  assert.equal(errors.length, 1);
});
