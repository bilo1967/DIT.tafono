# DIT.tafono

Applicazione di dettatura per Windows. Il primo prototipo verifica la scorciatoia globale e l’inserimento di testo nell’applicazione che ha il focus. La fase successiva userà il riconoscimento Kroko nativo in Go e i comandi vocali di [LS.DIT](https://github.com/bilo1967/LS.DIT).

## Prova su Windows

1. Scarica l’artefatto `DIT.tafono-windows-amd64` dall’ultima esecuzione riuscita del [workflow Windows](https://github.com/bilo1967/DIT.tafono/actions/workflows/windows.yml), estrai lo ZIP e avvia `DIT.tafono.exe`.
2. Porta il cursore in Notepad o Word. Tieni premuto **Ctrl**, poi premi e tieni premuto **Win**. Durante la pressione il testo resta invariato.
3. Rilascia entrambi i tasti, in qualsiasi ordine. Deve comparire una sola volta la frase «Prova DIT.tafono: perché l’accento è già qui.», con accenti e apostrofo.
4. Ripeti in un campo di Chrome e in un messaggio di Outlook. Per verificare il controllo del focus, tieni premuta la combinazione, passa con il mouse a un’altra finestra e rilascia. L’inserimento deve essere annullato.

Il prototipo richiede **Ctrl prima di Win**, così il solo tasto Win passa a Windows. Se premi un terzo tasto durante la prova, l’inserimento viene annullato. Con il prototipo in esecuzione, le scorciatoie di Windows che iniziano con Ctrl e poi Win possono essere intercettate. Per uscire, torna alla console del prototipo e premi **Ctrl+C**.

## Compilazione

Da PowerShell, con Go 1.25 o successivo:

```powershell
go test ./...
go build -trimpath -o DIT.tafono.exe .
```
