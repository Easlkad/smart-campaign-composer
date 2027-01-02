package account

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"strconv"
	"strings"
)

const (
	algorithm = "pbkdf2-sha256"
	// iterations follows the advice of OWASP for this algorithm.
	iterations = 600_000
	saltBytes  = 16
	keyBytes   = 32
)

// HashPassword returns everything that CheckPassword needs in one text. A later
// version may use more iterations, and still understand the older hashes.
func HashPassword(password string) (string, error) { return hashWith(password, iterations) }

func hashWith(password string, rounds int) (string, error) {
	salt := make([]byte, saltBytes)
	rand.Read(salt) // Never fails.
	key, err := pbkdf2.Key(sha256.New, password, salt, rounds, keyBytes)
	if err != nil {
		return "", fmt.Errorf("hash password: %w", err)
	}
	encode := base64.RawStdEncoding.EncodeToString
	return strings.Join([]string{algorithm, strconv.Itoa(rounds), encode(salt), encode(key)}, "$"), nil
}

// CheckPassword takes as long for a wrong password as for the right one. An
// error means that the hash is damaged.
func CheckPassword(hash, password string) (bool, error) {
	parts := strings.Split(hash, "$")
	if len(parts) != 4 || parts[0] != algorithm {
		return false, fmt.Errorf("unknown kind of password hash")
	}
	rounds, err := strconv.Atoi(parts[1])
	if err != nil || rounds < 1 {
		return false, fmt.Errorf("damaged password hash")
	}
	salt, saltErr := base64.RawStdEncoding.DecodeString(parts[2])
	want, wantErr := base64.RawStdEncoding.DecodeString(parts[3])
	if saltErr != nil || wantErr != nil || len(want) != keyBytes {
		return false, fmt.Errorf("damaged password hash")
	}
	got, err := pbkdf2.Key(sha256.New, password, salt, rounds, keyBytes)
	if err != nil {
		return false, fmt.Errorf("check password: %w", err)
	}
	return subtle.ConstantTimeCompare(got, want) == 1, nil
}
