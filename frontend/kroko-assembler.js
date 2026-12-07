// Assembles native Kroko final segments using the original token whitespace.
// Publish each segment immediately; later segments may revise its ending.
import { normalizeVoiceCommands, normalizeKrokoEllipsis, reviewPunctuation } from "./voice-format.js";

function escapeRegExp(text) {
  return text.replace(/[|\\{}()[\]^$+*?.]/g, "\\$&");
}

function keywordPattern(commands) {
  const phrases=normalizeVoiceCommands(commands).map(({t})=>t.trim())
    .filter(Boolean).sort((a,b)=>b.length-a.length).map(escapeRegExp);
  return phrases.length
    ? new RegExp("(?<![\\p{L}\\p{N}])(?:" + phrases.join("|") +
        ")(?![\\p{L}\\p{N}])","giu")
    : null;
}

// An explicit command outranks one adjacent native punctuation character,
// either before or after it. Keep the complete command until this is decidable.
export function krokoReplaceCommands(raw, commands) {
  const rules=normalizeVoiceCommands(commands).filter(({t})=>t.trim());
  const regex=keywordPattern(rules);
  const source=normalizeKrokoEllipsis(raw);
  if(!regex) return source;
  const markers=[];
  let text=source.replace(regex,matched=>{
    const marker="\uE010"+markers.length+"\uE011";
    const rule=rules.find(({t})=>t.toLocaleLowerCase("it-IT")===matched.toLocaleLowerCase("it-IT"));
    markers.push({marker,spoken:matched,replacement:rule.r});
    return marker;
  });
  for(const {marker} of markers) {
    const literal=escapeRegExp(marker);
    text=text.replace(new RegExp("\\p{P}[ \\t]*"+literal,"gu"),marker)
      .replace(new RegExp(literal+"[ \\t]*\\p{P}","gu"),marker);
  }
  // Replace protected markers directly: re-matching spoken keywords would fail
  // when removal of the preceding comma also removes the word separator.
  for(const {marker,replacement} of markers) text=text.replaceAll(marker,replacement);
  return text.replace(/#M[ \t]*([a-zà-ÿ])/giu,
    (_,letter)=>letter.toLocaleUpperCase("it-IT"));
}

function reviewKrokoText(text) {
  // An explicit newline is not necessarily a sentence boundary.
  let value=reviewPunctuation(text).replace(/^[ \t]+/u,"");
  return value.replace(/^([ \t]*)([a-zà-ÿ])/iu,
    (_,spaces,letter)=>spaces+letter.toLocaleUpperCase("it-IT"));
}

// External text fields cannot replace a whole subtitle snapshot. Hold the
// last native word and any suffix that might grow into a voice command.
// Punctuation and whitespace at the cut can also be revised by Kroko.
export function stableDictationPrefix(raw, rendered, commands) {
  const tokens = [...raw.matchAll(/\S+/gu)];
  if (!tokens.length) return "";
  let cut = tokens.at(-1).index;
  for (const {t} of normalizeVoiceCommands(commands)) {
    const trigger = t.trim().toLocaleLowerCase("it-IT");
    if (!trigger) continue;
    // A future segment may complete a trigger crossing the current boundary,
    // including a trigger whose final word has not yet been fully decoded.
    for (let start = Math.max(0, raw.length - trigger.length - 2); start < cut; start++) {
      if (start > 0 && /[\p{L}\p{N}]$/u.test(raw.slice(0, start))) continue;
      const suffix = raw.slice(start).toLocaleLowerCase("it-IT");
      if (trigger.startsWith(suffix)) {
        cut = start;
        break;
      }
    }
  }
  const candidate = reviewKrokoText(krokoReplaceCommands(raw.slice(0, cut), commands))
    .replace(/#M[ \t]*$/u, "")
    .replace(/[\s\p{P}\p{S}]+$/u, "");
  // A cut inside a complete command can produce a different rendering.
  // Wait for another final rather than guessing or rewriting the target.
  return rendered.startsWith(candidate) ? candidate : "";
}

// Send every complete recognition result immediately. Reprocess the cumulative
// native text when later segments supply punctuation or finish a voice command:
// the Room already replaces the previous subtitle snapshot by revision number.
export function createKrokoAssembler(getCommands=()=>[]) {
  let rawText="";
  let rendered="";
  let stable="";
  return {
    push(raw) {
      // Token spacing is significant: never trim or insert separators here.
      rawText+=String(raw??"");
      const commands=getCommands();
      rendered=reviewKrokoText(krokoReplaceCommands(rawText,commands));
      stable=stableDictationPrefix(rawText,rendered,commands);
      return rendered;
    },
    flush(){return rendered;},
    discardPending(){},
    reset(){rawText="";rendered="";stable="";},
    get stable(){return stable;},
    get pending(){return "";},
    get text(){return rendered;}
  };
}
