package main

import (
	"archive/zip"
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"strings"
)

// releaseKey is the DER-encoded public key pinned at build time.
var releaseKey string

func verifiedExecutable(name string, archive, checksums, signature []byte) ([]byte, error) {
	der, err := base64.StdEncoding.DecodeString(releaseKey)
	if err != nil {
		return nil, err
	}
	key, err := x509.ParsePKIXPublicKey(der)
	if err != nil {
		return nil, errors.New("this build has no release verification key")
	}
	pub, ok := key.(ed25519.PublicKey)
	if !ok || !ed25519.Verify(pub, checksums, signature) {
		return nil, errors.New("invalid release manifest signature")
	}
	expected := fmt.Sprintf("%x  %s", sha256.Sum256(archive), name)
	if !strings.Contains("\n"+string(checksums)+"\n", "\n"+expected+"\n") {
		return nil, errors.New("release checksum mismatch")
	}
	z, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		return nil, err
	}
	if len(z.File) != 1 || z.File[0].Name != "bonghos.exe" || !z.File[0].Mode().IsRegular() || z.File[0].UncompressedSize64 > 256<<20 {
		return nil, errors.New("unexpected Windows package")
	}
	f, err := z.File[0].Open()
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(f)
}
