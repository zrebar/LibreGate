package main

import (
	"flag"
	"io"
	"slices"
	"testing"

	"github.com/zrebar/LibreGate/internal/vpn"
)

func TestParseArgsAllowsFlagsAnywhere(t *testing.T) {
	for _, args := range [][]string{
		{"united", "states", "--verbose", "--timeout", "5"},
		{"--verbose", "united", "--timeout=5", "states"},
	} {
		fs := flag.NewFlagSet("t", flag.ContinueOnError)
		verbose := fs.Bool("verbose", false, "")
		timeout := fs.Int("timeout", 0, "")
		pos, err := parseArgs(fs, args)
		if err != nil {
			t.Fatalf("%v: unexpected error %v", args, err)
		}
		if !*verbose || *timeout != 5 || !slices.Equal(pos, []string{"united", "states"}) {
			t.Fatalf("%v: got verbose=%v timeout=%d pos=%v", args, *verbose, *timeout, pos)
		}
	}
}

func TestParseArgsHelpExitsZero(t *testing.T) {
	fs := flag.NewFlagSet("t", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	_, err := parseArgs(fs, []string{"-h"})
	if code := flagExitCode(err); code != exitOK {
		t.Fatalf("expected exit %d for -h, got %d", exitOK, code)
	}
	_, err = parseArgs(fs, []string{"--bogus"})
	if code := flagExitCode(err); code != exitUsage {
		t.Fatalf("expected exit %d for unknown flag, got %d", exitUsage, code)
	}
}

func TestMatchesCountry(t *testing.T) {
	jp := vpn.Server{Country: "Japan", CountryCode: "JP"}
	kr := vpn.Server{Country: "Korea Republic of", CountryCode: "KR"}
	cases := []struct {
		srv   vpn.Server
		query string
		want  bool
	}{
		{jp, "jp", true},
		{jp, "JAPAN", true},
		{jp, "", true},
		{jp, "ja", false}, // 2 letters must be an exact code
		{kr, "korea", true},
		{kr, "JP", false},
	}
	for _, c := range cases {
		if got := matchesCountry(c.srv, c.query); got != c.want {
			t.Errorf("matchesCountry(%s, %q) = %v, want %v", c.srv.Country, c.query, got, c.want)
		}
	}
}

func TestValidateProto(t *testing.T) {
	if p, err := validateProto(" tcp "); err != nil || p != "TCP" {
		t.Fatalf("got %q, %v", p, err)
	}
	if _, err := validateProto("icmp"); err == nil {
		t.Fatal("expected error for invalid protocol")
	}
}
