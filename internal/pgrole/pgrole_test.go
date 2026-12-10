package pgrole

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"strings"
	"testing"
)

// TestScramVerifierRFC7677 checks the verifier against the RFC 7677 example
// exchange: a client proof computed from StoredKey must equal the RFC's.
func TestScramVerifierRFC7677(t *testing.T) {
	b64 := base64.StdEncoding
	salt, _ := b64.DecodeString("W22ZaJ0SNY7soEsUEjb6gQ==")
	v, err := scramVerifier("pencil", salt, 4096)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(v, "SCRAM-SHA-256$4096:W22ZaJ0SNY7soEsUEjb6gQ==$") {
		t.Fatalf("verifier %q", v)
	}
	keys := strings.Split(strings.SplitN(v, "$", 3)[2], ":")
	storedKey, _ := b64.DecodeString(keys[0])
	serverKey, _ := b64.DecodeString(keys[1])

	authMsg := "n=user,r=rOprNGfwEbeRWgbNEkqO," +
		"r=rOprNGfwEbeRWgbNEkqO%hvYDpWUa2RaTCAfuxFIlj)hNlF$k0,s=W22ZaJ0SNY7soEsUEjb6gQ==,i=4096," +
		"c=biws,r=rOprNGfwEbeRWgbNEkqO%hvYDpWUa2RaTCAfuxFIlj)hNlF$k0"
	mac := func(key []byte, msg string) []byte {
		m := hmac.New(sha256.New, key)
		m.Write([]byte(msg))
		return m.Sum(nil)
	}
	// ServerSignature = HMAC(ServerKey, AuthMessage)
	if got := b64.EncodeToString(mac(serverKey, authMsg)); got != "6rriTRBi23WpRR/wtup+mMhUZUn/dB5nLTJRsjl95G4=" {
		t.Fatalf("server signature %s", got)
	}
	// The RFC's ClientProof XOR ClientSignature must hash to StoredKey.
	proof, _ := b64.DecodeString("dHzbZapWIk4jUhN+Ute9ytag9zjfMHgsqmmiz7AndVQ=")
	sig := mac(storedKey, authMsg)
	clientKey := make([]byte, len(proof))
	for i := range proof {
		clientKey[i] = proof[i] ^ sig[i]
	}
	if sum := sha256.Sum256(clientKey); !hmac.Equal(sum[:], storedKey) {
		t.Fatal("stored key does not match RFC client proof")
	}
}

func TestWorkspacePassword(t *testing.T) {
	a := WorkspacePassword("s3cret", "rb")
	if len(a) != 64 || a == WorkspacePassword("s3cret", "rc") || a == WorkspacePassword("other", "rb") {
		t.Fatalf("password %q", a)
	}
	if a != WorkspacePassword("s3cret", "rb") {
		t.Fatal("not deterministic")
	}
}

func TestPasswordClause(t *testing.T) {
	c, err := PasswordClause("abc")
	if err != nil || !strings.HasPrefix(c, "password 'SCRAM-SHA-256$4096:") || strings.Contains(c, "abc") {
		t.Fatalf("ascii clause %q %v", c, err)
	}
	c, _ = PasswordClause("pässw'rd")
	if c != "password 'pässw''rd'" {
		t.Fatalf("non-ascii clause %q", c)
	}
}
