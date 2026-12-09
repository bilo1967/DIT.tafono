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

test("interim snapshots use the same formatter and never accumulate earlier hypotheses",()=>{
  const a=create();
  assert.equal(a.preview("oggi par"),"Oggi par");
  assert.equal(a.preview("oggi parliamo"),"Oggi parliamo");
  assert.equal(a.text,"");
  assert.equal(a.push("oggi parleremo di informatica"),"Oggi parleremo di informatica");
  assert.equal(a.preview(" punto fermo"),"Oggi parleremo di informatica. ");
  assert.equal(a.preview(". è già tardi"),"Oggi parleremo di informatica. È già tardi");
  assert.equal(a.push(". è già tardi."),"Oggi parleremo di informatica. È già tardi.");
});
test("interim uses original token whitespace to repair the preceding final",()=>{
  const a=create();
  a.push("il via");
  assert.equal(a.preview("le d'ingresso"),"Il viale d'ingresso");
  assert.equal(a.text,"Il via");
  assert.equal(a.push("le d'ingresso"),"Il viale d'ingresso");
});


test("literal email survives cumulative punctuation formatting",()=>{
  const a=createKrokoAssembler(()=>[...rules,{t:"metti email",r:"gabriele.carioli@example.it"}]);
  assert.equal(a.preview("La mia email è metti email punto fermo"),"La mia email è gabriele.carioli@example.it. ");
  assert.equal(a.push("La mia email è metti"),"La mia email è metti");
  assert.equal(a.push(" email punto fermo"),"La mia email è gabriele.carioli@example.it. ");
  assert.equal(a.push(" poi continuiamo"),"La mia email è gabriele.carioli@example.it. Poi continuiamo");
});

test("literal replacements preserve case, punctuation, spacing and dollar signs",()=>{
  const a=createKrokoAssembler(()=>[
    ...rules,
    {t:"metti sito",r:"https://www.example.it/a?x=1&y=2"},
    {t:"metti ip",r:"192.168.1.100"},
    {t:"metti codice",r:"foo.  bar($&)"}
  ]);
  assert.equal(a.preview("metti sito punto fermo metti ip virgola metti codice"),
    "https://www.example.it/a?x=1&y=2. 192.168.1.100, foo.  bar($&)");
});

test("capitalization command and punctuation retain their formatting",()=>{
  const a=createKrokoAssembler(()=>[...rules,{t:"maiuscola",r:"#M"}]);
  assert.equal(a.preview("una parola maiuscola ciao punto fermo a capo"),"Una parola Ciao.\n");
});


test("operational commands are consumed, including across segments, and previews never execute them",()=>{
  const actions=[];
  const a=createKrokoAssembler(()=>[...rules,
    {t:"sospendi dettatura",r:"%PAUSE%"},{t:"riprendi dettatura",r:"%RESUME%"},
    {t:"ferma dettatura",r:"%STOP%"},{t:"espandi finestra",r:"%MAXIMIZE%"},
    {t:"riduci finestra",r:"%MINIMIZE%"}],action=>actions.push(action));
  assert.equal(a.preview("prima sospendi dettatura parole private"),"Prima ");
  assert.deepEqual(actions,[]);
  assert.equal(a.push("prima sospendi"),"Prima ");
  assert.equal(a.push(" dettatura. parole private riprendi"),"Prima ");
  assert.deepEqual(actions,["%PAUSE%"]);
  assert.equal(a.preview(" dettatura. seconda"),"Prima seconda");
  assert.deepEqual(actions,["%PAUSE%"]);
  assert.equal(a.push(" dettatura. seconda espandi finestra riduci finestra"),"Prima seconda ");
  assert.deepEqual(actions,["%PAUSE%","%RESUME%","%MAXIMIZE%","%MINIMIZE%"]);
  assert.equal(a.push(" ferma dettatura parole dopo stop"),"Prima seconda ");
  assert.equal(a.push(" altre parole"),"Prima seconda ");
  assert.deepEqual(actions,["%PAUSE%","%RESUME%","%MAXIMIZE%","%MINIMIZE%","%STOP%"]);
  a.reset();
  assert.equal(a.push("nuova frase"),"Nuova frase");
});

test("incomplete operational prefix is restored on normal flush",()=>{
  const a=createKrokoAssembler(()=>[{t:"ferma dettatura",r:"%STOP%"}]);
  assert.equal(a.push("non si ferma"),"Non si ");
  assert.equal(a.flush(),"Non si ferma");
});
