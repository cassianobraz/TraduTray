package main

import (
	"log"

	"github.com/cassianobraz/tradutray/internal/cli"
)

func main() {
	if err := cli.Execute(); err != nil {
		log.Fatal(err)
	}
}
