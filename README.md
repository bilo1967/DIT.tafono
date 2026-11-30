# DIT.tafono

Prototipo Windows per la dettatura. Si avvia come barra compatta, in primo piano e senza la cornice di Windows. Si può spostare trascinando la zona del misuratore. Il pulsante di espansione apre la vista completa con l’ultimo paragrafo, gli Appunti, l’editor dei comandi e le impostazioni. La barra del titolo della vista completa permette di trascinare la finestra.

## Prova dell’interfaccia

Scarica l’artefatto `DIT.tafono-windows-amd64` dall’ultima esecuzione riuscita del [workflow Windows](https://github.com/bilo1967/DIT.tafono/actions/workflows/windows.yml), estrai lo ZIP e avvia `DIT.tafono.exe`.

- Fai clic sul microfono per accenderlo o spegnerlo. Puoi anche tenere premuto **Ctrl**, poi premere **Win**. Il microfono si spegne quando rilasci uno dei due tasti, se non lo avevi già attivato con un clic.
- Apri le **Impostazioni** per passare fra ocra, verde e blu. Disattiva **Simula dettatura e attività audio** per provare il misuratore con il microfono reale.
- Impostazioni, Comandi vocali e Appunti si aprono in finestre modali. Negli Appunti puoi copiare o eliminare singoli segmenti e svuotare l’intera cronologia della sessione.
- Il testo, i comandi vocali e l’inserimento nell’applicazione attiva saranno collegati alla pipeline di [LS.DIT](https://github.com/bilo1967/LS.DIT) dopo la revisione dell’interfaccia.

## Compilazione

Da PowerShell, con Go 1.26 e WebView2:

```powershell
go test -mod=mod ./...
go build -mod=mod -trimpath -ldflags "-H windowsgui" -o DIT.tafono.exe .
```

Per compilare la prima prova di inserimento Unicode in console:

```powershell
go build -mod=mod -trimpath -tags inputtest -o DIT.tafono-inputtest.exe .
```
