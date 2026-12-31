// sign-update makes the entry of an installer in app.json, see release/release.go:
//
//	sign-update <file with the key> <system> <version> <installer>
//	sign-update new <file for the key>
package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"os"
	"strings"

	"github.com/AlexeyShalaev/vpn-hub/app/core/release"
)

func main() {
	log.SetFlags(0)
	switch {
	case len(os.Args) == 3 && os.Args[1] == "new":
		public, private, err := ed25519.GenerateKey(rand.Reader)
		check(err)
		file, err := os.OpenFile(os.Args[2], os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600) // never replaces a key
		check(err)
		_, err = fmt.Fprintln(file, base64.StdEncoding.EncodeToString(private.Seed()))
		check(err)
		check(file.Close())
		fmt.Println(base64.StdEncoding.EncodeToString(public))
	case len(os.Args) == 5:
		text, err := os.ReadFile(os.Args[1])
		check(err)
		seed, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(text)))
		check(err)
		if len(seed) != ed25519.SeedSize {
			log.Fatal("this is not a key")
		}
		file, err := os.Open(os.Args[4])
		check(err)
		hash := sha256.New()
		size, err := io.Copy(hash, file)
		check(err)
		build := release.Build{Version: os.Args[3], Size: size, SHA256: hex.EncodeToString(hash.Sum(nil))}
		build.Signature = base64.StdEncoding.EncodeToString(ed25519.Sign(ed25519.NewKeyFromSeed(seed), build.Signed(os.Args[2])))
		check(build.Check(os.Args[2], "0.0.0")) // the apps know only one key
		check(json.NewEncoder(os.Stdout).Encode(build))
	default:
		log.Fatal("usage: sign-update <key> <system> <version> <installer> | new <key>")
	}
}

func check(err error) {
	if err != nil {
		log.Fatal(err)
	}
}
