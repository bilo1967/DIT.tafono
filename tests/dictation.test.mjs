import assert from "node:assert/strict";
import test from "node:test";
import { createDictation, createRevisionTransport } from "../frontend/dictation.js";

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
  const snapshots = [];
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
    onSnapshot: (text, provisional) => snapshots.push({text, provisional}),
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
  assert.deepEqual(snapshots.at(-1), {text: "Una pro", provisional: true});
  fromKroko({type: "final", text: "una prova punto fermo"});
  assert.deepEqual(snapshots.at(-1), {text: "Una prova.", provisional: false});
  assert.deepEqual(final, ["Una prova."]);
  fromKroko({type: "done"});
  assert.deepEqual(endings, [{error: undefined, text: "Una prova."}]);
  assert.equal(session.busy, false);
  assert.deepEqual(snapshots.at(-1), {text: "Una prova.", provisional: false});
  // Consecutive sessions must start with an empty assembler.
  assert.equal(session.start(""), true);
  fromKroko({type: "interim", text: "nuova"});
  assert.deepEqual(snapshots.at(-1), {text:"Nuova", provisional:true});
  fromKroko({type:"final", text:"nuova prova"});
  fromKroko({type:"done"});
  assert.equal(endings.at(-1).text,"Nuova prova");
  assert.ok(statuses.includes("Finishing…"));
});

test("cumulative revision transport coalesces while a write is in flight", async () => {
  const calls = [];
  let release;
  const blocked = new Promise(resolve => { release = resolve; });
  const transport = createRevisionTransport(async (text, final) => {
    calls.push({text,final});
    if (calls.length === 1) await blocked;
    return true;
  });
  transport.update("Oggi par");
  await Promise.resolve();
  transport.update("Oggi parliamo di informatica");
  transport.update("Oggi parleremo");
  const done=transport.finish("Oggi parleremo di informatica.");
  release();
  assert.equal(await done,null);
  assert.deepEqual(calls,[
    {text:"Oggi par",final:false},
    {text:"Oggi parleremo di informatica.",final:true}
  ]);
});

test("revisions include shorter and empty snapshots, and repeat safely across sessions", async () => {
  for (let i=0;i<3;i++) {
    const calls=[];
    const transport=createRevisionTransport(async (text,final)=>{calls.push({text,final});return true;});
    for (const text of ["Una parola","Una","", "Un'altra parola"]) {
      transport.update(text);
      await new Promise(resolve=>setImmediate(resolve));
    }
    await transport.finish("Un'altra parola.");
    assert.deepEqual(calls.map(x=>x.text),["Una parola","Una","","Un'altra parola","Un'altra parola."]);
  }
});

test("deferred modifier check retries on final and never on an uncertain error",async()=>{
  const calls=[];
  const transport=createRevisionTransport(async (text,final)=>{calls.push({text,final});return final;});
  transport.update("Una parola");
  await new Promise(resolve=>setImmediate(resolve));
  assert.equal(await transport.finish("Una frase"),null);
  assert.deepEqual(calls,[{text:"Una parola",final:false},{text:"Una frase",final:true}]);
  let attempts=0,errors=0;
  const failed=createRevisionTransport(async()=>{attempts++;throw Error("partial SendInput");},()=>errors++);
  failed.update("Una");
  await new Promise(resolve=>setImmediate(resolve));
  assert.ok(await failed.finish("Una frase"));
  assert.equal(attempts,1);
  assert.equal(errors,1);
});
