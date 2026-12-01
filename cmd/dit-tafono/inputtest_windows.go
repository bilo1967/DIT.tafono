//go:build inputtest

package main

import (
	"log"

	"github.com/bilo1967/DIT.tafono/internal/desktop"
)

func main() {
	if err := desktop.RunInputTest(); err != nil {
		log.Fatal(err)
	}
}
