// Command pre-production-sample-submission keeps the pre-production sample run
// of a garment export order on one register: every sample type, every version
// of it, every courier and AWB it went out on, every buyer comment it came back
// with, and the approvals — including the red seal that releases bulk cutting.
//
// Two facts hold the whole thing up.
//
// An approval belongs to a sample VERSION and never to a sample type. If v2 of
// the fit sample was approved and v3 went out after a comment, a board that
// says "fit sample: approved" is releasing work against a garment the buyer has
// not seen. Every status in this tool is derived from the highest logged
// version and names the version, the party and the date it came from.
//
// The red seal is the gate on bulk. It is recorded explicitly against one
// version, it is never inferred from any other approval, and it stops counting
// the moment a newer version is logged or the style is revised. Bulk cutting
// against an unapproved sample cannot be undone, so the board states plainly
// when bulk is NOT released and what is blocking it.
//
// It is one binary with no dependencies outside the Go standard library. It
// serves a small web interface on the loopback address and stores everything in
// a plain JSON file on the same machine. It makes no outbound network
// connection of any kind: no telemetry, no update check, no mail, no link to
// any buyer's portal.
package main

import (
	"embed"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"time"
)

//go:embed web
var webFiles embed.FS

func main() {
	addr := flag.String("addr", "127.0.0.1:8080", "address to listen on; loopback only unless you deliberately change it")
	data := flag.String("data", "./pre-production-sample-submission-data.json", "path to the local data file")
	flag.Parse()

	if err := run(*addr, *data); err != nil {
		log.Fatalf("pre-production-sample-submission: %v", err)
	}
}

func run(addr, data string) error {
	store, err := OpenStore(data)
	if err != nil {
		return err
	}

	ui, err := fs.Sub(webFiles, "web")
	if err != nil {
		return fmt.Errorf("could not open the embedded interface: %w", err)
	}

	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("could not listen on %s: %w", addr, err)
	}

	server := &http.Server{
		Handler:           NewServer(store, ui),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}

	out := log.New(os.Stdout, "", 0)
	out.Printf("Pre-production sample submission and approval tracker")
	out.Printf("  open      http://%s", listener.Addr().String())
	out.Printf("  data file %s", store.Path())
	out.Printf("  offline   nothing is sent anywhere; stop with Ctrl-C")

	if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
