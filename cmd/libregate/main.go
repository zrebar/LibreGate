package main

import (
	"flag"
	"fmt"
	"log"
	"os"

	"github.com/zrebar/LibreGate/internal/config"
	"github.com/zrebar/LibreGate/internal/gui"
	"github.com/zrebar/LibreGate/internal/vpn"
	"github.com/zrebar/LibreGate/pkg/vpngate"
)

// Version is overridden at build time via -ldflags "-X main.Version=vX.Y.Z".
var Version = "dev"

func main() {
	showVersion := flag.Bool("version", false, "Print LibreGate version and exit")
	flag.Usage = printCLIHelp
	flag.Parse()

	if *showVersion {
		fmt.Printf("LibreGate %s\n", Version)
		os.Exit(0)
	}

	cfg, err := config.Load()
	if err != nil {
		log.Printf("Warning: failed to load config, using defaults: %v", err)
		cfg = config.Default()
	}

	snap := cfg.Snapshot()
	client, err := vpngate.NewClientWithOptions(vpngate.ClientOptions{
		MirrorURLs:        snap.MirrorURLs,
		AllowHTTPFallback: snap.AllowHTTPFallback,
		ProxyURL:          snap.ProxyURL,
	})
	if err != nil {
		log.Printf("Warning: invalid network/proxy config, using default client: %v", err)
		client = vpngate.NewClient()
	}

	store := vpn.NewStore(client)
	connector := vpn.NewConnector()

	if args := flag.Args(); len(args) > 0 {
		os.Exit(runCLI(args, cfg, store, connector))
	}

	application := gui.NewApp(cfg, store, connector, Version)
	if err := application.Run(); err != nil {
		log.Fatalf("Failed to run LibreGate: %v", err)
	}
}
