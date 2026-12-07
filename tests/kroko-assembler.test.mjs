import {readFileSync} from "node:fs";
import {test} from "node:test";
import assert from "node:assert/strict";

const asModule=source=>"data:text/javascript;base64,"+Buffer.from(source).toString("base64");
const format=asModule(readFileSync(new URL("../frontend/voice-format.js",import.meta.url),"utf8"));
const assemblerSource=readFileSync(new URL("../frontend/kroko-assembler.js",import.meta.url),"utf8")
  .replace('"./voice-format.js"',JSON.stringify(format));
const {createKrokoAssembler,krokoReplaceCommands}=await import(asModule(assemblerSource));
const rules=[
  {t:"a capo",r:"\n"}, {t:"due punti",r:": "},
  {t:"punto fermo",r:". "}, {t:"punto interrogativo",r:"? "},
  {t:"virgola",r:", "}, {t:"puntini di sospensione",r:"…"}
];
const create=()=>createKrokoAssembler(()=>rules);

test("publishes the entire final segment immediately, including its last word",()=>{
  const a=create();
  assert.equal(a.push("In mezzo a una immensa"),"In mezzo a una immensa");
  assert.equal(a.push(" distesa di sterpaglie"),"In mezzo a una immensa distesa di sterpaglie");
  assert.equal(a.flush(),a.text);
  assert.equal(a.pending,"");
});

test("native initial token whitespace decides whether words join",()=>{
  const a=create();
  assert.equal(a.push("il via"),"Il via");
  assert.equal(a.push("le d'ingresso"),"Il viale d'ingresso");
  const b=create();
  b.push("centosettanto");
  assert.equal(b.push("tto"),"Centosettantotto");
});

test("retroactively corrects a spoken command split between final segments",()=>{
  const a=create();
  assert.equal(a.push("Una storia. Punto"),"Una storia. Punto");
  assert.equal(a.push(" fermo"),"Una storia. ");
  assert.equal(a.push(", a"),"Una storia. A");
  assert.equal(a.push(" capo. Ora"),"Una storia.\nOra");
});

test("a split newline command replaces previously published words",()=>{
  const a=create();
  assert.equal(a.push("Questa frase va a"),"Questa frase va a");
  assert.equal(a.push(" capo, poi continuiamo"),"Questa frase va\npoi continuiamo");
});

test("saved replacements distinguish a newline, a backslash and a literal escape", () => {
  const savedRules = JSON.parse(String.raw`[
    {"t":"a capo","r":"\n"},
    {"t":"sbarretta inversa","r":"\\"},
    {"t":"escape letterale","r":"\\n"}
  ]`);
  assert.equal(krokoReplaceCommands("a capo", savedRules), "\n");
  assert.equal(krokoReplaceCommands("sbarretta inversa", savedRules), "\\");
  assert.equal(krokoReplaceCommands("escape letterale", savedRules), "\\n");
});

test("punctuation from subsequent segments updates the preceding text",()=>{
  const a=create();
  assert.equal(a.push("Concludo"),"Concludo");
  assert.equal(a.push(". Ricomincio"),"Concludo. Ricomincio");
  const b=create();
  b.push("Mi fermo");
  assert.equal(b.push("... ma proseguo"),"Mi fermo… ma proseguo");
});

test("spoken commands override adjacent native punctuation, even across segments",()=>{
  const a=create();
  a.push("Ci soffermammo su alcuni, due punti a capo");
  assert.equal(a.push(". Roberto De Pasquale"),"Ci soffermammo su alcuni:\nRoberto De Pasquale");
  const b=create();
  b.push("Vernacolone finì dimenticato. Punto fermo, a capo");
  assert.equal(b.push(". Nico Chiambrone"),"Vernacolone finì dimenticato.\nNico Chiambrone");
  assert.equal(krokoReplaceCommands("saluti… a capo… ora",rules),"saluti\n ora");
});

test("reset clears transcript without affecting later segments",()=>{
  const a=create();
  a.push("Parole da scartare");
  a.reset();
  assert.equal(a.push("Nuova frase"),"Nuova frase");
});

test("newline does not create a sentence boundary or force uppercase",()=>{
  const a=create();
  assert.equal(a.push("una riga a capo ancora minuscolo"),"Una riga\nancora minuscolo");
  assert.equal(a.push(". poi un esempio"),"Una riga\nancora minuscolo. Poi un esempio");
});

test('Kroko renders adjacent parentheses and curly quotes without inner spaces',()=>{
 const rules=[
  {t:'parentesi aperta',r:' ('},{t:'parentesi chiusa',r:')'},
  {t:'virgolette apri',r:' “'},{t:'virgolette chiudi',r:'”'}
 ];
 const a=createKrokoAssembler(()=>rules);
 a.push('Una parentesi aperta parola');
 assert.equal(a.push(' parentesi chiusa e virgolette apri salve virgolette chiudi'),'Una (parola) e “salve”');
});

test("stable prefix holds the last native word and joins its continuation", () => {
  const a = create();
  assert.equal(a.push("in fondo al via"), "In fondo al via");
  assert.equal(a.stable, "In fondo al");
  assert.equal(a.push("le d'ingresso"), "In fondo al viale d'ingresso");
  assert.equal(a.stable, "In fondo al viale");
  assert.equal(a.push(". Poi ripartiamo"), "In fondo al viale d'ingresso. Poi ripartiamo");
  assert.equal(a.stable, "In fondo al viale d'ingresso. Poi");
});

test("stable prefix does not emit a voice command spanning finals", () => {
  const a = create();
  a.push("questa frase va a");
  assert.equal(a.stable, "Questa frase va");
  a.push(" ca");
  assert.equal(a.stable, "Questa frase va");
  a.push("po, poi continuiamo");
  assert.equal(a.text, "Questa frase va\npoi continuiamo");
  assert.equal(a.stable, "Questa frase va\npoi");
});

test("deferred punctuation cannot revise the already stable prefix", () => {
  const a = create();
  a.push("salutiamo tutti punto");
  assert.equal(a.stable, "Salutiamo tutti");
  a.push(" fermo");
  assert.equal(a.stable, "Salutiamo tutti");
  a.push(", poi riprendiamo");
  assert.equal(a.text, "Salutiamo tutti. Poi riprendiamo");
  assert.equal(a.stable, "Salutiamo tutti. Poi");
});
