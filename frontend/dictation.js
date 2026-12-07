import { createKrokoAssembler } from "./kroko-assembler.js";

const endFrame = new Uint8Array([1]).buffer;
const maxPendingFrames = 1200; // 120 seconds of 16 kHz mono PCM.
const decoder = new TextDecoder();

function downloadStatus(packet) {
  const model = String(packet.model).includes("Pro") ? packet.model : packet.model + "-L";
  switch (packet.phase) {
    case "start": return "Downloading Kroko " + model + "…";
    case "progress": return "Downloading Kroko " + model + " · " + Math.round(packet.bytes / 1048576) + " MB";
    case "starting":
    case "initializing":
    case "waiting": return "Starting local Kroko Pro…";
    default: return "Loading Kroko " + model + "…";
  }
}

// Audio capture and decoding start together so the beginning of a dictation can
// be buffered while the model loads. The decoder owns the authoritative finals.
export function createDictation({openStream, getCommands, onStatus, onReady = () => {}, onFinal, onPartial, onLevel, onEnd}) {
  let session;

  function closeAudio(current) {
    clearTimeout(current.flushTimer);
    current.source?.disconnect();
    current.worklet?.disconnect();
    current.mute?.disconnect();
    current.microphone?.getTracks().forEach(track => track.stop());
    current.context?.close().catch(() => {});
    current.microphone = current.context = current.worklet = current.source = current.mute = null;
  }

  function finish(current, error) {
    if (session !== current) return;
    session = null;
    clearTimeout(current.drainTimer);
    clearTimeout(current.finishTimer);
    closeAudio(current);
    current.stream?.close();
    onLevel(0, 0);
    onPartial("");
    onEnd(error, current.assembler.text);
  }

  function drain(current) {
    if (session !== current || !current.ready || current.sentEnd) return;
    clearTimeout(current.drainTimer);
    try {
      while (current.frames.length && current.stream.bufferedAmount < 256000) {
        current.stream.send(current.frames.shift());
      }
      if (current.frames.length) {
        current.drainTimer = setTimeout(() => drain(current), 40);
      } else if (current.stopping && current.flushed) {
        current.sentEnd = true;
        current.stream.send(endFrame);
        current.finishTimer = setTimeout(() => finish(current, "Kroko timed out while finishing."), 12000);
      }
    } catch (error) {
      finish(current, error.message);
    }
  }

  function audioFlushed(current) {
    if (session !== current || current.flushed) return;
    current.flushed = true;
    closeAudio(current);
    drain(current);
  }

  function acceptAudio(current, frame) {
    if (session !== current || current.flushed) return;
    if (frame === "flushed") {
      audioFlushed(current);
      return;
    }
    const samples = new Int16Array(frame);
    let sum = 0;
    for (const sample of samples) sum += (sample / 32768) ** 2;
    if (samples.length) {
      onLevel(Math.min(1, Math.sqrt(sum / samples.length) * 7), (performance.now() - current.started) / 1000);
    }
    if (current.frames.length >= maxPendingFrames) {
      finish(current, "The model took too long to start. Try again after the download finishes.");
      return;
    }
    current.frames.push(frame);
    drain(current);
  }

  async function capture(current, device) {
    try {
      const audio = {echoCancellation: false, noiseSuppression: false, autoGainControl: false};
      const media = navigator.mediaDevices;
      let microphone;
      try {
        microphone = await media.getUserMedia({
          audio: device ? {...audio, deviceId: {exact: device}} : audio
        });
      } catch (error) {
        if (session !== current || current.stopping) return;
        if (!device || !["OverconstrainedError", "NotFoundError"].includes(error.name)) throw error;
        microphone = await media.getUserMedia({audio});
      }
      if (session !== current || current.stopping) {
        microphone.getTracks().forEach(track => track.stop());
        return;
      }
      current.microphone = microphone;
      const context = current.context = new AudioContext();
      await context.audioWorklet.addModule("./kroko-worklet.js");
      if (session !== current || current.stopping) return;
      const worklet = current.worklet = new AudioWorkletNode(context, "kroko-audio", {outputChannelCount: [1]});
      current.mute = context.createGain();
      current.mute.gain.value = 0;
      worklet.port.onmessage = event => acceptAudio(current, event.data);
      current.source = context.createMediaStreamSource(microphone);
      current.source.connect(worklet).connect(current.mute).connect(context.destination);
      await context.resume();
      if (session !== current || current.stopping) return;
      current.capturing = true;
      if (current.ready) onStatus("Listening");
    } catch (error) {
      if (!current.stopping) finish(current, "Microphone: " + error.message);
    }
  }

  function start(device) {
    if (session) return false;
    const commands = getCommands();
    const current = session = {assembler: createKrokoAssembler(() => commands), frames: [], started: performance.now()};
    onStatus("Loading Kroko…");
    try {
      const stream = current.stream = openStream();
      stream.onmessage = event => {
        if (session !== current) return;
        let packet;
        try { packet = JSON.parse(decoder.decode(event.data)); } catch { return; }
        switch (packet.type) {
          case "error":
            finish(current, packet.message);
            break;
          case "download":
            onStatus(downloadStatus(packet));
            break;
          case "ready":
            current.ready = true;
            onReady(packet.language);
            onStatus(current.stopping ? "Finishing…" : current.capturing ? "Listening" : "Starting microphone…");
            drain(current);
            break;
          case "interim":
            onPartial(packet.text);
            break;
          case "final":
            current.assembler.push(packet.tokenText || packet.text);
            onFinal(current.assembler.text, current.assembler.stable);
            onPartial("");
            break;
          case "done":
            finish(current);
            break;
        }
      };
      stream.onerror = () => finish(current, "The Kroko connection was interrupted.");
      stream.onclose = () => finish(current, "The Kroko stream closed before it finished.");
      void capture(current, device);
      return true;
    } catch (error) {
      finish(current, error.message);
      return false;
    }
  }

  function stop() {
    const current = session;
    if (!current || current.stopping) return;
    current.stopping = true;
    if (!current.worklet) {
      finish(current);
      return;
    }
    onStatus("Finishing…");
    current.microphone?.getTracks().forEach(track => track.stop());
    current.worklet.port.postMessage("flush");
    current.flushTimer = setTimeout(() => audioFlushed(current), 250);
  }

  return {start, stop, get busy() { return Boolean(session); }};
}

// Serialize appends to an external application. Only the unsent suffix is
// inserted, and an unexpected revision or failed insertion stops further
// writes. The full transcript remains available in the application's history.
export function createInsertionQueue(write, onError = () => {}) {
  let wanted = "";
  let written = "";
  let inFlight = "";
  let pending = Promise.resolve();
  let failure = null;
  let deferred = false;

  function fail(error) {
    if (failure) return;
    failure = error instanceof Error ? error : new Error(String(error));
    onError(failure);
  }

  function schedule(full, prefix, final) {
    if (failure) return;
    // Unsent text may be revised, particularly after a deferred modifier
    // check. Only the committed and in-flight prefixes are protected.
    if (!full.startsWith(written) || !full.startsWith(inFlight) || !full.startsWith(prefix)) {
      fail(new Error("The recognizer revised text already sent to the destination."));
      return;
    }
    const protectedPrefix = inFlight.length > written.length ? inFlight : written;
    wanted = prefix.length > protectedPrefix.length ? prefix : protectedPrefix;
    pending = pending.then(async () => {
      if (failure || wanted === written) return;
      const next = wanted;
      inFlight = next;
      try {
        const accepted = await write(next.slice(written.length), final);
        if (accepted === false) {
          if (final) throw new Error("The final text could not be inserted.");
          deferred = true;
        } else {
          deferred = false;
          written = next;
        }
      } finally {
        inFlight = "";
      }
    }).catch(fail);
  }

  function update(full, prefix) { schedule(full, prefix, false); }

  async function finish(full, flush = true) {
    if (flush) schedule(full, full, true);
    await pending;
    return failure;
  }

  return {update, finish, get written() { return written; }, get deferred() { return deferred; }};
}
