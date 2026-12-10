// Package pgrole derives workspace role passwords and builds Postgres
// SCRAM-SHA-256 password verifiers, so role passwords are set with
// ALTER ROLE … PASSWORD 'SCRAM-SHA-256$…' and the plaintext never appears in
// a (possibly logged) SQL statement.
package pgrole

import (
	"crypto/hmac"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"strings"
)

// scramIterations matches the Postgres default (scram_iterations = 4096).
const scramIterations = 4096

// WorkspacePassword is the login password of role ws_<name>:
// hex(HMAC-SHA256(key=secret, msg="ws:"+name)). It is derived, never stored.
func WorkspacePassword(secret, name string) string {
	m := hmac.New(sha256.New, []byte(secret))
	m.Write([]byte("ws:" + name))
	return hex.EncodeToString(m.Sum(nil))
}

// ScramVerifier returns a Postgres SCRAM-SHA-256 verifier for password with
// a random salt: SCRAM-SHA-256$<iter>:<salt>$<StoredKey>:<ServerKey>.
func ScramVerifier(password string) (string, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	return scramVerifier(password, salt, scramIterations)
}

func scramVerifier(password string, salt []byte, iter int) (string, error) {
	salted, err := pbkdf2.Key(sha256.New, password, salt, iter, sha256.Size)
	if err != nil {
		return "", err
	}
	clientKey := hmacSum(salted, "Client Key")
	storedKey := sha256.Sum256(clientKey)
	serverKey := hmacSum(salted, "Server Key")
	b64 := base64.StdEncoding
	return fmt.Sprintf("SCRAM-SHA-256$%d:%s$%s:%s", iter, b64.EncodeToString(salt),
		b64.EncodeToString(storedKey[:]), b64.EncodeToString(serverKey)), nil
}

func hmacSum(key []byte, msg string) []byte {
	m := hmac.New(sha256.New, key)
	m.Write([]byte(msg))
	return m.Sum(nil)
}

// PasswordClause returns the SQL "PASSWORD '…'" clause for password. It is a
// SCRAM verifier for printable-ASCII passwords; Postgres applies SASLprep to
// non-ASCII passwords, which this package does not implement, so those fall
// back to a quoted plaintext literal the server hashes itself.
func PasswordClause(password string) (string, error) {
	if isPrintableASCII(password) {
		v, err := ScramVerifier(password)
		if err != nil {
			return "", err
		}
		return "password '" + v + "'", nil
	}
	return "password '" + strings.ReplaceAll(password, "'", "''") + "'", nil
}

func isPrintableASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < 0x20 || s[i] > 0x7e {
			return false
		}
	}
	return true
}
