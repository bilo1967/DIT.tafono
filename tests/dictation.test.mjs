import assert from "node:assert/strict";
import test from "node:test";
import { createDictation } from "../frontend/dictation.js";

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
