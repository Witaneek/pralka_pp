// Package tcpclient zawiera logikę klienta protokołu projektu: nawiązanie
// połączenia z handshakiem (ID → OK/REFUSED), pobieranie kolekcji obiektów
// oraz ich strumieniowe przetwarzanie z obsługą błędu rzutowania. Logika jest
// wydzielona z polecenia cmd/client, aby można było jej użyć także w testach
// E2E.
package tcpclient

import (
	"encoding/gob"
	"fmt"
	"io"
	"iter"
	"net"

	"pralka/internal/domain"
	"pralka/internal/protocol"
)

// Session reprezentuje otwarte połączenie po udanym handshake'u.
type Session struct {
	id   int
	conn net.Conn
	enc  *gob.Encoder
	dec  *gob.Decoder
}

// Connect łączy się z serwerem, wysyła ID klienta i odbiera status połączenia.
// Zwracany *Session jest niezerowy tylko, gdy status == OK. Dla REFUSED
// zwracane jest (REFUSED, nil, nil).
func Connect(addr string, clientID int) (status string, sess *Session, err error) {
	conn, err := net.Dial("tcp", addr)
	if err != nil {
		return "", nil, err
	}
	enc := gob.NewEncoder(conn)
	dec := gob.NewDecoder(conn)

	if err := enc.Encode(protocol.Request{Op: protocol.OpHello, ClientID: clientID}); err != nil {
		conn.Close()
		return "", nil, err
	}
	var resp protocol.Response
	if err := dec.Decode(&resp); err != nil {
		conn.Close()
		return "", nil, err
	}
	if resp.Status != protocol.StatusOK {
		conn.Close()
		return resp.Status, nil, nil
	}
	return protocol.StatusOK, &Session{id: clientID, conn: conn, enc: enc, dec: dec}, nil
}

// Fetch wysyła prośbę o kolekcję obiektów danej klasy i zwraca odpowiedź.
func (s *Session) Fetch(kind string) (protocol.Response, error) {
	if err := s.enc.Encode(protocol.Request{Op: protocol.OpGet, Kind: kind}); err != nil {
		return protocol.Response{}, err
	}
	var resp protocol.Response
	if err := s.dec.Decode(&resp); err != nil {
		return protocol.Response{}, err
	}
	return resp, nil
}

// Close wysyła BYE i zamyka połączenie.
func (s *Session) Close() error {
	_ = s.enc.Encode(protocol.Request{Op: protocol.OpBye})
	return s.conn.Close()
}

// CastError reprezentuje błąd rzutowania otrzymanego obiektu na oczekiwany typ.
type CastError struct {
	Expected string
	Got      string
}

func (e *CastError) Error() string {
	return fmt.Sprintf("błąd rzutowania: oczekiwano %s, otrzymano %s", e.Expected, e.Got)
}

// seq opakowuje slice w iterator (strumień) — umożliwia strumieniowe
// przetwarzanie kolekcji w stylu Stream API.
func seq[E any](items []E) iter.Seq[E] {
	return func(yield func(E) bool) {
		for _, v := range items {
			if !yield(v) {
				return
			}
		}
	}
}

// assertCast wykonuje "twardą" asercję typu, która PANIKUJE przy niezgodności
// (odpowiednik wyjątku ClassCastException), i przechwytuje ją (recover),
// zamieniając na typowany błąd. To celowa, kontrolowana obsługa błędu
// rzutowania wymagana przez specyfikację.
func assertCast[T domain.Entity](e domain.Entity) (out T, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = &CastError{Expected: fmt.Sprintf("%T", out), Got: fmt.Sprintf("%T", e)}
		}
	}()
	out = e.(T) // panikuje, jeśli e nie jest typu T
	return out, nil
}

// ProcessResult podsumowuje wynik strumieniowego przetwarzania kolekcji.
type ProcessResult struct {
	OK     int // liczba poprawnie zrzutowanych i przetworzonych obiektów
	Failed int // liczba obiektów z błędem rzutowania
}

// processAs przetwarza kolekcję strumieniowo, rzutując każdy element na typ T.
// Obiekty poprawnie zrzutowane są wypisywane wraz z ID klienta; przy błędzie
// rzutowania wypisywany jest komunikat i obiekt jest pomijany.
func processAs[T domain.Entity](w io.Writer, clientID int, resp protocol.Response) ProcessResult {
	var res ProcessResult
	for e := range seq(resp.Items) {
		v, err := assertCast[T](e)
		if err != nil {
			res.Failed++
			fmt.Fprintf(w, "[klient #%d] ⚠ %v — obiekt pominięty\n", clientID, err)
			continue
		}
		res.OK++
		fmt.Fprintf(w, "[klient #%d] %s\n", clientID, v.String())
	}
	return res
}

// ProcessResponse wybiera oczekiwany typ na podstawie nazwy klasy i przetwarza
// odpowiedź strumieniowo. Dla nieznanej klasy oczekuje typu User — co przy
// celowo błędnej odpowiedzi serwera wywoła obsłużony błąd rzutowania.
func ProcessResponse(w io.Writer, clientID int, expectKind string, resp protocol.Response) ProcessResult {
	switch expectKind {
	case "user":
		return processAs[domain.User](w, clientID, resp)
	case "device":
		return processAs[domain.Device](w, clientID, resp)
	case "program":
		return processAs[domain.Program](w, clientID, resp)
	case "reservation":
		return processAs[domain.Reservation](w, clientID, resp)
	default:
		return processAs[domain.User](w, clientID, resp)
	}
}
