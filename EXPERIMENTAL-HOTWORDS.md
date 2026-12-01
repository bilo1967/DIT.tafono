# Esperimento Hot words

La Build 24 usa modified beam search e il tokenizer predefinito di Kroko. [Pacchetto Build 24](https://github.com/bilo1967/DIT.tafono/actions/runs/46768996982/artifacts/15549639885)

Problemi osservati durante la prova su Windows:

- Dopo aver aggiunto una hotword e riavviato l'app, l'editor modale è finito dietro la finestra principale e ha bloccato l'interazione.
- Alla chiusura dell'app, il riquadro di trascrizione della modalità compatta è rimasto aperto.
- La hotword provata non sembrava influenzare il riconoscimento.

Restano da riprodurre i due problemi di finestra e da misurare l'effetto sul riconoscimento italiano con lo stesso audio e lo stesso decoder, con e senza la lista.
