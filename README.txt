DIT.tafono Portable
===================
A voice dictation application for Windows
Author: Gabriele Carioli
DIT - University of Bologna

1. Getting started
------------------
Extract the entire ZIP archive into a folder where you can save files.
Double-click DIT.tafono.exe. No installation is required.

On first launch, the application downloads an Italian Community speech
recognition model. Wait until it is ready. An internet connection is
needed to download models. Speech recognition runs on your computer.

2. Dictating text
-----------------
Open a document or any application where you can type text, and place
the cursor where you want the text to appear.

Hold Ctrl+Win:
  Hold Ctrl and press the Windows key. Speak while holding both keys.
  A floating preview shows your text. Release the keys to insert it
  into the application selected at that moment.

Click the microphone:
  Click the microphone on the DIT.tafono bar and start speaking.
  Text appears in your document as you speak and may be corrected
  automatically. Click the microphone again to finish.

  Avoid moving the text cursor or editing the document during dictation.
  If you switch to another application, text insertion stops, but
  dictation continues in DIT.tafono. You can recover the text from
  Clipboard. Clicking DIT.tafono itself temporarily suspends insertion;
  return to your original document to continue.

3. Windows and Clipboard
------------------------
Use the expand icon to open the larger window, where you can read the
latest paragraph. Use the collapse icon to return to the small bar.
Drag the bar to move it.

Open Clipboard in the larger window to access captured text:
  Copy segment   Copies one entry to the Windows clipboard.
  Delete segment Removes one entry from the list.
  Copy All       Copies all entries, oldest first, separated by blank lines.
  Clear All      Removes all entries from the list.

Paste copied text into any application with Ctrl+V. Deleting entries
does not delete text already inserted into your document. Save important
text in your own document before closing DIT.tafono.

4. Settings
-----------
Expand the window and click the Settings (gear) icon.

Choose your microphone from the list. Click the refresh icon next to
the list if you connect a new microphone.
Choose a recognition language and a model. Click Download to download
and activate a model, or Use to activate a model already downloaded.
Wait until preparation is complete before starting dictation.
Community models do not require a key. Pro models require a Kroko key.
You can also choose a colour palette.

5. Getting a free personal Kroko key
------------------------------------
1. Go to https://kroko.ai/
2. Click Sign in.
3. Register with your email address, or click Sign in with Google.
4. Choose the appropriate profile. For personal or hobby use, click
   GET FREE KEY under Personal/Hobbyist.
5. Copy the key.
6. In DIT.tafono, open Settings and expand Kroko Pro key.
7. Paste the key and click Save key.
8. Select and download a Pro model for your language.

Use the key according to Kroko's terms. Keep it private.
The free personal key is not a general commercial-use licence.

6. Voice commands
------------------
Expand the window and click Voice Commands/Hotwords.
Select the Voice Commands tab. Each entry has a spoken phrase and a
replacement. Click Add command to create an entry, and Save when done.

The default Italian commands include:

  punto fermo          full stop
  virgola              comma
  due punti            colon
  a capo               new line
  altro paragrafo      new paragraph
  lettera maiuscola    capitalize the next spoken letter
  parentesi aperta     opening parenthesis
  parentesi chiusa     closing parenthesis

You can add your own commands in the language you dictate.

For example, enter "metti email" as the spoken phrase and
"name@example.org" as the replacement. Saying "metti email" inserts
the address exactly as entered.

In the replacement field, use:
  \n     new line
  \n\n   new paragraph
  \t     tab
  \\     backslash
  #M     capitalize the next spoken letter

You can also control DIT.tafono by voice. Add your preferred spoken
phrases with the following replacements (including the percent signs):

  Spoken phrase (example)    Replacement
  sospendi dettatura         %PAUSE%
  riprendi dettatura         %RESUME%
  termina dettatura          %STOP%
  riduci finestra            %MINIMIZE%
  espandi finestra           %MAXIMIZE%

PAUSE keeps the microphone active but discards the text spoken during
the pause. Say the RESUME phrase to start collecting text again.
STOP finishes dictation. With Ctrl+Win, release the keys to insert
the collected text.
MINIMIZE returns to the small bar; MAXIMIZE opens the larger window.
The spoken control phrases are not included in the dictated text.

7. Hot words
-------------
Open Voice Commands/Hotwords and select Hot words.
Add names, acronyms or short phrases that the recognizer has difficulty
understanding. Click Save to apply the list.

Bias controls how strongly a word is favoured. Leave the individual
bias empty to use the global setting. A positive value favours a word,
a negative value discourages it, and zero disables that entry.
Start with the default global bias and leave Tokenization on Dynamic
unless you have a reason to change it.

8. Troubleshooting
-------------------
If the wrong microphone is used, check Settings and refresh the list.
If text stops appearing in your document, check which window is active.
Finish the current dictation and start again in the desired document.
If a model cannot be loaded, check your internet connection, available
disk space and, for Pro models, your Kroko key.

If Windows reports a missing runtime, install Microsoft Edge WebView2
Runtime or Microsoft Visual C++ Redistributable (x64), as appropriate.
Keep the extracted application files together.

Project: https://github.com/bilo1967/DIT.tafono
Kroko: https://kroko.ai/
Third-party attribution information is in the licenses folder.

The original DIT.tafono code is licensed under Apache License 2.0.
See LICENSE and NOTICE for the licence and author attribution.
