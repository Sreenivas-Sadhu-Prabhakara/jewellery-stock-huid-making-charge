// Command jewellery-stock-huid-making-charge keeps a small jeweller's stock by
// purity, gross and net weight and recorded HUID, and bills from it: the day's
// metal rate the owner typed in, times the net weight, times the purity, plus
// making charges per gram or flat, plus wastage if the shop charges it, plus
// the GST rates the owner has confirmed — and prints a bill that shows the
// customer exactly how every figure on it was arrived at.
//
// It is one binary with no dependencies outside the Go standard library. It
// serves a small web interface on the loopback address and stores everything in
// a plain JSON file on the same machine. It makes NO outbound network
// connection of any kind: no metal-rate feed, no telemetry, no update check,
// and no link to any portal. The day's rate is typed in, because fetching it is
// not something this tool does.
//
// The data file holds the shop's stock and its customers' names. It stays on
// the machine it was written on.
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
	addr := flag.String("addr", "127.0.0.1:8631", "address to listen on; loopback only unless you deliberately change it")
	data := flag.String("data", "./jewellery-stock-huid-making-charge-data.json", "path to the local data file")
	flag.Parse()

	if err := run(*addr, *data); err != nil {
		log.Fatalf("jewellery-stock-huid-making-charge: %v", err)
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
	out.Printf("Jewellery stock, HUID and making-charge biller")
	out.Printf("  open      http://%s", listener.Addr().String())
	out.Printf("  data file %s", store.Path())
	out.Printf("  offline   the day's rate is typed in; nothing is fetched and nothing is sent anywhere")
	for _, note := range store.Notes() {
		out.Printf("  note      %s", note)
	}
	out.Printf("  stop with Ctrl-C")

	if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
