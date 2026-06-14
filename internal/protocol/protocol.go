// Package protocol definiuje komunikaty wymieniane między klientem a serwerem
// TCP oraz rejestruje typy domeny dla serializacji gob. Dzięki rejestracji
// można przesyłać heterogeniczną kolekcję ([]domain.Entity) przez gniazdo
// sieciowe (polimorfizm na poziomie transportu).
package protocol

import (
	"encoding/gob"

	"pralka/internal/domain"
)

// Kody operacji wysyłanych przez klienta.
const (
	OpHello = "HELLO" // powitanie + przesłanie ID klienta
	OpGet   = "GET"   // prośba o kolekcję obiektów danej klasy
	OpBye   = "BYE"   // zakończenie sesji
)

// Kody statusu w odpowiedziach serwera.
const (
	StatusOK      = "OK"      // połączenie zaakceptowane
	StatusRefused = "REFUSED" // przekroczono MAX_CLIENTS
	StatusData    = "DATA"    // odpowiedź zawiera kolekcję obiektów
	StatusError   = "ERROR"   // błąd po stronie serwera
)

// Request to komunikat wysyłany przez klienta do serwera.
type Request struct {
	Op       string
	ClientID int    // ID klienta (przy OpHello)
	Kind     string // nazwa żądanej klasy (przy OpGet)
}

// Response to komunikat wysyłany przez serwer do klienta.
type Response struct {
	Status  string
	Message string
	Kind    string          // echo żądanej klasy
	Items   []domain.Entity // przesyłana kolekcja obiektów
}

func init() {
	// Rejestracja konkretnych typów jest niezbędna, aby gob potrafił zakodować
	// i odkodować wartości interfejsu domain.Entity przesyłane w polu Items.
	gob.Register(domain.User{})
	gob.Register(domain.Device{})
	gob.Register(domain.Program{})
	gob.Register(domain.Reservation{})
}
