package protocol

import (
	"bytes"
	"encoding/gob"
	"net"
	"testing"
	"time"

	"pralka/internal/domain"
)

// sampleItems zwraca heterogeniczną kolekcję obiektów wszystkich klas.
func sampleItems() []domain.Entity {
	from := time.Date(2026, 6, 14, 10, 0, 0, 0, time.Local)
	return []domain.Entity{
		domain.NewUser(1, "Jan", "jan@x.pl", "", domain.RoleStudent).Sanitized(),
		domain.NewDevice(2, domain.DeviceWasher, domain.StatusAvailable),
		domain.NewProgram(3, "Szybki", "standard", 30, domain.DeviceWasher),
		domain.NewReservation(4, 1, 2, 3, from, from.Add(time.Hour)),
	}
}

// TestGobRoundTripHeterogeneousCollection sprawdza serializację i
// deserializację polimorficznej kolekcji ([]domain.Entity) przez gob.
func TestGobRoundTripHeterogeneousCollection(t *testing.T) {
	orig := Response{Status: StatusData, Kind: "mix", Items: sampleItems()}

	var buf bytes.Buffer
	if err := gob.NewEncoder(&buf).Encode(orig); err != nil {
		t.Fatalf("kodowanie: %v", err)
	}
	var got Response
	if err := gob.NewDecoder(&buf).Decode(&got); err != nil {
		t.Fatalf("dekodowanie: %v", err)
	}

	if got.Status != orig.Status || got.Kind != orig.Kind {
		t.Errorf("nagłówek odpowiedzi nie zgadza się po deserializacji")
	}
	if len(got.Items) != len(orig.Items) {
		t.Fatalf("liczba obiektów = %d, oczekiwano %d", len(got.Items), len(orig.Items))
	}

	// Każdy obiekt musi zachować swój konkretny typ i wartość.
	assertEntityEqual(t, orig.Items[0], got.Items[0])
	assertEntityEqual(t, orig.Items[1], got.Items[1])
	assertEntityEqual(t, orig.Items[2], got.Items[2])
	assertEntityEqual(t, orig.Items[3], got.Items[3])
}

func assertEntityEqual(t *testing.T, want, got domain.Entity) {
	t.Helper()
	switch w := want.(type) {
	case domain.User:
		g, ok := got.(domain.User)
		if !ok || !w.Equals(g) {
			t.Errorf("User nie zgadza się po deserializacji: %v vs %v", want, got)
		}
	case domain.Device:
		g, ok := got.(domain.Device)
		if !ok || !w.Equals(g) {
			t.Errorf("Device nie zgadza się po deserializacji: %v vs %v", want, got)
		}
	case domain.Program:
		g, ok := got.(domain.Program)
		if !ok || !w.Equals(g) {
			t.Errorf("Program nie zgadza się po deserializacji: %v vs %v", want, got)
		}
	case domain.Reservation:
		g, ok := got.(domain.Reservation)
		if !ok || !w.Equals(g) {
			t.Errorf("Reservation nie zgadza się po deserializacji: %v vs %v", want, got)
		}
	default:
		t.Errorf("nieznany typ obiektu: %T", want)
	}
}

// TestExchangeOverPipe testuje lokalną wymianę komunikatów między komponentami
// przez połączone gniazda w pamięci (net.Pipe — odpowiednik "mockowania
// gniazd"). Symuluje pełną wymianę: klient → Request, serwer → Response.
func TestExchangeOverPipe(t *testing.T) {
	clientConn, serverConn := net.Pipe()
	defer clientConn.Close()
	defer serverConn.Close()

	// Strona serwera: odbiera żądanie i odsyła kolekcję.
	go func() {
		dec := gob.NewDecoder(serverConn)
		enc := gob.NewEncoder(serverConn)
		var req Request
		if err := dec.Decode(&req); err != nil {
			return
		}
		_ = enc.Encode(Response{Status: StatusData, Kind: req.Kind, Items: sampleItems()})
	}()

	// Strona klienta: wysyła żądanie i odbiera odpowiedź.
	enc := gob.NewEncoder(clientConn)
	dec := gob.NewDecoder(clientConn)
	if err := enc.Encode(Request{Op: OpGet, ClientID: 42, Kind: "device"}); err != nil {
		t.Fatalf("wysłanie żądania: %v", err)
	}
	var resp Response
	if err := dec.Decode(&resp); err != nil {
		t.Fatalf("odbiór odpowiedzi: %v", err)
	}

	if resp.Status != StatusData || resp.Kind != "device" {
		t.Errorf("nieoczekiwana odpowiedź: %+v", resp)
	}
	if len(resp.Items) != 4 {
		t.Errorf("oczekiwano 4 obiektów, otrzymano %d", len(resp.Items))
	}
}
