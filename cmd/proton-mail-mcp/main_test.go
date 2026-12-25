package main

import (
	"crypto/sha256"
	"strings"
	"testing"
)

func TestParseFingerprint(t *testing.T) {
	good := strings.Repeat("AB:", 31) + "AB"
	if len(parseFingerprint(" "+good+"\n")) != sha256.Size {
		t.Error("rejected a good fingerprint")
	}
	if parseFingerprint("SHA256 Fingerprint="+good) != nil {
		t.Error("accepted a labelled fingerprint")
	}
}

func TestListenAddr(t *testing.T) {
	t.Setenv("BIND_ADDR", "")
	t.Setenv("PORT", "")
	if got := listenAddr(); got != "127.0.0.1:8080" {
		t.Errorf("default listenAddr = %q, want loopback", got)
	}
	t.Setenv("BIND_ADDR", "0.0.0.0")
	t.Setenv("PORT", "9090")
	if got := listenAddr(); got != "0.0.0.0:9090" {
		t.Errorf("opt-in listenAddr = %q, want 0.0.0.0:9090", got)
	}
}
