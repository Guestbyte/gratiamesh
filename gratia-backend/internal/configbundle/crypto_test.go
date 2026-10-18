package configbundle

import (
	"bytes"
	"strings"
	"testing"
)

func TestEncryptDecryptRoundtrip(t *testing.T) {
	plain := []byte("fake-tar-gz-payload-with-secret-sk-or-v1-ABCDEFGHIJKLMNOPQRSTUV")
	enc, err := EncryptBundle(plain, "correct horse battery")
	if err != nil {
		t.Fatal(err)
	}
	if !IsEncryptedBundle(enc) {
		t.Fatal("magic missing")
	}
	if bytes.Contains(enc, []byte("sk-or-v1")) {
		t.Fatal("plaintext leaked into ciphertext envelope")
	}
	out, err := DecryptBundle(enc, "correct horse battery")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(out, plain) {
		t.Fatal("roundtrip mismatch")
	}
}

func TestDecryptWrongPassphrase(t *testing.T) {
	enc, err := EncryptBundle([]byte("payload-data-here"), "right-pass")
	if err != nil {
		t.Fatal(err)
	}
	_, err = DecryptBundle(enc, "wrong-pass")
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestDecryptTamper(t *testing.T) {
	enc, err := EncryptBundle([]byte("payload-data-here"), "pass")
	if err != nil {
		t.Fatal(err)
	}
	enc[len(enc)-1] ^= 0xff
	_, err = DecryptBundle(enc, "pass")
	if err == nil {
		t.Fatal("expected tamper error")
	}
}

func TestSelectAndPackEncryptedKeepsSecrets(t *testing.T) {
	inv := sampleInventory()
	scope := Scope{Include: []ResourceType{TypeLLMs, TypeDatasources}}
	b, data, err := SelectAndPack(inv, scope, SecretsEncrypted, "dev", "test-passphrase-long")
	if err != nil {
		t.Fatal(err)
	}
	if b.Manifest.SecretsMode != SecretsEncrypted {
		t.Fatalf("mode=%s", b.Manifest.SecretsMode)
	}
	if !IsEncryptedBundle(data) {
		t.Fatal("expected encrypted blob")
	}
	if strings.Contains(string(data), "s3cret") {
		t.Fatal("secret visible in encrypted envelope")
	}
	tarGz, err := DecryptBundle(data, "test-passphrase-long")
	if err != nil {
		t.Fatal(err)
	}
	files, err := Unpack(tarGz)
	if err != nil {
		t.Fatal(err)
	}
	foundKey := false
	for p, body := range files {
		s := string(body)
		if strings.Contains(p, "/llms/") && strings.Contains(s, "sk-or-v1-ABCDEFGHIJKLMNOPQRSTUV") {
			foundKey = true
		}
		if strings.Contains(p, "/datasources/") && strings.Contains(s, "s3cret") {
			foundKey = true
		}
	}
	if !foundKey {
		t.Fatal("expected secrets inside decrypted tar")
	}
}

func TestSelectAndPackEncryptedRequiresPassphrase(t *testing.T) {
	inv := sampleInventory()
	scope := Scope{Include: []ResourceType{TypeLLMs}}
	_, _, err := SelectAndPack(inv, scope, SecretsEncrypted, "dev", "")
	if err == nil {
		t.Fatal("expected passphrase error")
	}
}
