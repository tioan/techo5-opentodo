// Command fakeopentodo serves a few sample OpenTodo tasks, as much of OpenTodo's API as
// techo5-opentodo uses, for trying the add-on with TECHO5's fake daemon and for its screenshots:
//
//	go run ./cmd/fakeopentodo -addr 127.0.0.1:8093 -token demo
//
// The tasks are dated from the day it starts, in -tz. Marking one done is kept in memory and logged.
package main

import (
	"flag"
	"log"
	"net/http"
	"time"
	_ "time/tzdata"

	"github.com/tioan/techo5-opentodo/internal/fakeot"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:8093", "where to listen")
	token := flag.String("token", "demo", "the full access token it takes")
	read := flag.String("read-token", "demo-read", "a read token it takes, which may not mark tasks done")
	tz := flag.String("tz", "America/Chicago", "the time zone the sample dates are counted in (the fake daemon's)")
	flag.Parse()
	zone, err := time.LoadLocation(*tz)
	if err != nil {
		log.Fatal(err)
	}
	s := fakeot.New(*token, time.Now(), zone)
	s.ReadOnly = *read
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		log.Printf("%s %s", r.Method, r.URL.Path)
		s.ServeHTTP(w, r)
	})
	log.Printf("fake OpenTodo on http://%s, token %q", *addr, *token)
	log.Fatal(http.ListenAndServe(*addr, h))
}
