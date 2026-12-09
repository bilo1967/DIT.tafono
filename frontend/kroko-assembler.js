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
export function krokoReplaceCommands(raw, commands, review = text => text) {
  const rules=normalizeVoiceCommands(commands).filter(({t})=>t.trim());
  const regex=keywordPattern(rules);
  const source=normalizeKrokoEllipsis(raw);
  if(!regex) return review(source);
  const markers=[];
  // Pick a marker prefix absent from both recognition and replacement text.
  let prefix="\uE010";
  while(source.includes(prefix) || rules.some(({r})=>r.includes(prefix))) prefix+="\uE010";
  // A repeated private-use prefix can still occur in a longer source run;
  // the loop above guarantees the complete prefix is absent.
  let text=source.replace(regex,matched=>{
    const marker=prefix+markers.length+"\uE011";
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
  // Punctuation, symbols, whitespace and the existing #M capitalization
  // command still participate in formatting. All other values are literal.
  const literals=new Map();
  for(const {marker,replacement} of markers) {
    if (/^[\p{P}\p{S}\s]*$/u.test(replacement) || replacement.trim()==="#M") {
      text=text.replaceAll(marker,()=>replacement);
    } else {
      literals.set(marker,replacement);
    }
  }
  text=review(text.replace(/#M[ \t]*([a-zà-ÿ])/giu,
    (_,letter)=>letter.toLocaleUpperCase("it-IT")));
  // Restore in one pass so inserted strings are never interpreted again.
  if(literals.size) {
    const pattern=new RegExp([...literals.keys()].map(escapeRegExp).join("|"),"gu");
    text=text.replace(pattern,marker=>literals.get(marker));
  }
  return text;
}

function reviewKrokoText(text) {
  // An explicit newline is not necessarily a sentence boundary.
  let value=reviewPunctuation(text).replace(/^[ \t]+/u,"");
  return value.replace(/^([ \t]*)([a-zà-ÿ])/iu,
    (_,spaces,letter)=>spaces+letter.toLocaleUpperCase("it-IT"));
}

// Send every complete recognition result immediately. Reprocess the cumulative
// native text when later segments supply punctuation or finish a voice command:
// the Room already replaces the previous subtitle snapshot by revision number.
export function createKrokoAssembler(getCommands=()=>[]) {
  let rawText="";
  let rendered="";
  const render = raw => krokoReplaceCommands(raw,getCommands(),reviewKrokoText);
  return {
    preview(raw) {
      // Interims replace the current uncommitted segment, not the
      // preceding interim. Preserve the recognizer's token whitespace.
      return render(rawText+String(raw??""));
    },
    push(raw) {
      // Token spacing is significant: never trim or insert separators here.
      rawText+=String(raw??"");
      rendered=render(rawText);
      return rendered;
    },
    flush(){return rendered;},
    discardPending(){},
    reset(){rawText="";rendered="";},
    get pending(){return "";},
    get text(){return rendered;}
  };
}
