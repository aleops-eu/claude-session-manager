// Command signsums generates the release signing key and signs checksum files.
//
//	signsums keygen <private-out-file>   prints the public key (base64)
//	signsums sign <file>...              key from $UPDATE_SIGNING_KEY
package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
)

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "signsums:", err)
		os.Exit(1)
	}
}

func run(args []string, out io.Writer) error {
	if len(args) < 2 {
		return errors.New("usage: signsums keygen <private-out-file> | sign <file>...")
	}
	switch args[0] {
	case "keygen":
		pub, priv, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			return err
		}
		f, err := os.OpenFile(args[1], os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err != nil {
			return err
		}
		_, werr := f.WriteString(base64.StdEncoding.EncodeToString(priv) + "\n")
		if cerr := f.Close(); werr == nil {
			werr = cerr
		}
		if werr != nil {
			return werr
		}
		_, err = fmt.Fprintln(out, base64.StdEncoding.EncodeToString(pub))
		return err
	case "sign":
		raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(os.Getenv("UPDATE_SIGNING_KEY")))
		if err != nil || len(raw) != ed25519.PrivateKeySize {
			return errors.New("UPDATE_SIGNING_KEY missing or malformed")
		}
		priv := ed25519.PrivateKey(raw)
		for _, p := range args[1:] {
			data, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			sig := base64.StdEncoding.EncodeToString(ed25519.Sign(priv, data)) + "\n"
			if err := os.WriteFile(p+".sig", []byte(sig), 0o644); err != nil {
				return err
			}
		}
		return nil
	}
	return fmt.Errorf("unknown command %q", args[0])
}
