//go:build inputtest

package desktop

import (
	"fmt"
	"log"
)

const testSentence = "Prova DIT.tafono Portable: perché l’accento è già qui."

// RunInputTest is the original console test of Unicode input.
func RunInputTest() error {
	requests := make(chan focusTarget, 1)
	defer close(requests)
	go func() {
		for target := range requests {
			if err := insertAtFocus(target, testSentence); err != nil {
				log.Print(err)
				continue
			}
			log.Print("Frase di prova inviata.")
		}
	}()

	fmt.Println("DIT.tafono — prova Ctrl+Win. Premi Ctrl e poi Win. Ctrl+C qui per uscire.")
	var target focusTarget
	return runHotkey(func(event hotkeyEvent) {
		if event.started {
			target = currentFocus()
		}
		if event.finished {
			select {
			case requests <- target:
			default:
			}
		}
	}, nil)
}
