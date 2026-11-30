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
      page.on("pageerror", error => errors.push(error.message));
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
      await page.waitForFunction(async text => (await navigator.clipboard.readText()) === text, expected);
      await page.keyboard.press("Escape");

      checkpoint = "commands";
      await page.getByRole("button", {name: "Voice Commands"}).click();
      await page.getByRole("button", {name: "Add command"}).click();
      await page.getByRole("textbox", {name: "Spoken phrase"}).last().fill("punto interrogativo");
      await page.getByRole("textbox", {name: "Replacement"}).last().fill("?");
      await page.getByRole("button", {name: "Save"}).click();
      await page.getByRole("button", {name: "Voice Commands"}).click();
      assert.equal(await page.getByRole("textbox", {name: "Spoken phrase"}).last().inputValue(), "punto interrogativo");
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
      await page.getByRole("button", {name: "Clear Clipboard History"}).click();
      assert.equal(await page.locator("#history-count").innerText(), "0");
      assert.ok(await page.getByText("No captured segments.").isVisible());
      assert.ok(await page.getByRole("button", {name: "Clear Clipboard History"}).isDisabled());
      assert.equal(await page.evaluate(() => navigator.clipboard.readText()), expected);
      await page.keyboard.press("Escape");
      checkpoint = "layout";
      await page.getByRole("button", {name: "Collapse to bar"}).click();
      assert.ok(await page.locator("#compact").isVisible());
      await page.getByRole("button", {name: "Expand"}).click();
      await page.getByRole("button", {name: "Close DIT.tafono"}).click();
      await page.getByRole("button", {name: "Reopen DIT.tafono"}).click();
      assert.ok(await page.locator("#full").isVisible());
      assert.deepEqual(errors, []);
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
