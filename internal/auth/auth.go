// Package auth dostarcza hashowanie haseł (bcrypt) oraz generowanie tokenów
// sesji. Logika jest ukryta za interfejsem store.Hasher, dzięki czemu w
// testach można podstawić szybką atrapę zamiast kosztownego bcrypta.
package auth

import (
	"crypto/rand"
	"encoding/hex"

	"golang.org/x/crypto/bcrypt"
)

// BcryptHasher implementuje hashowanie haseł z użyciem algorytmu bcrypt.
type BcryptHasher struct {
	Cost int
}

// NewHasher zwraca hasher z domyślnym, bezpiecznym kosztem bcrypta.
func NewHasher() BcryptHasher {
	return BcryptHasher{Cost: bcrypt.DefaultCost}
}

// Hash zwraca hash bcrypt dla podanego hasła.
func (h BcryptHasher) Hash(password string) (string, error) {
	cost := h.Cost
	if cost == 0 {
		cost = bcrypt.DefaultCost
	}
	b, err := bcrypt.GenerateFromPassword([]byte(password), cost)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// Compare sprawdza, czy podane hasło odpowiada zapisanemu hashowi.
func (h BcryptHasher) Compare(hash, password string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
}

// NewToken generuje losowy, kryptograficznie bezpieczny token sesji.
func NewToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}
