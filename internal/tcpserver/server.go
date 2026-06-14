// Package tcpserver implementuje serwer gniazd TCP zgodny z protokołem
// projektu: obsługuje wielu klientów równocześnie (każdy w osobnej goroutine),
// ogranicza ich liczbę stałą MAX_CLIENTS, odpowiada OK/REFUSED, symuluje
// obciążenie losowym opóźnieniem i serializuje kolekcje obiektów przez gniazdo.
package tcpserver

import (
	"encoding/gob"
	"fmt"
	"log"
	"math/rand"
	"net"
	"sync"
	"time"

	"pralka/internal/domain"
	"pralka/internal/protocol"
	"pralka/internal/store"
)

// MaxClients to maksymalna liczba jednocześnie obsługiwanych klientów
// (odpowiednik stałej MAX_CLIENTS z treści zadania).
const MaxClients = 3

// Server obsługuje połączenia TCP zgodnie z protokołem projektu.
type Server struct {
	store    *store.Store
	sem      chan struct{} // semafor ograniczający liczbę klientów do MaxClients
	maxDelay time.Duration // górna granica losowego opóźnienia (symulacja obciążenia)
	logger   *log.Logger
	ln       net.Listener
	wg       sync.WaitGroup
	rnd      *rand.Rand
	rndMu    sync.Mutex
}

// New tworzy serwer korzystający ze wspólnego magazynu. maxDelay określa górną
// granicę losowego opóźnienia dodawanego przy obsłudze żądań.
func New(st *store.Store, maxDelay time.Duration, logger *log.Logger) *Server {
	if logger == nil {
		logger = log.Default()
	}
	return &Server{
		store:    st,
		sem:      make(chan struct{}, MaxClients),
		maxDelay: maxDelay,
		logger:   logger,
		rnd:      rand.New(rand.NewSource(time.Now().UnixNano())),
	}
}

// Listen wiąże listener z podanym adresem (np. ":9000"). Po sukcesie można
// odczytać rzeczywisty adres metodą Addr (przydatne w testach z portem :0).
func (s *Server) Listen(addr string) error {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	s.ln = ln
	return nil
}

// Addr zwraca rzeczywisty adres nasłuchu.
func (s *Server) Addr() string { return s.ln.Addr().String() }

// Serve uruchamia pętlę akceptującą połączenia. Blokuje aż do zamknięcia
// listenera (Close).
func (s *Server) Serve() {
	s.logger.Printf("[TCP] Serwer nasłuchuje na %s (MAX_CLIENTS=%d)", s.Addr(), MaxClients)
	for {
		conn, err := s.ln.Accept()
		if err != nil {
			return // listener zamknięty
		}
		s.wg.Add(1)
		go s.handle(conn)
	}
}

// Close zatrzymuje serwer i czeka na zakończenie obsługi aktywnych klientów.
func (s *Server) Close() error {
	var err error
	if s.ln != nil {
		err = s.ln.Close()
	}
	s.wg.Wait()
	return err
}

func (s *Server) randDelay() time.Duration {
	if s.maxDelay <= 0 {
		return 0
	}
	s.rndMu.Lock()
	defer s.rndMu.Unlock()
	return time.Duration(s.rnd.Int63n(int64(s.maxDelay)))
}

// handle obsługuje pojedyncze połączenie klienta w osobnej goroutine.
func (s *Server) handle(conn net.Conn) {
	defer s.wg.Done()
	defer conn.Close()

	enc := gob.NewEncoder(conn)
	dec := gob.NewDecoder(conn)

	// 1. Handshake: odbierz powitanie z ID klienta.
	var hello protocol.Request
	if err := dec.Decode(&hello); err != nil {
		return
	}
	clientID := hello.ClientID

	// 2. Próba zajęcia slotu (nieblokująca) → OK / REFUSED.
	select {
	case s.sem <- struct{}{}:
		// slot przyznany
	default:
		s.logger.Printf("[TCP] ODMOWA klientowi #%d — osiągnięto MAX_CLIENTS=%d", clientID, MaxClients)
		_ = enc.Encode(protocol.Response{
			Status:  protocol.StatusRefused,
			Message: fmt.Sprintf("serwer obsługuje już maksymalną liczbę klientów (%d)", MaxClients),
		})
		return
	}
	defer func() { <-s.sem }()

	s.logger.Printf("[TCP] PRZYJĘTO klienta #%d (zajęte sloty: %d/%d)", clientID, len(s.sem), MaxClients)
	if err := enc.Encode(protocol.Response{Status: protocol.StatusOK, Message: "połączenie zaakceptowane"}); err != nil {
		return
	}

	// 3. Pętla obsługi żądań klienta.
	for {
		var req protocol.Request
		if err := dec.Decode(&req); err != nil {
			s.logger.Printf("[TCP] Klient #%d rozłączony", clientID)
			return
		}
		switch req.Op {
		case protocol.OpBye:
			s.logger.Printf("[TCP] Klient #%d zakończył sesję (BYE)", clientID)
			return
		case protocol.OpGet:
			// Losowe opóźnienie symulujące obciążenie — nie blokuje innych
			// klientów, bo każdy obsługiwany jest w osobnej goroutine.
			time.Sleep(s.randDelay())
			if err := enc.Encode(s.buildCollection(clientID, req.Kind)); err != nil {
				return
			}
		default:
			_ = enc.Encode(protocol.Response{Status: protocol.StatusError, Message: "nieznana operacja"})
		}
	}
}

// buildCollection przygotowuje odpowiedź na żądanie kolekcji danej klasy.
func (s *Server) buildCollection(clientID int, kind string) protocol.Response {
	items := s.store.Collection(kind)
	if len(items) > 0 {
		out := sanitize(items)
		s.logger.Printf("[TCP] → wysyłam klientowi #%d kolekcję %q (%d obiektów)", clientID, kind, len(out))
		return protocol.Response{Status: protocol.StatusData, Kind: kind, Items: out}
	}

	// Żądanej klasy nie ma w mapie — zgodnie ze specyfikacją serwer celowo
	// odsyła obiekt innego typu, aby klient musiał obsłużyć błąd rzutowania.
	other, ok := s.store.FirstNotOfKind(kind)
	if !ok {
		return protocol.Response{Status: protocol.StatusError, Kind: kind, Message: "brak obiektów w mapie"}
	}
	s.logger.Printf("[TCP] → klient #%d poprosił o %q (brak w mapie) — CELOWO wysyłam obiekt typu %q (test błędu rzutowania)",
		clientID, kind, other.Kind())
	return protocol.Response{Status: protocol.StatusData, Kind: kind, Items: []domain.Entity{other}}
}

// sanitize usuwa wrażliwe dane (hashe haseł) z obiektów przed wysłaniem.
func sanitize(items []domain.Entity) []domain.Entity {
	out := make([]domain.Entity, len(items))
	for i, e := range items {
		if u, ok := e.(domain.User); ok {
			out[i] = u.Sanitized()
		} else {
			out[i] = e
		}
	}
	return out
}
