const $ = selector => document.querySelector(selector);
const $$ = selector => [...document.querySelectorAll(selector)];
const root = document.documentElement;
const native = location.hostname === "wails.localhost";
const palettes = {ocra: "Ocra", verde: "Verde", blu: "Blu"};
const phrases = [
  ["Per il seminario di giovedì, prepariamo una scheda con i termini principali e ", "condividiamola con il gruppo prima della lezione."],
  ["Ho riletto gli appunti della riunione. ", "Possiamo inviare il riepilogo entro domani mattina."],
  ["Durante la prova, lasciamo qualche secondo tra una frase e l’altra. ", "Così sarà più facile rivedere la trascrizione."]
];
const initialCommands = [["punto fermo", "."], ["virgola", ","], ["a capo", "\\n"]];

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
let lastText = phrases[0].join("");
let demo = loadSetting("demo", true);
let device = loadSetting("device", "");
let commands = loadSetting("commands", initialCommands);
let history = demo ? [
  {text: lastText, time: "10:42"},
  {text: "Aggiungiamo gli esempi alla fine della scheda.", time: "10:39"},
  {text: "La riunione di preparazione è fissata per le nove.", time: "10:37"}
] : [];
let openPanel;
let panelTrigger;
let noticeTimer;
let activityTimer;
let phraseTimer;

const bars = $$("[data-meter]").map(meter => Array.from({length: 24}, () => meter.appendChild(document.createElement("i"))));
const deviceSelect = $("#device");
const demoCheck = $("#demo-audio");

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
  saveSetting("palette", choice);
}

function displayLayout() {
  $("#compact").hidden = layout !== "compact";
  $("#full").hidden = layout !== "full";
  root.dataset.layout = layout;
}

async function changeLayout(next) {
  if (next === layout) return;
  const previous = layout;
  closePanel(false);
  layout = next;
  displayLayout();
  try {
    if (runtime) await runtime.Call.ByName("main.WindowService.SetCompact", next === "compact");
    (next === "compact" ? $("#compact [data-layout]") : $("#full [data-layout]")).focus({preventScroll: true});
  } catch {
    layout = previous;
    displayLayout();
    showNotice("Impossibile cambiare formato della finestra.");
  }
}

function pulse(level, elapsed) {
  bars.forEach(group => group.forEach((bar, i) => {
    const shaped = level * (0.25 + 0.75 * Math.abs(Math.sin(i * 0.61 + elapsed * 8)));
    const height = 3 + Math.round(13 * shaped);
    bar.style.setProperty("--h", height + "px");
    bar.classList.toggle("on", height > 4);
  }));
}

function displayStatus(label) {
  $$("[data-status]").forEach(element => { element.textContent = label; });
}

function updateMicControls() {
  const label = active ? "Spegni microfono" : "Attiva microfono";
  $$("[data-mic]").forEach(button => {
    button.setAttribute("aria-pressed", String(active));
    button.setAttribute("aria-label", label);
    button.title = label;
  });
  displayStatus(active ? "In ascolto" : "Microfono spento");
}

function timestamp() {
  return new Intl.DateTimeFormat("it-IT", {hour: "2-digit", minute: "2-digit"}).format(new Date());
}

function renderHistory() {
  $("#history-count").textContent = history.length;
  const list = $("#segments");
  list.replaceChildren();
  if (!history.length) {
    const li = document.createElement("li");
    li.textContent = "Nessun segmento acquisito.";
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
    copy.title = "Copia segmento";
    copy.setAttribute("aria-label", "Copia segmento delle " + segment.time);
    copy.innerHTML = '<svg aria-hidden="true"><use href="#i-copy"/></svg>';
    copy.onclick = async () => {
      try {
        if (runtime) await runtime.Call.ByName("main.WindowService.Copy", segment.text);
        else await navigator.clipboard.writeText(segment.text);
        copy.querySelector("use").setAttribute("href", "#i-check");
        setTimeout(() => copy.querySelector("use").setAttribute("href", "#i-copy"), 1300);
        showNotice("Segmento copiato");
      } catch {
        showNotice("Impossibile copiare il segmento.");
      }
    };
    item.append(content, copy);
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
      history.unshift({text: lastText, time: timestamp()});
      if (history.length > 50) history.pop();
      renderHistory();
    }
  };
}

async function loadDevices() {
  if (!navigator.mediaDevices?.enumerateDevices) return;
  const devices = await navigator.mediaDevices.enumerateDevices();
  deviceSelect.length = 1;
  for (const input of devices.filter(input => input.kind === "audioinput" && input.deviceId && input.deviceId !== "default")) {
    deviceSelect.add(new Option(input.label || "Microfono " + deviceSelect.length, input.deviceId));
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
    displayStatus("Microfono non disponibile");
    showNotice("Impossibile accedere al microfono.");
  }
}

let completeDemo;
function syncMic() {
  const next = held || latched;
  if (next === active) return;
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
  showText(demo ? lastText : "In attesa di dettatura.");
}

function addCommandRow(phrase = "", output = "") {
  const row = document.createElement("div");
  row.className = "command-row";
  row.innerHTML = '<input aria-label="Frase pronunciata" required><input aria-label="Testo da inserire" required><button type="button" class="icon" aria-label="Rimuovi comando" title="Rimuovi comando"><svg><use href="#i-close"/></svg></button>';
  const [spoken, replacement] = row.querySelectorAll("input");
  spoken.value = phrase;
  replacement.value = output;
  row.querySelector("button").onclick = () => row.remove();
  $("#command-rows").append(row);
  return spoken;
}

function closePanel(restoreFocus = true) {
  if (!openPanel) return;
  openPanel.close();
  panelTrigger.setAttribute("aria-expanded", "false");
  if (restoreFocus) panelTrigger.focus();
  openPanel = null;
  panelTrigger = null;
}

function showPanel(trigger) {
  const dialog = $("#" + trigger.dataset.panel);
  const wasOpen = openPanel === dialog;
  closePanel(false);
  if (wasOpen) return;
  if (dialog.id === "commands") {
    $("#command-rows").replaceChildren();
    commands.forEach(([phrase, output]) => addCommandRow(phrase, output));
  }
  if (dialog.id === "settings") loadDevices().catch(() => {});
  openPanel = dialog;
  panelTrigger = trigger;
  trigger.setAttribute("aria-expanded", "true");
  dialog.show();
  dialog.querySelector("[data-dismiss]").focus();
}

function setHeld(value) {
  held = value;
  syncMic();
}

$$("[data-palettes]").forEach(group => {
  for (const [choice, name] of Object.entries(palettes)) {
    const button = document.createElement("button");
    button.type = "button";
    button.dataset.palette = choice;
    button.textContent = name;
    button.onclick = () => applyPalette(choice);
    group.append(button);
  }
});
$$("[data-layout]").forEach(button => button.onclick = () => changeLayout(button.dataset.layout));
$$("[data-mic]").forEach(button => button.onclick = () => {
  latched = !active;
  syncMic();
});
$$("[data-panel]").forEach(button => {
  button.setAttribute("aria-controls", button.dataset.panel);
  button.setAttribute("aria-expanded", "false");
  button.onclick = () => showPanel(button);
});
$$("[data-dismiss]").forEach(button => button.onclick = () => closePanel());
$$("[data-quit]").forEach(button => button.onclick = async () => {
  if (runtime) {
    try { await runtime.Call.ByName("main.WindowService.Quit"); }
    catch { showNotice("Impossibile chiudere la finestra."); }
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
$("#command-form").onsubmit = event => {
  event.preventDefault();
  commands = $$(".command-row").map(row => [...row.querySelectorAll("input")].map(input => input.value));
  saveSetting("commands", commands);
  closePanel();
};
demoCheck.checked = demo;
demoCheck.onchange = () => {
  latched = false;
  held = false;
  syncMic();
  demo = demoCheck.checked;
  saveSetting("demo", demo);
  $("#sample-mark").hidden = !demo;
  showText(demo ? lastText : "In attesa di dettatura.");
};
deviceSelect.onchange = () => {
  device = deviceSelect.value;
  saveSetting("device", device);
  if (active && !demo) {
    const previousLatch = latched;
    const previousHold = held;
    latched = held = false;
    syncMic();
    latched = previousLatch;
    held = previousHold;
    syncMic();
  }
};
document.addEventListener("keydown", event => {
  if (event.key === "Escape" && openPanel) closePanel();
  if (!native && !$("#shell").hidden && event.ctrlKey && event.key === "Meta" && !event.repeat) setHeld(true);
});
if (!native) {
  document.body.classList.add("browser");
  $(".preview-tools").hidden = false;
  document.addEventListener("keyup", event => {
    if (held && (!event.ctrlKey || !event.metaKey)) setHeld(false);
  });
  window.addEventListener("blur", () => { if (held) setHeld(false); });
}
applyPalette(loadSetting("palette", "ocra"));
displayLayout();
renderHistory();
$("#sample-mark").hidden = !demo;
showText(demo ? lastText : "In attesa di dettatura.");
if (native) {
  try {
    const client = await import("/wails/runtime.js");
    client.Events.On("taf:hotkey", event => setHeld(event.data === true));
    client.Events.On("taf:hotkey-error", () => showNotice("Scorciatoia globale non disponibile."));
    runtime = client;
    await client.Call.ByName("main.WindowService.SetCompact", true);
  } catch (error) {
    console.error(error);
    showNotice("Controlli della finestra non disponibili.");
  }
}
