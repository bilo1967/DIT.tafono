# DIT.tafono — prova di revisione del testo

Ramo sperimentale basato sulla Build 37. Non contiene modifiche alla normale applicazione.

1. Chiudere DIT.tafono, altrimenti i due hook Ctrl+Win possono interferire.
2. Avviare DIT.tafono-inputtest.exe con doppio clic.
3. Aprire un documento vuoto in Notepad o Word e posizionare il cursore.
4. Premere F8 una volta. Si vedrà una sequenza di 12 risultati simulati, uno ogni 500 ms. F8 interrompe una prova in corso.
5. Attendere COMPLETE nel log, poi ripetere su un documento vuoto usando Ctrl+Win, tenendoli entrambi premuti per almeno 6 secondi.
6. Rilasciare i tasti e ripetere almeno tre volte, anche con una pausa breve. Non cambiare la posizione del cursore né digitare durante le prove.

Risultato finale atteso in ciascuna prova completa:

> Oggi parleremo di informatica. È già tardi.

La simulazione comprende una parola spezzata, una correzione che accorcia il testo, un comando vocale che diventa punteggiatura, una maiuscola e un risultato finale ripetuto. Il log DIT.tafono-inputtest.log viene creato accanto all'eseguibile e riporta il testo atteso, il suffisso da eliminare, quello da aggiungere, lo stato dei modificatori e gli eventi accettati da SendInput. Non è una lettura del documento target.

La prova usa SendInput con backspace e testo Unicode, non gli appunti. In modalità Ctrl+Win, Ctrl viene temporaneamente neutralizzato e ripristinato nello stesso batch. Se il focus o i modificatori cambiano, la prova si arresta anziché tentare ulteriori modifiche. Usare soltanto un documento vuoto: l'algoritmo non verifica il caret dentro lo stesso controllo né le eventuali modifiche automatiche di Word.

Non servono Wails, WebView2, Kroko, microfono, runtime ASR o modelli. Ctrl+C nella console termina l'eseguibile.
