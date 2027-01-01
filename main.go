package main

import (
	"log"
	"os"

	"github.com/nya-owo/cloudy/internal/app"
	"github.com/nya-owo/cloudy/internal/automix"
)

func main() {
	// Started by the app to run the models of smart transitions: it
	// answers on its pipes and quits, and never opens a window.
	if automix.IsHelper(os.Args) {
		automix.RunHelper()
	}
	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
