package domain

import "fmt"

// Role określa rolę użytkownika w systemie (rozdział uprawnień
// Student / Administrator wymagany przez specyfikację).
type Role string

const (
	RoleStudent Role = "student"
	RoleAdmin   Role = "admin"
)

// User reprezentuje konto użytkownika systemu.
type User struct {
	UserID       int
	Name         string
	Email        string
	PasswordHash string // hash hasła (bcrypt) — nigdy nie jest wysyłany do klientów
	Role         Role
}

// NewUser to konstruktor klasy User. Hasło przekazywane jest już w postaci
// zahaszowanej (hashowanie realizuje pakiet internal/auth), dzięki czemu
// pakiet domeny pozostaje wolny od zależności kryptograficznych.
func NewUser(id int, name, email, passwordHash string, role Role) User {
	return User{
		UserID:       id,
		Name:         name,
		Email:        email,
		PasswordHash: passwordHash,
		Role:         role,
	}
}

func (u User) Kind() string { return "user" }
func (u User) Ordinal() int { return u.UserID }

// String to odpowiednik metody toString.
func (u User) String() string {
	return fmt.Sprintf("User{id=%d, name=%q, email=%q, role=%s}",
		u.UserID, u.Name, u.Email, u.Role)
}

// Equals porównuje użytkowników po tożsamości (id + e-mail). Nazwa wyświetlana
// oraz hash hasła są celowo pominięte, aby równość była stabilna po edycji
// profilu.
func (u User) Equals(other User) bool {
	return u.UserID == other.UserID && u.Email == other.Email
}

// IsAdmin informuje, czy użytkownik ma rolę administratora.
func (u User) IsAdmin() bool { return u.Role == RoleAdmin }

// Sanitized zwraca kopię użytkownika bez hasha hasła — bezpieczną do
// serializacji i wysłania do klienta.
func (u User) Sanitized() User {
	u.PasswordHash = ""
	return u
}
