//go:build inputtest

package main

import "log"

func main() {
	if err := runInputTest(); err != nil {
		log.Fatal(err)
	}
}
