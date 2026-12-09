const $ = selector => document.querySelector(selector);
const $$ = selector => [...document.querySelectorAll(selector)];
const root = document.documentElement;
const native = location.hostname === "wails.localhost";
const requestedPanel = new URLSearchParams(location.search).get("panel");
const externalPanel = native && ["settings", "commands", "history"].includes(requestedPanel) ? requestedPanel : null;
const services = {
  window: "github.com/bilo1967/DIT.tafono/internal/desktop.WindowService.",
  models: "github.com/bilo1967/DIT.tafono/internal/kroko.ModelService.",
  config: "github.com/bilo1967/DIT.tafono/internal/config.ConfigService.",
  commands: "github.com/bilo1967/DIT.tafono/internal/config.VoiceCommandsService."
};
const palettes = {ocra: "Ochre", verde: "Green", blu: "Blue"};
const phrases = [
  ["Let’s put the key terms for Thursday’s seminar on one page and ", "share it with the group before class."],
  ["I went over the meeting notes. ", "We can send the summary by tomorrow morning."],
  ["Let’s pause between sentences during the rehearsal. ", "That will make the transcript easier to review."]
];
const initialCommands = [["punto fermo", "."], ["virgola", ","], ["a capo", "\n"]];
const commandEscapes = {n: "\n", t: "\t", "\\": "\\"};

function loadSetting(key, fallback) {
  try {
    return JSON.parse(localStorage.getItem("taf." + key)) ?? fallback;
  } catch {
    return fallback;
  }
}

function saveSetting(key, value) {
  try {
    localStorage.setItem("taf." + key, JSON.stringify(value));
  } catch {
    // The preview remains usable when storage is disabled.
  }
}

let runtime;
let layout = native ? "compact" : "full";
let held = false;
let latched = false;
let active = false;
let audio = null;
let generation = 0;
let phraseIndex = 0;
let lastText = native ? "" : phrases[0].join("");
let demo = !native && loadSetting("demo", true);
let modelCatalog = [];
let modelState = {revision: -1, selected: "", active: "", pending: "", installed: []};
let modelStatus = "";
const idleMicStatus = "Hold Ctrl+Win to dictate";
let micStatus = idleMicStatus;
let renderedModels = "";
let hasProKey = false;
let dictation;
let destination;
let revisionTransport;
let createRevisionTransport;
let sessionFinished = Promise.resolve();
let completeSession;
let insertionError = "";
let captureMode = "";
let historyNoticeTimer;
let historyNotice = false;
let inserting = false;
let capturePhase = "";
let captureText = "";
let captureLanguage = "";
let captureLevels = [0, 0, 0, 0, 0];
let queuedOverlay;
let overlaySending = false;
let overlayVisible = false;
let runEntries = [];
let device = loadSetting("device", "");
let meterGain = 4;
let commands = loadSetting("commands", initialCommands);
const defaultHotWords = {text: "", boost: 1.5, tokenization: "dynamic"};
let hotWords = loadSetting("hotwords", defaultHotWords);
let nextSegmentID = 4;
let historyVersion = 0;
let history = demo ? [
  {id: 3, text: lastText, time: "10:42"},
  {id: 2, text: "Let’s put the examples at the end of the handout.", time: "10:39"},
  {id: 1, text: "The preparation meeting starts at nine.", time: "10:37"}
] : [];
let openPanel;
let panelTrigger;
let noticeTimer;
let activityTimer;
let phraseTimer;

const meters = $$("[data-meter]").map(meter => Array.from({length: 24}, () => meter.appendChild(document.createElement("i"))));
const deviceSelect = $("#device");
const demoCheck = $("#demo-audio");
const modelLanguage = $("#kroko-language");
const proKey = $("#pro-key");
$("#demo-setting").hidden = native;
$("#kroko-settings").hidden = !native;

function modelName(entry) {
  return entry?.language || "";
}

async function modelAction(entry) {
  try {
    const action = modelState.pending === entry.id ? "Cancel" : "Select";
    await runtime.Call.ByName(services.models + action, entry.id);
    updateModelState(await runtime.Call.ByName(services.models + "State"));
  } catch (error) {
    showNotice(String(error.message || error));
  }
}

function updateModelControls() {
  proKey.placeholder = hasProKey ? "A key is saved" : "Enter your key";
  const list = $("#kroko-models");
  const language = modelLanguage.value;
  const signature = JSON.stringify([language, modelState.active, modelState.pending, modelState.phase, modelState.installed]);
  if (signature === renderedModels) return;
  renderedModels = signature;
  const focused = document.activeElement?.dataset.model;
  list.replaceChildren();
  for (const entry of modelCatalog.filter(item => item.language === language)) {
    const row = document.createElement("li");
    const title = document.createElement("span");
    title.className = "model-name";
    title.textContent = entry.label;
    if (entry.id === modelState.pending) {
      const spinner = document.createElement("span");
      spinner.className = "model-spinner";
      spinner.setAttribute("role", "status");
      spinner.setAttribute("aria-label", "Preparing " + entry.label);
      title.append(spinner);
    }
    const button = document.createElement("button");
    button.type = "button";
    button.className = "secondary";
    button.dataset.model = entry.id;
    const pending = entry.id === modelState.pending;
    const installed = modelState.installed.includes(entry.id);
    const active = entry.id === modelState.active;
    button.textContent = pending ? (modelState.phase === "cancelling" ? "Cancelling…" : "Cancel") :
      active ? "Active" : installed ? "Use" : "Download";
    button.disabled = active || Boolean(modelState.pending && !pending) || (pending && modelState.phase === "cancelling");
    button.setAttribute("aria-label", button.textContent + " " + entry.label);
    button.onclick = () => modelAction(entry);
    row.append(title, button);
    list.append(row);
    if (focused === entry.id && !button.disabled) button.focus();
  }
}

function updateModelState(state) {
  if (state.revision < modelState.revision) return;
  modelState = state;
  const pending = modelCatalog.find(entry => entry.id === state.pending);
  if (!modelLanguage.value && modelCatalog.length) {
    const current = modelCatalog.find(entry => entry.id === state.selected);
    modelLanguage.value = modelName(current) || modelCatalog[0].language;
  }
  const name = pending ? pending.language + " " + pending.label : "";
  const shortName = pending ? pending.language.slice(0, 3) + " " + pending.label.replace(/^Community\b/i, "Com").replace(/\s*[·–—-]\s*\d{3}\b.*$/, "") : "";
  const mb = n => Math.round(n / 1048576);
  modelStatus = "";
  if (state.phase === "downloading") {
    const amount = state.bytes > 0 ? " · " + mb(state.bytes) + (state.total > 0 ? "/" + mb(state.total) : "") + " MB" : "";
    modelStatus = "Downloading " + name + amount;
  } else if (state.phase === "loading") {
    modelStatus = "Loading " + shortName;
  } else if (state.phase === "cancelling") {
    modelStatus = "Cancelling download…";
  } else if (state.error) {
    modelStatus = state.active ? "" : state.error;
    if (!externalPanel) showNotice(state.error);
  }
  const error = $("#kroko-error");
  error.textContent = state.error;
  error.hidden = !state.error;
  renderStatus();
  updateModelControls();
}

async function connectModels(startup = false) {
  runtime.Events.On("taf:models", event => updateModelState(event.data));
  modelCatalog = await runtime.Call.ByName(services.models + "Catalog");
  for (const language of new Set(modelCatalog.map(entry => entry.language))) {
    modelLanguage.add(new Option(language, language));
  }
  modelLanguage.value = "";
  const action = startup ? "Startup" : "State";
  updateModelState(await runtime.Call.ByName(services.models + action));
}

function publishCaptureOverlay() {
  // Push-to-talk uses the floating preview. Click dictation has no preview,
  // except for a brief non-activating history-only notification.
  const phase = captureMode === "shortcut" ? capturePhase :
    historyNotice ? "history" : "";
  if (!runtime || externalPanel || (!phase && !overlayVisible)) return;
  overlayVisible = Boolean(phase);
  const footer = phase === "history" ? (capturePhase ? "Click mic to finish" : "Text available in Clipboard") :
    capturePhase === "transcribing" ? "Finishing dictation" :
    modelStatus || (micStatus === "Paused" ? "Paused" : "Release Ctrl+Win to insert");
  queuedOverlay = {
    phase, compact: layout === "compact", language: captureLanguage,
    text: phase === "history" ? insertionError : captureText,
    footer: insertionError && phase !== "history" ? insertionError : footer,
    palette: root.dataset.palette, levels: [...captureLevels]
  };
  if (!overlaySending) void sendCaptureOverlay();
}

async function sendCaptureOverlay() {
  overlaySending = true;
  while (queuedOverlay) {
    const snapshot = queuedOverlay;
    queuedOverlay = null;
    try {
      await runtime.Call.ByName(services.window + "UpdateCaptureOverlay", snapshot);
    } catch (error) {
      console.error("Capture overlay:", error);
    }
  }
  overlaySending = false;
}

function endCaptureOverlay() {
  capturePhase = "";
  publishCaptureOverlay();
}

function markInsertionLost(error) {
  if (insertionError) return;
  console.error("Dictation insertion:", error);
  const detail = error?.message || String(error);
  insertionError = captureMode === "mouse" && /original (destination lost focus|target no longer has focus)/i.test(detail)
    ? "Destination lost focus: dictation is continuing in the app"
    : "Insertion stopped: " + detail;
  showNotice(insertionError);
  if (captureMode === "mouse" && capturePhase) {
    historyNotice = true;
    clearTimeout(historyNoticeTimer);
    historyNoticeTimer = setTimeout(() => {
      historyNotice = false;
      publishCaptureOverlay();
    }, 4000);
  }
  publishCaptureOverlay();
}

// The same already-formatted snapshot feeds the overlay, expanded view and
// native writer. No separate partial concatenation or retention is applied.
function showDictationText(text = "", provisional = false) {
  captureText = text;
  lastText = text.split(/\n{2,}/).at(-1);
  showText(lastText || (provisional ? "" : "Ready to dictate."), "", provisional);
  publishCaptureOverlay();
  if (captureMode === "mouse" && !insertionError) revisionTransport?.update(text);
}

function receiveDictation(text) {
  const paragraphs = text.split(/\n{2,}/);
  let changed = false;
  paragraphs.forEach((paragraph, index) => {
    const value = paragraph.trim();
    if (!value) return;
    if (runEntries[index] === undefined) {
      const id = nextSegmentID++;
      runEntries[index] = id;
      history.unshift({id, text: value, time: timestamp()});
      if (history.length > 50) history.pop();
      changed = true;
    } else {
      const entry = history.find(item => item.id === runEntries[index]);
      if (entry && entry.text !== value) {
        entry.text = value;
        changed = true;
      }
    }
  });
  if (changed) historyChanged();
}

function showNotice(message) {
  const box = $("#notice");
  clearTimeout(noticeTimer);
  box.textContent = message;
  box.hidden = false;
  noticeTimer = setTimeout(() => { box.hidden = true; }, 2500);
}

function showText(final, partial = "", pending = false) {
  $("#final-text").textContent = final;
  $("#partial-text").textContent = partial;
  $("#cursor").hidden = !pending;
  const scroll = $(".paper-inner");
  scroll.scrollTop = scroll.scrollHeight;
}

function applyPalette(choice) {
  if (!Object.hasOwn(palettes, choice)) choice = "ocra";
  root.dataset.palette = choice;
  $$("button[data-palette]").forEach(button => button.setAttribute("aria-pressed", String(button.dataset.palette === choice)));
  if (!native) saveSetting("palette", choice);
  publishCaptureOverlay();
}

function displayLayout() {
  $("#compact").hidden = layout !== "compact";
  $("#full").hidden = layout !== "full";
  root.dataset.layout = layout;
}

async function changeLayout(next, voice = false) {
  if (next === layout) return;
  const previous = layout;
  closePanel(false);
  layout = next;
  displayLayout();
  try {
    if (runtime) await runtime.Call.ByName(services.window + "SetCompact", next === "compact");
    publishCaptureOverlay();
    if (!voice && (!native || next === "full"))
      (next === "compact" ? $("#compact [data-layout]") : $("#full [data-layout]")).focus({preventScroll: true});
  } catch {
    layout = previous;
    displayLayout();
    showNotice("Could not resize the window.");
  }
}

function pulse(level, elapsed) {
  const displayLevel = Math.min(1, level * meterGain);
  if (capturePhase === "listening") {
    captureLevels = [...captureLevels.slice(1), displayLevel];
    publishCaptureOverlay();
  }
  meters.forEach(bars => bars.forEach((bar, i) => {
    const shaped = displayLevel * (0.25 + 0.75 * Math.abs(Math.sin(i * 0.61 + elapsed * 8)));
    const lit = shaped > 0.04;
    const height = lit ? 7 + Math.round(17 * shaped) : 3;
    bar.style.setProperty("--h", height + "px");
    bar.classList.toggle("on", lit);
  }));
}

function renderStatus() {
  $$("[data-status]").forEach(element => {
    element.textContent = modelStatus || micStatus;
    element.title = element.textContent;
  });
  publishCaptureOverlay();
}

function displayStatus(label) {
  micStatus = label;
  renderStatus();
}

function updateMicControls() {
  const label = active ? "Stop dictation" : "Start dictation";
  $$("[data-mic]").forEach(button => {
    button.setAttribute("aria-pressed", String(active));
    button.setAttribute("aria-label", label);
    button.title = label;
  });
  displayStatus(active ? "Listening" : idleMicStatus);
}

function timestamp() {
  return new Intl.DateTimeFormat("en-GB", {hour: "2-digit", minute: "2-digit"}).format(new Date());
}

function renderHistory() {
  $("#history-count").textContent = history.length;
  const list = $("#segments");
  list.replaceChildren();
  $("#clear-history").disabled = history.length === 0;
  $("#copy-history").disabled = history.length === 0;
  if (!history.length) {
    const li = document.createElement("li");
    li.textContent = "No captured segments.";
    li.className = "empty";
    list.append(li);
    return;
  }

  for (const segment of history) {
    const item = document.createElement("li");
    const content = document.createElement("div");
    const time = document.createElement("time");
    time.textContent = segment.time;
    const text = document.createElement("p");
    text.textContent = segment.text;
    content.append(time, text);

    const copy = document.createElement("button");
    copy.type = "button";
    copy.className = "icon";
    copy.title = "Copy segment";
    copy.setAttribute("aria-label", "Copy segment at " + segment.time);
    copy.innerHTML = '<svg aria-hidden="true"><use href="#i-copy"/></svg>';
    copy.onclick = async () => {
      try {
        if (runtime) await runtime.Call.ByName(services.window + "Copy", segment.text);
        else await navigator.clipboard.writeText(segment.text);
        copy.querySelector("use").setAttribute("href", "#i-check");
        setTimeout(() => copy.querySelector("use").setAttribute("href", "#i-copy"), 1300);
        showNotice("Segment copied");
      } catch {
        showNotice("Could not copy the segment.");
      }
    };
    const remove = document.createElement("button");
    remove.type = "button";
    remove.className = "icon danger";
    remove.title = "Delete segment";
    remove.setAttribute("aria-label", "Delete segment at " + segment.time);
    remove.innerHTML = '<svg aria-hidden="true"><use href="#i-trash"/></svg>';
    remove.onclick = async () => {
      const index = history.findIndex(entry => entry.id === segment.id);
      if (await submitPanelChange("delete", segment.id)) {
        const buttons = list.querySelectorAll("button.danger");
        (buttons[Math.min(index, buttons.length - 1)] || $("#history [data-dismiss]")).focus();
      }
    };
    item.append(content, copy, remove);
    list.append(item);
  }
}

function beginDemo() {
  const parts = phrases[phraseIndex++ % phrases.length];
  const started = performance.now();
  showText(parts[0], "", true);
  activityTimer = setInterval(() => {
    const elapsed = (performance.now() - started) / 1000;
    pulse(0.3 + 0.6 * Math.abs(Math.sin(elapsed * 3.2) * Math.cos(elapsed * 8.3)), elapsed);
  }, 65);
  const words = parts[1].trim().split(" ");
  let visibleWords = 0;
  phraseTimer = setInterval(() => {
    visibleWords = Math.min(visibleWords + 2, words.length);
    showText(parts[0], words.slice(0, visibleWords).join(" "), true);
    if (visibleWords === words.length) clearInterval(phraseTimer);
  }, 450);
  return () => {
    if (performance.now() - started >= 180) {
      lastText = parts.join("");
      history.unshift({id: nextSegmentID++, text: lastText, time: timestamp()});
      if (history.length > 50) history.pop();
      historyChanged();
    }
  };
}

async function loadDevices(requestAccess = false) {
  const media = navigator.mediaDevices;
  if (!media?.enumerateDevices) return;
  let devices = await media.enumerateDevices();
  const hasNamedMicrophone = devices.some(input => input.kind === "audioinput" &&
    input.label && input.deviceId && !["default", "communications"].includes(input.deviceId));
  if (requestAccess && !hasNamedMicrophone) {
    let stream;
    try {
      // WebView2 can hide individual microphones until this document accesses audio.
      stream = await media.getUserMedia({audio: true});
      devices = await media.enumerateDevices();
    } catch {
      // Keep the initial list if Windows denies access or no microphone is available.
    } finally {
      stream?.getTracks().forEach(track => track.stop());
    }
  }
  deviceSelect.length = 1;
  for (const input of devices.filter(input => input.kind === "audioinput" && input.deviceId && input.deviceId !== "default")) {
    deviceSelect.add(new Option(input.label || "Microphone " + deviceSelect.length, input.deviceId));
  }
  deviceSelect.value = [...deviceSelect.options].some(option => option.value === device) ? device : "";
}

async function beginMicrophone(id) {
  let stream;
  let context;
  try {
    const selected = deviceSelect.value;
    stream = await navigator.mediaDevices.getUserMedia({audio: selected ? {deviceId: {exact: selected}} : true});
    if (id !== generation) {
      stream.getTracks().forEach(track => track.stop());
      return;
    }
    context = new AudioContext();
    const meter = context.createAnalyser();
    meter.fftSize = 512;
    const silent = context.createGain();
    silent.gain.value = 0;
    context.createMediaStreamSource(stream).connect(meter).connect(silent).connect(context.destination);
    await context.resume();
    if (id !== generation) {
      stream.getTracks().forEach(track => track.stop());
      await context.close();
      return;
    }
    audio = {stream, context};
    const samples = new Float32Array(meter.fftSize);
    const started = performance.now();
    activityTimer = setInterval(() => {
      meter.getFloatTimeDomainData(samples);
      let energy = 0;
      for (const sample of samples) energy += sample * sample;
      pulse(Math.min(1, Math.sqrt(energy / samples.length) * 7), (performance.now() - started) / 1000);
    }, 65);
    loadDevices().catch(() => {});
  } catch {
    stream?.getTracks().forEach(track => track.stop());
    if (context && context.state !== "closed") context.close().catch(() => {});
    if (id !== generation) return;
    held = false;
    latched = false;
    syncMic();
    displayStatus("Microphone unavailable");
    showNotice("Could not access the microphone.");
  }
}

let completeDemo;
function syncMic() {
  const next = held || latched;
  if (next === active) return;
  if (native) {
    if (next && (!dictation || dictation.busy || inserting || panelTrigger)) {
      held = latched = false;
      showNotice(dictation ? "Please wait for the current dictation to finish." : "Kroko is unavailable.");
      return;
    }
    active = next;
    updateMicControls();
    if (active) {
      sessionFinished = new Promise(resolve => { completeSession = resolve; });
      insertionError = "";
      captureMode = held && !latched ? "shortcut" : "mouse";
      clearTimeout(historyNoticeTimer);
      historyNotice = false;
      publishCaptureOverlay();
      destination = revisionTransport = null;
      capturePhase = "listening";
      if (captureMode === "mouse") {
        destination = runtime.Call.ByName(services.window + "CaptureDestination")
          .then(id => ({id}), error => ({error}));
        const target = destination;
        revisionTransport = createRevisionTransport(async (text, final) => {
          const {id, error} = await target;
          if (error || id === null || id === undefined) throw error || Error("No saved destination.");
          return await runtime.Call.ByName(services.window + "ReviseDictation", id, text, final);
        }, markInsertionLost);
      }
      captureText = "";
      captureLevels = [0, 0, 0, 0, 0];
      captureLanguage = modelName(modelCatalog.find(entry => entry.id === (modelState.active || modelState.selected)));
      runEntries = [];
      lastText = "";
      showDictationText();
      dictation.start(device);
    } else {
      capturePhase = "transcribing";
      captureLevels = [0, 0, 0, 0, 0];
      publishCaptureOverlay();
      dictation.stop();
    }
    return;
  }
  active = next;
  const id = ++generation;
  updateMicControls();
  if (active) {
    if (demo) completeDemo = beginDemo();
    else void beginMicrophone(id);
    return;
  }
  clearInterval(activityTimer);
  clearInterval(phraseTimer);
  pulse(0, 0);
  completeDemo?.();
  completeDemo = undefined;
  if (audio) {
    audio.stream.getTracks().forEach(track => track.stop());
    audio.context.close().catch(() => {});
    audio = null;
  }
  showText(demo ? lastText : "Ready to dictate.");
}

function addCommandRow(phrase = "", output = "") {
  const row = document.createElement("div");
  row.className = "command-row";
  row.innerHTML = '<input aria-label="Spoken phrase" required><input aria-label="Replacement" aria-describedby="command-help" required><button type="button" class="icon" aria-label="Remove command" title="Remove command"><svg><use href="#i-close"/></svg></button>';
  const [spoken, replacement] = row.querySelectorAll("input");
  spoken.value = phrase;
  replacement.value = output.replaceAll("\\", "\\\\").replaceAll("\n", "\\n").replaceAll("\t", "\\t");
  row.querySelector("button").onclick = () => row.remove();
  $("#command-rows").append(row);
  return spoken;
}

function historyChanged() {
  renderHistory();
  if (externalPanel) return;
  historyVersion++;
  if (runtime && panelTrigger?.dataset.panel === "history") {
    const snapshot = JSON.stringify({history, historyVersion});
    void runtime.Call.ByName(services.window + "PanelHistory", snapshot).catch(console.error);
  }
}

function applyPanelChange(action, value) {
  switch (action) {
    case "palette":
      applyPalette(value);
      break;
    case "commands":
      commands = value;
      if (!native) saveSetting("commands", commands);
      break;
    case "delete":
    case "clear":
      history = action === "clear" ? [] : history.filter(segment => segment.id !== value);
      historyChanged();
      break;
    case "demo":
      latched = held = false;
      syncMic();
      demo = value;
      demoCheck.checked = demo;
      saveSetting("demo", demo);
      $("#sample-mark").hidden = !demo;
      showText(demo ? lastText : "Ready to dictate.");
      break;
    case "device": {
      device = value;
      if (!native) saveSetting("device", device);
      deviceSelect.value = value;
      if (active && !demo && !native) {
        const previousLatch = latched;
        const previousHold = held;
        latched = held = false;
        syncMic();
        latched = previousLatch;
        held = previousHold;
        syncMic();
      }
      break;
    }
  }
}

async function submitPanelChange(action, value) {
  if (externalPanel) {
    try {
      if (action === "palette" || action === "device") {
        await runtime.Call.ByName(services.config + "SavePreference", action, value);
      } else if (action === "commands") {
        const items = value.map(([t, r]) => ({t, r}));
        await runtime.Call.ByName(services.commands + "Save", items);
      }
      await runtime.Call.ByName(services.window + "PanelChange", JSON.stringify({action, value}));
    } catch (error) {
      showNotice(String(error.message || error));
      return false;
    }
  }
  applyPanelChange(action, value);
  return true;
}

const commandTabs = $$(".command-tabs [role=tab]");
const hotWordsRows = $("#hotwords-rows");
const hotWordsBoost = $("#hotwords-boost");
const hotWordsBoostValue = $("#hotwords-boost-value");
const hotWordsTokenization = $("#hotwords-tokenization");
let hotWordsRevision = -1;

// Match the shared tokenizer's case-sensitive, NFC phrase keys.
function hotWordKey(text) {
  return String(text).trim().normalize("NFC").replace(/\p{White_Space}+/gu, " ").trim();
}

function addHotWordRow(phrase = "", specific) {
  const row = document.createElement("div");
  row.className = "hotwords-row";
  const input = document.createElement("input");
  input.type = "text";
  input.value = phrase;
  input.placeholder = "Name, acronym or phrase";
  input.setAttribute("aria-label", "Hot word");
  const bias = document.createElement("input");
  bias.type = "number";
  bias.min = "-5";
  bias.max = "5";
  bias.step = "any";
  bias.value = specific === undefined ? "" : String(specific);
  bias.placeholder = "Global";
  bias.setAttribute("aria-label", "Individual bias");
  bias.title = "Empty: global; positive: favor; negative: penalize; zero: disable.";
  const nextRow = event => {
    if (event.key !== "Enter" || event.isComposing || event.keyCode === 229) return;
    event.preventDefault();
    if (input.value.trim() && !event.repeat) addHotWordRow().focus();
  };
  input.onkeydown = bias.onkeydown = nextRow;
  const remove = document.createElement("button");
  remove.type = "button";
  remove.className = "icon";
  remove.setAttribute("aria-label", "Remove hot word");
  remove.textContent = "×";
  remove.onclick = () => row.remove();
  row.append(input, bias, remove);
  hotWordsRows.append(row);
  return input;
}

function prepareHotWords(value) {
  hotWordsRows.replaceChildren();
  hotWordsBoost.value = String(value.boost);
  hotWordsBoostValue.value = hotWordsBoost.value;
  hotWordsTokenization.value = value.tokenization || "dynamic";
  for (const phrase of String(value.text || "").split(/\r\n?|\n/).map(x => x.trim()).filter(Boolean)) {
    const key = hotWordKey(phrase);
    addHotWordRow(phrase, Object.hasOwn(value.biases || {}, key) ? value.biases[key] : undefined);
  }
}

// Blank and explicit zero have different meanings in the shared decoder.
function readHotWords() {
  const text = [];
  const biases = new Map();
  const seen = new Map();
  for (const row of hotWordsRows.children) {
    const [input, bias] = row.querySelectorAll("input");
    const phrase = input.value.trim(), key = hotWordKey(phrase), raw = bias.value.trim();
    const specific = raw === "" ? undefined : Number(raw);
    if (bias.validity.badInput || (specific !== undefined && (!Number.isFinite(specific) || Math.abs(specific) > 5)))
      throw new Error("Individual biases must be between -5 and 5.");
    if (!phrase) {
      if (specific !== undefined) throw new Error("Enter a phrase for the individual bias.");
      continue;
    }
    if (seen.has(key) && seen.get(key) !== specific) throw new Error("Conflicting biases for " + phrase + ".");
    if (seen.has(key)) continue;
    seen.set(key, specific);
    text.push(phrase);
    if (specific !== undefined) biases.set(key, specific);
  }
  const value = {text: text.join("\n"), boost: hotWordsBoost.valueAsNumber, tokenization: hotWordsTokenization.value};
  if (!(value.boost >= 0.1 && value.boost <= 5)) throw new Error("Choose a global bias between 0.1 and 5.");
  if (biases.size) value.biases = Object.fromEntries(biases);
  return value;
}

function comparableHotWords(value) {
  const biases = Object.entries(value.biases || {}).sort(([a], [b]) => a.localeCompare(b));
  return JSON.stringify([value.text, value.boost, value.tokenization || "dynamic", biases]);
}

hotWordsBoost.oninput = () => { hotWordsBoostValue.value = hotWordsBoost.value; };
$("#add-hotword").onclick = () => addHotWordRow().focus();
$("#clear-hotwords").onclick = () => hotWordsRows.replaceChildren();

function renderHotWordsStatus(state) {
  if (state.revision < hotWordsRevision) return;
  hotWordsRevision = state.revision;
  const status = state.hotWords || {};
  const box = $("#hotwords-status");
  const entries = status.entries || [];
  box.hidden = false;
  const messages = [];
  if (state.pending) messages.push("Preparing model…");
  else if (state.error) messages.push(state.error);
  if (status.model) {
    messages.push(status.model + (status.vocabularySize ? ` · ${status.vocabularySize} tokens` : ""));
    if (status.mode === "loaded") {
      messages.push(`${entries.filter(entry => !entry.error && !entry.disabled).length} of ${entries.length} entries loaded (${status.loaded} token sequences).`);
    } else if (status.mode === "error") {
      messages.push("Hot words could not be loaded.");
    } else if (status.mode === "unconfirmed") {
      messages.push("The decoder did not confirm the hot words.");
    } else if (status.mode === "off") {
      messages.push("No hot words configured.");
    }
  } else if (!state.pending && !state.error) {
    messages.push("No active model.");
  }
  if (status.tokenization) messages.push("Tokenization: " + status.tokenization + ".");
  if (status.vocabularyWarning) messages.push(status.vocabularyWarning);
  if (status.error) messages.push(status.error);
  $("#hotwords-report").textContent = messages.join(" ");
  $("#hotwords-results").replaceChildren(...entries.map(entry => {
    const item = document.createElement("li");
    const detail = entry.disabled ? "Disabled (bias 0)" : `Bias ${entry.score} · ${entry.error || (entry.sequences || []).join(" / ")}`;
    item.textContent = `${entry.line}. ${entry.phrase} · ${detail}${entry.tokenization === "dynamic-fallback" ? " · Dynamic fallback" : ""}`;
    return item;
  }));
}

function selectCommandTab(tab) {
  for (const candidate of commandTabs) {
    const active = candidate === tab;
    candidate.setAttribute("aria-selected", String(active));
    candidate.tabIndex = active ? 0 : -1;
    document.getElementById(candidate.getAttribute("aria-controls")).hidden = !active;
  }
}

for (const tab of commandTabs) {
  tab.onclick = () => selectCommandTab(tab);
  tab.onkeydown = event => {
    if (!["ArrowLeft", "ArrowRight", "Home", "End"].includes(event.key)) return;
    event.preventDefault();
    const enabled = commandTabs.filter(candidate => !candidate.disabled);
    const next = event.key === "Home" ? enabled[0] :
      event.key === "End" ? enabled.at(-1) : enabled.find(candidate => candidate !== tab) || tab;
    selectCommandTab(next);
    next.focus();
  };
}

function preparePanel(dialog) {
  if (dialog.id === "commands") {
    $("#command-rows").replaceChildren();
    commands.forEach(([phrase, output]) => addCommandRow(phrase, output));
    prepareHotWords(hotWords || defaultHotWords);
    commandTabs[1].disabled = hotWords === null;
    selectCommandTab(commandTabs[0]);
  }
  if (dialog.id === "settings") {
    loadDevices(externalPanel === "settings").catch(() => {});
    updateModelControls();
  }
  dialog.append($("#notice"));
}

function resetPanelTrigger(restoreFocus = true) {
  if (!panelTrigger) return;
  panelTrigger.setAttribute("aria-expanded", "false");
  if (restoreFocus && (!native || layout !== "compact")) panelTrigger.focus();
  panelTrigger = null;
}

function closePanel(restoreFocus = true) {
  if (externalPanel) {
    void runtime.Call.ByName(services.window + "ClosePanel").catch(() => showNotice("Could not close the window."));
    return;
  }
  if (!openPanel) return;
  document.body.append($("#notice"));
  openPanel.close();
  openPanel = null;
  resetPanelTrigger(restoreFocus);
}

async function showPanel(trigger) {
  if (panelTrigger) return;
  panelTrigger = trigger;
  trigger.setAttribute("aria-expanded", "true");
  const name = trigger.dataset.panel;
  if (native) {
    try {
      if (active || dictation?.busy || inserting) {
        held = latched = false;
        syncMic();
        await sessionFinished;
      }
      const state = JSON.stringify({palette: root.dataset.palette, demo, device, commands, history, historyVersion});
      await runtime.Call.ByName(services.window + "OpenPanel", name, state);
    } catch (error) {
      console.error(error);
      resetPanelTrigger();
      showNotice("Could not open the window.");
    }
    return;
  }
  openPanel = $("#" + name);
  preparePanel(openPanel);
  openPanel.showModal();
  openPanel.querySelector("[data-dismiss]").focus();
}

let voiceStopRelease = null;
let voiceLayoutQueue = Promise.resolve();

function handleVoiceAction(action) {
  switch (action) {
    case "%PAUSE%": if (active) displayStatus("Paused"); break;
    case "%RESUME%": if (active) displayStatus("Listening"); break;
    case "%MINIMIZE%":
    case "%MAXIMIZE%":
      voiceLayoutQueue = voiceLayoutQueue.then(() => changeLayout(action === "%MINIMIZE%" ? "compact" : "full", true));
      break;
    case "%STOP%":
      if (!active) break;
      if (captureMode === "shortcut" && !destination) {
        // Stop audio now, but keep the normal release-time destination.
        destination = new Promise(resolve => { voiceStopRelease = resolve; });
      }
      held = latched = false;
      syncMic();
      break;
  }
}

function setHeld(value, releaseWindow) {
  if (native && !value && voiceStopRelease) {
    const resolve = voiceStopRelease;
    voiceStopRelease = null;
    resolve(runtime.Call.ByName(services.window + "CaptureReleasedDestination", releaseWindow || 0)
      .then(id => ({id}), error => ({error})));
    return;
  }
  if (native && value && panelTrigger) return;
  if (native && !value && active && captureMode === "shortcut" && !destination) {
    // Capture the window reported by the keyboard hook at release, before
    // stopping and draining the recognizer. Never select the startup window.
    destination = runtime.Call.ByName(services.window + "CaptureReleasedDestination", releaseWindow || 0)
      .then(id => ({id}), error => ({error}));
  }
  if (!value) latched = false;
  held = value;
  syncMic();
  publishCaptureOverlay();
}

$$("[data-palettes]").forEach(group => {
  for (const [choice, name] of Object.entries(palettes)) {
    const button = document.createElement("button");
    button.type = "button";
    button.dataset.palette = choice;
    button.textContent = name;
    button.onclick = () => submitPanelChange("palette", choice);
    group.append(button);
  }
});
$$("[data-layout]").forEach(button => button.onclick = () => changeLayout(button.dataset.layout));
$$("[data-mic]").forEach(button => button.onclick = () => {
  if (native && active && captureMode === "shortcut") return;
  latched = !active;
  if (active) held = false;
  syncMic();
});
$$("[data-panel]").forEach(button => {
  button.setAttribute("aria-haspopup", "dialog");
  if (!native) button.setAttribute("aria-controls", button.dataset.panel);
  button.setAttribute("aria-expanded", "false");
  button.onclick = () => showPanel(button);
});
$$("[data-dismiss]").forEach(button => button.onclick = () => closePanel());
$$("[data-quit]").forEach(button => button.onclick = async () => {
  if (runtime) {
    try { await runtime.Call.ByName(services.window + "Quit"); }
    catch { showNotice("Could not close the window."); }
    return;
  }
  held = false;
  latched = false;
  syncMic();
  closePanel(false);
  $("#shell").hidden = true;
  $("#reopen").hidden = false;
  $("#reopen").focus();
});
$("#reopen").onclick = () => {
  $("#shell").hidden = false;
  $("#reopen").hidden = true;
};
$("#add-command").onclick = () => addCommandRow().focus();
$("#command-form").onsubmit = async event => {
  event.preventDefault();
  const invalidCommand = $("#command-rows input:invalid");
  if (invalidCommand) {
    selectCommandTab(commandTabs[0]);
    invalidCommand.reportValidity();
    return;
  }
  const rows = $$(".command-row").map(row => {
    const [spoken, replacement] = row.querySelectorAll("input");
    const output = replacement.value.replace(/\\([nt\\])/g, (_, key) => commandEscapes[key]);
    return [spoken.value, output];
  });
  let editedHotWords;
  try {
    if (hotWords) editedHotWords = readHotWords();
  } catch (error) {
    selectCommandTab(commandTabs[1]);
    showNotice(String(error.message || error));
    return;
  }
  const commandsChanged = JSON.stringify(rows) !== JSON.stringify(commands);
  const save = event.submitter || $("#command-form button[type=submit]");
  save.disabled = true;
  try {
    if (hotWords && comparableHotWords(editedHotWords) !== comparableHotWords(hotWords)) {
      if (externalPanel) {
        await runtime.Call.ByName(services.config + "SaveHotWords", editedHotWords);
        await runtime.Call.ByName(services.models + "ReloadHotWords");
      } else saveSetting("hotwords", editedHotWords);
      hotWords = editedHotWords;
    }
    if (commandsChanged && !await submitPanelChange("commands", rows)) return;
    closePanel();
  } catch (error) {
    selectCommandTab(commandTabs[1]);
    showNotice(String(error.message || error));
  } finally {
    save.disabled = false;
  }
};
$("#copy-history").onclick = async () => {
  // History is displayed newest first; export the text in chronological order.
  const text = [...history].reverse().map(segment => segment.text).join("\n\n");
  if (!text) return;
  try {
    if (runtime) await runtime.Call.ByName(services.window + "Copy", text);
    else await navigator.clipboard.writeText(text);
    showNotice("All segments copied");
  } catch {
    showNotice("Could not copy the segments.");
  }
};
$("#clear-history").onclick = async () => {
  if (await submitPanelChange("clear", null)) $("#history [data-dismiss]").focus();
};
demoCheck.onchange = async () => {
  if (!await submitPanelChange("demo", demoCheck.checked)) demoCheck.checked = demo;
};
$("#refresh-devices").onclick = async () => {
  const button = $("#refresh-devices");
  button.disabled = true;
  try {
    await loadDevices(true);
  } catch {
    showNotice("Could not refresh audio devices.");
  } finally {
    button.disabled = false;
  }
};
deviceSelect.onchange = async () => {
  if (!await submitPanelChange("device", deviceSelect.value)) deviceSelect.value = device;
};
modelLanguage.onchange = updateModelControls;
$("#pro-key-form").onsubmit = async event => {
  event.preventDefault();
  const status = $("#pro-key-status");
  const key = proKey.value.trim();
  if (!key) {
    status.classList.add("error");
    status.textContent = "Enter your Kroko Pro key.";
    status.hidden = false;
    return;
  }
  const save = event.currentTarget.querySelector("button");
  save.disabled = true;
  status.hidden = true;
  try {
    await runtime.Call.ByName(services.config + "SaveProKey", key);
    proKey.value = "";
    hasProKey = true;
    updateModelControls();
    status.classList.remove("error");
    status.textContent = "Kroko Pro key saved.";
  } catch (error) {
    status.classList.add("error");
    status.textContent = String(error.message || error);
  } finally {
    status.hidden = false;
    save.disabled = false;
  }
};
document.addEventListener("keydown", event => {
  if (event.key === "Escape" && (openPanel || externalPanel)) {
    event.preventDefault();
    closePanel();
  }
  if (!native && !openPanel && !$("#shell").hidden && event.ctrlKey && event.key === "Meta" && !event.repeat) setHeld(true);
});
if (!native) {
  document.body.classList.add("browser");
  $(".preview-tools").hidden = false;
  document.addEventListener("keyup", event => {
    if (held && (!event.ctrlKey || !event.metaKey)) setHeld(false);
  });
  window.addEventListener("blur", () => { if (held) setHeld(false); });
}
if (externalPanel) {
  document.body.classList.add("external-panel");
  $("#shell").hidden = true;
  const dialog = $("#" + externalPanel);
  try {
    runtime = await import("/wails/runtime.js");
    const state = JSON.parse(await runtime.Call.ByName(services.window + "PanelState"));
    ({demo, device, commands, history, historyVersion} = state);
    if (externalPanel === "commands") {
      hotWords = await runtime.Call.ByName(services.config + "LoadHotWords").catch(() => null);
      runtime.Events.On("taf:models", event => renderHotWordsStatus(event.data));
      runtime.Call.ByName(services.models + "State").then(renderHotWordsStatus).catch(() => {});
    }
    if (externalPanel === "settings") {
      hasProKey = await runtime.Call.ByName(services.config + "HasProKey").catch(() => false);
      await connectModels();
      const build = await runtime.Call.ByName(services.window + "BuildNumber").catch(() => "");
      if (build) {
        const label = $("#settings-build");
        label.textContent = "Build " + build;
        label.hidden = false;
      }
    }
    applyPalette(state.palette);
    demoCheck.checked = demo;
    renderHistory();
    preparePanel(dialog);
    dialog.show();
    if (externalPanel === "commands" && hotWords === null) showNotice("Could not load hot words.");
    dialog.querySelector("[data-dismiss]").focus();
    if (externalPanel === "history") {
      runtime.Events.On("taf:panel-history", event => {
        const snapshot = JSON.parse(event.data);
        if (snapshot.historyVersion < historyVersion) return;
        ({history, historyVersion} = snapshot);
        renderHistory();
      });
    }
  } catch (error) {
    console.error(error);
    dialog.show();
    showNotice("Could not load the dialog.");
  }
} else {
  applyPalette(loadSetting("palette", "ocra"));
  displayLayout();
  renderHistory();
  demoCheck.checked = demo;
  $("#sample-mark").hidden = !demo;
  showText(demo ? lastText : "Ready to dictate.");
  if (!native) loadDevices().catch(() => {});
  if (native) {
    try {
      runtime = await import("/wails/runtime.js");
      const dictationModule = await import("./dictation.js");
      const {createDictation} = dictationModule;
      createRevisionTransport = dictationModule.createRevisionTransport;
      dictation = createDictation({
        openStream: () => runtime.Stream("kroko-audio"),
        getCommands: () => commands.map(([t, r]) => ({t, r})),
        onStatus: displayStatus,
        onReady: language => {
          captureLanguage = language || captureLanguage;
          publishCaptureOverlay();
        },
        onAction: handleVoiceAction,
        onFinal: receiveDictation,
        onSnapshot: showDictationText,
        onLevel: pulse,
        onEnd: async (error, text) => {
          inserting = true;
          held = latched = active = false;
          updateMicControls();
          const target = destination;
          const transport = revisionTransport;
          const mode = captureMode;
          const complete = completeSession;
          destination = revisionTransport = completeSession = null;
          try {
            if (error) receiveDictation(text);
            if (mode === "shortcut") {
              // No partial result is sent to the destination in this mode.
              // Use the original one-shot injector exactly once, on release.
              if (!error && text) {
                const result = await target;
                if (!result || result.error || result.id === null || result.id === undefined)
                  throw result?.error || Error("No release destination.");
                await runtime.Call.ByName(services.window + "InsertReleasedDictation", result.id, text);
              }
            } else {
              // The click path only revises the acknowledged snapshot.
              await transport?.finish(text, !error && !insertionError);
            }
          } catch (insertError) {
            markInsertionLost(insertError);
          } finally {
            try {
              const result = await target;
              if (result?.id !== null && result?.id !== undefined)
                await runtime.Call.ByName(services.window + "ReleaseDestination", result.id);
            } catch (releaseError) {
              console.error("Release destination:", releaseError);
            }
            inserting = false;
            endCaptureOverlay();
            captureMode = "";
            complete?.();
          }
          if (error) {
            displayStatus(error);
            showNotice(error);
          } else if (insertionError) {
            displayStatus("Insertion stopped");
            showNotice(insertionError);
          }
        }
      });
      const config = await Promise.allSettled([
        runtime.Call.ByName(services.config + "LoadPreferences"),
        runtime.Call.ByName(services.commands + "Load")
      ]);
      if (config[0].status === "fulfilled") {
        applyPalette(config[0].value.palette);
        device = config[0].value.microphone;
        const gain = config[0].value.meterGain;
        if (Number.isFinite(gain) && gain > 0) meterGain = gain;
      }
      if (config[1].status === "fulfilled") commands = config[1].value.map(({t, r}) => [t, r]);
      if (config.some(result => result.status === "rejected")) showNotice("Some portable settings could not be loaded.");
      runtime.Events.On("taf:hotkey", event => {
        const signal = event.data;
        if (typeof signal?.pressed === "boolean") setHeld(signal.pressed, signal.window);
      });
      runtime.Events.On("taf:hotkey-error", () => showNotice("Global shortcut is unavailable."));
      runtime.Events.On("taf:panel-change", event => {
        const {action, value} = JSON.parse(event.data);
        applyPanelChange(action, value);
      });
      runtime.Events.On("taf:panel-closed", () => resetPanelTrigger());
      await connectModels(true);
      await runtime.Call.ByName(services.window + "SetCompact", true);
    } catch (error) {
      console.error(error);
      showNotice("Window controls are unavailable.");
    }
  }
}
