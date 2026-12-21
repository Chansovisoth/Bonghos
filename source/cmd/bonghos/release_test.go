package main

import (
	"archive/zip"
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"fmt"
	"testing"
)

func TestVerifiedExecutable(t *testing.T) {
	old := releaseKey
	t.Cleanup(func() { releaseKey = old })
	pub, key, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKIXPublicKey(pub)
	if err != nil {
		t.Fatal(err)
	}
	releaseKey = base64.StdEncoding.EncodeToString(der)
	name := "Bonghos-v1.0.0-windows-amd64.zip"
	for _, entry := range []string{"bonghos.exe", "nested/bonghos.exe", "../bonghos.exe"} {
		var data bytes.Buffer
		z := zip.NewWriter(&data)
		f, err := z.Create(entry)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = f.Write([]byte("binary")); err != nil {
			t.Fatal(err)
		}
		if err = z.Close(); err != nil {
			t.Fatal(err)
		}
		manifest := []byte(fmt.Sprintf("%x  %s\n", sha256.Sum256(data.Bytes()), name))
		sig := ed25519.Sign(key, manifest)
		got, err := verifiedExecutable(name, data.Bytes(), manifest, sig)
		if entry != "bonghos.exe" {
			if err == nil {
				t.Fatal(entry)
			}
			continue
		}
		if err != nil || string(got) != "binary" {
			t.Fatal(err)
		}
		if _, err = verifiedExecutable(name, []byte("changed"), manifest, sig); err == nil {
			t.Fatal("altered archive accepted")
		}
		if _, err = verifiedExecutable(name+"2", data.Bytes(), manifest, sig); err == nil {
			t.Fatal("wrong release accepted")
		}
		sig[0] ^= 1
		if _, err = verifiedExecutable(name, data.Bytes(), manifest, sig); err == nil {
			t.Fatal("invalid signature accepted")
		}
	}
}
