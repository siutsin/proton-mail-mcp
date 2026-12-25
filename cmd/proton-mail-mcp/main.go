// Command proton-mail-mcp is a Proton Mail MCP server. It talks IMAP and SMTP to
// Bridge on loopback only. It is read-only unless WRITE or SEND_TO is set.
package main

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"log"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/siutsin/proton-mail-mcp/internal/mcp"
	"github.com/siutsin/proton-mail-mcp/internal/message"
)

var version = "dev" // Set by the linker.

// parseFingerprint returns nil for a value that is not a SHA-256 hash, so that
// the login fails closed.
func parseFingerprint(v string) []byte {
	sum, err := hex.DecodeString(strings.ReplaceAll(strings.TrimSpace(v), ":", ""))
	if err != nil || len(sum) != sha256.Size {
		return nil
	}
	return sum
}

// listenAddr is loopback unless BIND_ADDR opts in to a wider bind. The
// server has no auth of its own, so a wider bind needs a gated route in
// front of it.
func listenAddr() string {
	return net.JoinHostPort(cmp.Or(os.Getenv("BIND_ADDR"), "127.0.0.1"),
		cmp.Or(os.Getenv("PORT"), "8080"))
}

func main() {
	cfg := mcp.Config{
		Addr:        "127.0.0.1:1143",
		SMTPAddr:    "127.0.0.1:1025",
		User:        os.Getenv("PROTON_ADDRESS"),
		Password:    os.Getenv("BRIDGE_PASSWORD"),
		Fingerprint: parseFingerprint(os.Getenv("BRIDGE_TLS_FINGERPRINT")),
		FromName:    message.CleanField(os.Getenv("FROM_NAME"), 200),
		Write:       os.Getenv("WRITE") == "true",
		Version:     version,
	}
	var err error
	if cfg.SendTo, err = mcp.ParseSendTo(os.Getenv("SEND_TO")); err != nil {
		log.Fatalf("SEND_TO: %v", err)
	}
	if (cfg.Write || len(cfg.SendTo) > 0) && !mcp.ValidAddress(cfg.User) {
		log.Fatal("PROTON_ADDRESS is not a plain address")
	}
	s := mcp.New(cfg, os.Stdout)
	go func() {
		for {
			s.CheckHealth(context.Background())
			time.Sleep(time.Minute)
		}
	}()
	srv := &http.Server{
		Addr:        listenAddr(),
		Handler:     s.Handler(),
		ReadTimeout: mcp.BodyTimeout,
		// A client that stops reading must not keep its slot. Calls end before this.
		WriteTimeout: 10 * time.Minute,
	}
	log.Fatal(srv.ListenAndServe())
}
