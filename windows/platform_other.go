//go:build !windows

// Nur für Entwicklung und Tests außerhalb von Windows. Keine Verschlüsselung!
package main

import (
	"fmt"
	"os"
)

func protect(b []byte) ([]byte, error)   { return append([]byte(nil), b...), nil }
func unprotect(b []byte) ([]byte, error) { return b, nil }

func endpoints() (string, string) {
	return os.Getenv("QRZ_TEST_XML"), os.Getenv("QRZ_TEST_TILES")
}

func updateAPIBase() string { return os.Getenv("QRZ_TEST_GITHUB") }

func bnetzaURL() string { return os.Getenv("QRZ_TEST_BNETZA") }

func showError(msg string)  { fmt.Fprintln(os.Stderr, msg) }
func openWindow(url string) { fmt.Println(url) }
