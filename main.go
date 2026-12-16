// Command techo5-opentodo is a TECHO5 add-on that shows OpenTodo's tasks on the device: a page under
// the Add-ons tab, with Today, the Inbox or chosen projects, where a task is marked done, and a card
// over the clock. It asks the OpenTodo server the owner sets with an API token of its own, and writes
// nothing to the device's storage.
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"
	_ "time/tzdata" // the device's time zone by its name, wherever the add-on runs

	"github.com/HuskerMinion/techo5/echod/pkg/addonapi"
)

// version is the release, set when it is built (-ldflags "-X main.version=v0.1.0").
var version = "dev"

// languageEnv shows the page in this language (de, en) whatever the device's is: for screenshots.
const languageEnv = "TECHO5_OPENTODO_LANGUAGE"

func main() {
	if len(os.Args) > 1 && (os.Args[1] == "-version" || os.Args[1] == "--version") {
		fmt.Println("techo5-opentodo", version)
		return
	}
	logger := log.New(os.Stderr, "", 0)
	if os.Getenv(addonapi.EnvSocket) == "" {
		logger.Fatalf("techo5-opentodo is started by TECHO5 as an add-on: %s is not set", addonapi.EnvSocket)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	a := newApp(logger)
	a.language = os.Getenv(languageEnv)
	logger.Printf("techo5-opentodo %s", version)
	a.run(ctx)
}
