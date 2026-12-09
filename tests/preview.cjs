const assert = require("node:assert/strict");
const http = require("node:http");
const fs = require("node:fs/promises");
const { appendFileSync } = require("node:fs");
const path = require("node:path");
const { chromium } = require("playwright");

const files = {
  "/": ["index.html", "text/html"],
  "/app.js": ["app.js", "text/javascript"],
  "/style.css": ["style.css", "text/css"]
};

let checkpoint = "startup";

async function main() {
  const server = http.createServer(async (request, response) => {
    const file = files[request.url];
    if (!file) return response.writeHead(404).end();
    const [name, type] = file;
    try {
      const content = await fs.readFile(path.join(__dirname, "..", "frontend", name));
      response.writeHead(200, {"Content-Type": type}).end(content);
    } catch (error) {
      response.writeHead(500).end(error.message);
    }
  });
  await new Promise(resolve => server.listen(0, "127.0.0.1", resolve));
  try {
    const browser = await chromium.launch({
      channel: "msedge"
    });
    try {
      const context = await browser.newContext({permissions: ["clipboard-read", "clipboard-write"]});
      const page = await context.newPage();
      const errors = [];
      page.on("pageerror", error => {
        errors.push(error.message);
        console.error("Browser JavaScript error:", error.stack || error.message);
      });
      page.setDefaultTimeout(8000);
      await page.addInitScript(() => {
        navigator.mediaDevices.getUserMedia = async () => {
          const context = new AudioContext();
          const source = context.createOscillator();
          const sink = context.createMediaStreamDestination();
          source.connect(sink);
          source.start();
          await context.resume();
          const track = sink.stream.getAudioTracks()[0];
          const stop = track.stop.bind(track);
          track.stop = () => {
            stop();
            context.close();
            document.documentElement.dataset.testMicrophoneStopped = "true";
          };
          return sink.stream;
        };
      });
      await page.goto("http://127.0.0.1:" + server.address().port);
      checkpoint = "palettes";
      for (const [label, palette] of [["Ochre", "ocra"], ["Green", "verde"], ["Blue", "blu"]]) {
        await page.locator(".preview-tools").getByRole("button", {name: label}).click();
        assert.equal(await page.locator("html").getAttribute("data-palette"), palette);
      }
      checkpoint = "demo";
      await page.getByRole("button", {name: "Start dictation"}).click();
      await page.waitForFunction(() => document.querySelector("#partial-text").textContent.length > 0);
      assert.ok(await page.locator("#full .meter .on").count());
      await page.getByRole("button", {name: "Stop dictation"}).click();
      assert.equal(await page.locator("#history-count").innerText(), "4");
      checkpoint = "clipboard";
      await page.getByRole("button", {name: "Open Clipboard"}).click();
      const expected = await page.locator("#segments li p").first().innerText();
      await page.locator("#segments button").first().click();
      await page.waitForFunction(async text => (await navigator.clipboard.readText()).replace(/\r\n/g, "\n") === text, expected);
      await page.keyboard.press("Escape");

      checkpoint = "commands";
      await page.getByRole("button", {name: "Voice Commands/Hotwords"}).click();
      await page.getByRole("button", {name: "Add command"}).click();
      await page.getByRole("textbox", {name: "Spoken phrase"}).last().fill("altra riga");
      await page.getByRole("textbox", {name: "Replacement"}).last().fill("\\n");
      await page.getByRole("button", {name: "Save"}).click();
      const browserCommands = await page.evaluate(() => JSON.parse(localStorage.getItem("taf.commands")));
      assert.deepEqual(browserCommands.at(-1), ["altra riga", "\n"]);
      await page.getByRole("button", {name: "Voice Commands/Hotwords"}).click();
      assert.equal(await page.getByRole("textbox", {name: "Replacement"}).last().inputValue(), "\\n");
      await page.keyboard.press("Escape");

      checkpoint = "microphone";
      await page.getByRole("button", {name: "Settings"}).click();
      await page.getByRole("checkbox", {name: "Simulate dictation and audio activity"}).uncheck();
      await page.getByRole("button", {name: "Close Settings"}).click();
      await page.getByRole("button", {name: "Start dictation"}).click();
      checkpoint = "meter";
      await page.waitForSelector("#full .meter .on");
      await page.getByRole("button", {name: "Stop dictation"}).click();
      assert.equal(await page.locator("#history-count").innerText(), "4");
      assert.equal(await page.locator("html").getAttribute("data-test-microphone-stopped"), "true");

      checkpoint = "history-removal";
      await page.getByRole("button", {name: "Open Clipboard"}).click();
      assert.equal(await page.locator("#history").evaluate(dialog => dialog.matches(":modal")), true);
      await page.getByRole("button", {name: "Delete segment at", exact: false}).first().click();
      assert.equal(await page.locator("#history-count").innerText(), "3");
      const allSegments = (await page.locator("#segments li p").allTextContents()).reverse().join("\n\n");
      await page.getByRole("button", {name: "Copy All"}).click();
      await page.waitForFunction(async text => (await navigator.clipboard.readText()).replace(/\r\n/g, "\n") === text, allSegments);
      await page.getByRole("button", {name: "Clear All"}).click();
      assert.equal(await page.locator("#history-count").innerText(), "0");
      assert.ok(await page.getByText("No captured segments.").isVisible());
      assert.ok(await page.getByRole("button", {name: "Clear All"}).isDisabled());
      assert.ok(await page.getByRole("button", {name: "Copy All"}).isDisabled());
      assert.equal(await page.evaluate(async () => (await navigator.clipboard.readText()).replace(/\r\n/g, "\n")), allSegments);
      await page.keyboard.press("Escape");
      checkpoint = "layout";
      await page.getByRole("button", {name: "Collapse to bar"}).click();
      assert.ok(await page.locator("#compact").isVisible());
      await page.getByRole("button", {name: "Expand"}).click();
      await page.getByRole("button", {name: "Close DIT.tafono Portable"}).click();
      await page.getByRole("button", {name: "Reopen DIT.tafono Portable"}).click();
      assert.ok(await page.locator("#full").isVisible());
      assert.deepEqual(errors, []);
      checkpoint = "model-selector";
      const settings = await context.newPage();
      settings.on("pageerror", error => console.error("Settings JavaScript error:", error.stack || error.message));
      await settings.setViewportSize({width: 460, height: 645});
      await settings.addInitScript(() => {
        let microphoneOpen = false;
        const defaultInput = {kind: "audioinput", deviceId: "default", label: ""};
        navigator.mediaDevices.enumerateDevices = async () => microphoneOpen ? [
          defaultInput,
          {kind: "audioinput", deviceId: "built-in", label: "Built-in Microphone"},
          {kind: "audioinput", deviceId: "usb", label: "USB Microphone"},
          ...(window.testExtraMicrophone ? [{kind: "audioinput", deviceId: "extra", label: "Extra Microphone"}] : [])
        ] : [defaultInput];
        navigator.mediaDevices.getUserMedia = async constraints => {
          if (!constraints.audio || constraints.video) throw Error("Unexpected media request");
          microphoneOpen = true;
          return {getTracks: () => [{stop() {
            microphoneOpen = false;
            document.documentElement.dataset.testMicrophoneStopped = "true";
          }}]};
        };
      });
      await settings.route("http://wails.localhost/**", async route => {
        const {pathname} = new URL(route.request().url());
        if (pathname === "/wails/runtime.js") {
          await route.fulfill({contentType: "text/javascript", body: `
            const catalog = [
              {id: "it64", language: "Italian", label: "Community 64-L"},
              {id: "en64", language: "English", label: "Community 64-L"},
              {id: "enpro2", language: "English", label: "Pro 32-L · 002"}
            ];
            const state = {revision: 0, selected: "it64", active: "it64", pending: "", phase: "", installed: ["it64"], error: ""};
            export const Events = {On() {}};
            export const Call = {async ByName(name, id) {
              switch (name.split(".").at(-1)) {
                case "PanelState": return JSON.stringify({
                  demo: false, device: "usb", historyVersion: 0, palette: "blu",
                  commands: JSON.parse(localStorage.getItem("test.commands") || "null")?.map(({t, r}) => [t, r])
                    || [["a capo", String.fromCharCode(10)]],
                  history: Array.from({length: 35}, (_, id) => ({id, text: "Segment " + id, time: "10:42"}))
                });
                case "SaveProKey":
                  if (id !== "A".repeat(64)) throw Error("Unexpected key");
                  return;
                case "BuildNumber":
                  if (name !== "github.com/bilo1967/DIT.tafono/internal/desktop.WindowService.BuildNumber") throw Error(name);
                  return "123";
                case "HasProKey": return false;
                case "LoadHotWords":
                  return JSON.parse(localStorage.getItem("test.hotwords") || "null") || {text: "", boost: 1.5, tokenization: "dynamic"};
                case "SaveHotWords":
                  localStorage.setItem("test.hotwords", JSON.stringify(id));
                  return;
                case "ReloadHotWords": localStorage.setItem("test.hotwords-reloaded", "yes"); return;
                case "Save":
                  if (name !== "github.com/bilo1967/DIT.tafono/internal/config.VoiceCommandsService.Save") throw Error(name);
                  localStorage.setItem("test.commands", JSON.stringify(id));
                  return;
                case "PanelChange": return;
                case "ClosePanel": document.querySelector("#commands").close(); return;
                case "Catalog": return catalog;
                case "State": return {...state, hotWords: {
                  mode: "loaded", model: "it64", vocabularySize: 650, loaded: 2,
                  entries: [{line: 1, phrase: "Università", score: 1.5, sequences: ["▁Uni vers ità", "▁Un iver sità"]},
                    {line: 2, phrase: "!", score: 1.5, error: "The active model cannot represent this spelling."}]
                }};
                case "Select": state.pending = id; state.phase = "downloading"; state.revision++; return;
                case "Cancel": state.pending = ""; state.phase = ""; state.revision++; return;
                default: throw Error(name);
              }
            }};
          `});
          return;
        }
        const file = files[pathname];
        if (!file) return route.abort();
        const [name, contentType] = file;
        const body = await fs.readFile(path.join(__dirname, "..", "frontend", name), "utf8");
        await route.fulfill({contentType, body});
      });
      checkpoint = "microphone-list-before-dictation";
      await settings.goto("http://wails.localhost/?panel=settings");
      const microphones = settings.getByRole("combobox", {name: "Microphone", exact: true});
      await microphones.locator('option[value="usb"]').waitFor({state: "attached"});
      assert.deepEqual(await microphones.locator("option").allTextContents(), [
        "Default microphone", "Built-in Microphone", "USB Microphone"
      ]);
      assert.equal(await microphones.inputValue(), "usb");
      assert.equal(await settings.locator("html").getAttribute("data-test-microphone-stopped"), "true");
      checkpoint = "microphone-refresh";
      await settings.evaluate(() => { window.testExtraMicrophone = true; });
      await settings.getByRole("button", {name: "Refresh audio devices"}).click();
      await microphones.locator('option[value="extra"]').waitFor({state: "attached"});
      assert.equal(await microphones.inputValue(), "usb");
      checkpoint = "model-selector";
      await settings.getByRole("button", {name: "Active Community 64-L"}).waitFor();
      await settings.getByText("Build 123", {exact: true}).waitFor();
      await settings.getByRole("combobox", {name: "Recognition language"}).selectOption("English");
      assert.equal(await settings.getByRole("button", {name: "Active Community 64-L"}).count(), 0);
      await settings.getByRole("button", {name: "Download Pro 32-L · 002"}).click();
      await settings.getByRole("status", {name: "Preparing Pro 32-L · 002"}).waitFor();
      await settings.getByRole("button", {name: "Cancel Pro 32-L · 002"}).click();
      await settings.getByRole("button", {name: "Download Pro 32-L · 002"}).waitFor();
      assert.equal(await settings.getByRole("status", {name: "Preparing Pro 32-L · 002"}).count(), 0);
      checkpoint = "save-pro-key";
      assert.equal(await settings.getByText("Shortcut", {exact: true}).count(), 0);
      await settings.getByText("Kroko Pro key", {exact: true}).click();
      await settings.getByLabel("License key").fill("A".repeat(64));
      const saveKey = settings.getByRole("button", {name: "Save key"});
      assert.ok(await saveKey.evaluate(button => button.getBoundingClientRect().bottom <= innerHeight));
      await saveKey.click();
      await settings.getByText("Kroko Pro key saved.").waitFor();
      assert.equal(await settings.getByLabel("License key").inputValue(), "");

      checkpoint = "clipboard-scroll";
      await settings.setViewportSize({width: 460, height: 480});
      await settings.goto("http://wails.localhost/?panel=history");
      const segments = settings.locator("#segments");
      assert.equal(await settings.locator("#settings-build").isVisible(), false);
      await segments.getByText("Segment 34", {exact: true}).waitFor();
      assert.ok(await segments.evaluate(list => list.scrollHeight > list.clientHeight));
      const clearHistory = settings.getByRole("button", {name: "Clear All"});
      const clearPosition = await clearHistory.boundingBox();
      await segments.evaluate(list => { list.scrollTop = list.scrollHeight; });
      assert.ok(await segments.evaluate(list => list.scrollTop > 0));
      assert.deepEqual(await clearHistory.boundingBox(), clearPosition);

      checkpoint = "voice-command-escapes";
      await settings.goto("http://wails.localhost/?panel=commands");
      const replacements = settings.getByRole("textbox", {name: "Replacement"});
      await replacements.first().waitFor();
      assert.equal(await replacements.first().inputValue(), "\\n");
      const escapeCases = [
        {t: "altra riga", typed: "\\n\\n", r: "\n\n"},
        {t: "sbarretta inversa", typed: "\\\\", r: "\\"},
        {t: "escape letterale", typed: "\\\\n", r: "\\n"}
      ];
      for (const {t, typed} of escapeCases) {
        await settings.getByRole("button", {name: "Add command"}).click();
        await settings.getByRole("textbox", {name: "Spoken phrase"}).last().fill(t);
        await replacements.last().fill(typed);
      }
      const hotwordsTab = settings.getByRole("tab", {name: "Hot words"});
      const phrases = settings.getByRole("textbox", {name: "Hot word", exact: true});
      const biases = settings.getByRole("spinbutton", {name: "Individual bias"});
      const boost = settings.getByRole("slider", {name: "Bias", exact: true});
      const method = settings.getByLabel("Tokenization");
      const boostValue = settings.locator("#hotwords-boost-value");
      await hotwordsTab.click();
      assert.equal(await replacements.first().isVisible(), false);
      await settings.getByText("Model status", {exact: true}).click();
      await settings.getByText("1 of 2 entries loaded", {exact: false}).waitFor();
      await settings.getByText("The active model cannot represent this spelling.", {exact: false}).waitFor();
      assert.equal(await settings.locator("#hotwords-results li").first().innerText(), "1. Università · Bias 1.5 · ▁Uni vers ità / ▁Un iver sità");
      assert.ok(await settings.getByRole("button", {name: "Save", exact: true}).evaluate(button => button.getBoundingClientRect().bottom <= innerHeight));
      await settings.getByText("Model status", {exact: true}).click();
      assert.equal(await boost.inputValue(), "1.5");
      assert.equal(await boost.getAttribute("min"), "0.1");
      assert.equal(await boost.getAttribute("max"), "5");
      for (let step = 0; step < 3; step++) await boost.press("ArrowRight");
      assert.equal(await boost.inputValue(), "1.8");
      assert.equal(await boostValue.innerText(), "1.8");
      await method.selectOption("greedy");
      const list = ["Unione Ciechi", "Cechi", "cechi", "DIT"];
      for (const phrase of list) {
        await settings.getByRole("button", {name: "Add hot word", exact: true}).click();
        await phrases.last().fill(phrase);
      }
      await biases.nth(1).fill("-0.75");
      await biases.nth(2).fill("0");
      await biases.nth(3).fill("2");
      await hotwordsTab.press("ArrowLeft");
      assert.equal(await replacements.first().isVisible(), true);
      await settings.getByRole("tab", {name: "Voice Commands"}).press("ArrowRight");
      assert.deepEqual(await phrases.evaluateAll(inputs => inputs.map(input => input.value)), list);
      await settings.getByRole("button", {name: "Save", exact: true}).click();
      await settings.getByRole("dialog", {name: "Voice Commands"}).waitFor({state: "hidden"});
      assert.equal(await settings.evaluate(() => localStorage.getItem("test.hotwords-reloaded")), "yes");
      const expectedHotWords = {text: list.join("\n"), boost: 1.8, tokenization: "greedy", biases: {Cechi: -0.75, cechi: 0, DIT: 2}};
      assert.deepEqual(await settings.evaluate(() => JSON.parse(localStorage.getItem("test.hotwords"))), expectedHotWords);
      const nativeCommands = await settings.evaluate(() => JSON.parse(localStorage.getItem("test.commands")));
      assert.deepEqual(nativeCommands, [{t: "a capo", r: "\n"}, ...escapeCases.map(({t, r}) => ({t, r}))]);
      await settings.reload();
      await replacements.first().waitFor();
      assert.deepEqual(await replacements.evaluateAll(inputs => inputs.map(input => input.value)),
        ["\\n", ...escapeCases.map(({typed}) => typed)]);
      await hotwordsTab.click();
      assert.equal(await boost.inputValue(), "1.8");
      assert.equal(await method.inputValue(), "greedy");
      assert.deepEqual(await phrases.evaluateAll(inputs => inputs.map(input => input.value)), list);
      assert.deepEqual(await biases.evaluateAll(inputs => inputs.map(input => input.value)), ["", "-0.75", "0", "2"]);
      // Invalid bias must not be persisted or close the dialog.
      await biases.nth(1).fill("-5.1");
      await settings.getByRole("button", {name: "Save", exact: true}).click();
      await settings.getByText("Individual biases must be between -5 and 5.", {exact: true}).waitFor();
      assert.deepEqual(await settings.evaluate(() => JSON.parse(localStorage.getItem("test.hotwords"))), expectedHotWords);
      await settings.getByRole("button", {name: "Clear list"}).click();
      assert.equal(await phrases.count(), 0);
      await settings.getByRole("button", {name: "Save", exact: true}).click();
      await settings.getByRole("dialog", {name: "Voice Commands"}).waitFor({state: "hidden"});
      assert.deepEqual(await settings.evaluate(() => JSON.parse(localStorage.getItem("test.hotwords"))),
        {text: "", boost: 1.8, tokenization: "greedy"});
      await settings.close();

      checkpoint = "latched-microphone";
      await page.reload();
      await page.evaluate(() => localStorage.setItem("taf.demo", "true"));
      await page.reload();
      await page.getByRole("button", {name: "Start dictation"}).click();
      await page.keyboard.down("Control");
      await page.keyboard.down("Meta");
      await page.getByRole("button", {name: "Stop dictation"}).waitFor();
      await page.keyboard.up("Meta");
      await page.keyboard.up("Control");
      await page.getByRole("button", {name: "Start dictation"}).waitFor();

      checkpoint = "commands-scroll";
      await page.reload();
      await page.evaluate(() => localStorage.setItem("taf.commands", JSON.stringify(
        Array.from({length: 35}, (_, index) => ["Command " + index, "Replacement " + index])
      )));
      await page.reload();
      await page.getByRole("button", {name: "Voice Commands/Hotwords"}).click();
      const commandRows = page.locator("#command-rows");
      assert.ok(await commandRows.evaluate(element => element.scrollHeight > element.clientHeight));
      await commandRows.evaluate(element => { element.scrollTop = element.scrollHeight; });
      assert.ok(await commandRows.evaluate(element => element.scrollTop > 0));
      await page.getByRole("button", {name: "Save"}).click();
      await page.getByRole("button", {name: "Voice Commands/Hotwords"}).waitFor();
      assert.equal(await page.locator("#commands").isVisible(), false);

    } finally {
      await browser.close();
    }
  } finally {
    server.close();
  }
}

main().catch(error => {
  if (process.env.GITHUB_OUTPUT) appendFileSync(process.env.GITHUB_OUTPUT, "checkpoint=" + checkpoint + "\n");
  console.error(checkpoint, error);
  process.exitCode = 1;
});
