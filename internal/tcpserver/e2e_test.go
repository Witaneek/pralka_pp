package tcpserver_test

import (
	"bytes"
	"io"
	"log"
	"strings"
	"testing"
	"time"

	"pralka/internal/protocol"
	"pralka/internal/store"
	"pralka/internal/tcpclient"
	"pralka/internal/tcpserver"
)

// fakeHasher to szybka atrapa hashera (bez bcrypta) na potrzeby testów E2E.
type fakeHasher struct{}

func (fakeHasher) Hash(p string) (string, error) { return "h:" + p, nil }
func (fakeHasher) Compare(h, p string) bool      { return h == "h:"+p }

// startTestServer uruchamia serwer TCP na losowym porcie ze wspólnym,
// zaseedowanym magazynem i zwraca jego adres.
func startTestServer(t *testing.T) string {
	t.Helper()
	st := store.New(fakeHasher{})
	if err := st.Seed(); err != nil {
		t.Fatalf("Seed: %v", err)
	}
	srv := tcpserver.New(st, time.Millisecond, log.New(io.Discard, "", 0))
	if err := srv.Listen("127.0.0.1:0"); err != nil {
		t.Fatalf("Listen: %v", err)
	}
	go srv.Serve()
	t.Cleanup(func() { srv.Close() })
	return srv.Addr()
}

// TestE2E_AcceptsUpToMaxClients sprawdza poprawną obsługę N klientów,
// gdzie N == MAX_CLIENTS.
func TestE2E_AcceptsUpToMaxClients(t *testing.T) {
	addr := startTestServer(t)

	sessions := make([]*tcpclient.Session, 0, tcpserver.MaxClients)
	for i := 0; i < tcpserver.MaxClients; i++ {
		status, sess, err := tcpclient.Connect(addr, i+1)
		if err != nil {
			t.Fatalf("klient %d: błąd połączenia: %v", i+1, err)
		}
		if status != protocol.StatusOK || sess == nil {
			t.Fatalf("klient %d: status %q (oczekiwano OK)", i+1, status)
		}
		sessions = append(sessions, sess)
	}

	// Każdy zaakceptowany klient powinien móc pobrać kolekcję.
	for i, sess := range sessions {
		resp, err := sess.Fetch("device")
		if err != nil {
			t.Fatalf("klient %d: Fetch: %v", i+1, err)
		}
		if resp.Status != protocol.StatusData || len(resp.Items) != store.SeedCount {
			t.Errorf("klient %d: otrzymał %d obiektów (status %s), oczekiwano %d",
				i+1, len(resp.Items), resp.Status, store.SeedCount)
		}
	}

	for _, sess := range sessions {
		sess.Close()
	}
}

// TestE2E_RefusesExcessClient sprawdza odrzucenie nadmiarowego klienta po
// osiągnięciu limitu MAX_CLIENTS.
func TestE2E_RefusesExcessClient(t *testing.T) {
	addr := startTestServer(t)

	// Zajmij wszystkie sloty (połączenia pozostają otwarte → sloty zajęte).
	held := make([]*tcpclient.Session, 0, tcpserver.MaxClients)
	for i := 0; i < tcpserver.MaxClients; i++ {
		status, sess, err := tcpclient.Connect(addr, i+1)
		if err != nil || status != protocol.StatusOK {
			t.Fatalf("klient %d powinien zostać przyjęty (status %q, err %v)", i+1, status, err)
		}
		held = append(held, sess)
	}

	// Klient ponad limit musi otrzymać REFUSED i nie dostać sesji.
	status, sess, err := tcpclient.Connect(addr, 999)
	if err != nil {
		t.Fatalf("nadmiarowy klient: błąd połączenia: %v", err)
	}
	if status != protocol.StatusRefused {
		t.Errorf("nadmiarowy klient: status %q, oczekiwano REFUSED", status)
	}
	if sess != nil {
		t.Errorf("nadmiarowy klient nie powinien otrzymać sesji")
	}

	// Po zwolnieniu slotu kolejny klient zostaje przyjęty.
	held[0].Close()
	// Krótka pauza na zwolnienie semafora po stronie serwera.
	waitFor(t, func() bool {
		st, s, _ := tcpclient.Connect(addr, 1000)
		if st == protocol.StatusOK {
			s.Close()
			return true
		}
		return false
	})

	for _, s := range held[1:] {
		s.Close()
	}
}

// TestE2E_HandlesCastError sprawdza, że klient prawidłowo obsługuje błąd
// rzutowania, gdy serwer celowo odsyła obiekt innego typu (żądanie klasy
// nieobecnej w mapie).
func TestE2E_HandlesCastError(t *testing.T) {
	addr := startTestServer(t)

	status, sess, err := tcpclient.Connect(addr, 1)
	if err != nil || status != protocol.StatusOK {
		t.Fatalf("połączenie: status %q, err %v", status, err)
	}
	defer sess.Close()

	resp, err := sess.Fetch("cat") // klasa nieobecna w mapie
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	if resp.Status != protocol.StatusData || len(resp.Items) == 0 {
		t.Fatalf("oczekiwano zastępczego obiektu w odpowiedzi, otrzymano %+v", resp)
	}

	// Klient spodziewa się klasy User, lecz serwer odsyła obiekt typu Device →
	// obsłużony błąd rzutowania.
	var buf bytes.Buffer
	res := tcpclient.ProcessResponse(&buf, 1, "user", resp)
	if res.Failed != 1 || res.OK != 0 {
		t.Errorf("oczekiwano 1 błędu rzutowania i 0 poprawnych, otrzymano %+v", res)
	}
	if !strings.Contains(buf.String(), "błąd rzutowania") {
		t.Errorf("brak komunikatu o błędzie rzutowania w wyjściu: %q", buf.String())
	}
}

// waitFor ponawia warunek przez krótki czas, aż zwróci true.
func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("warunek nie został spełniony w wyznaczonym czasie")
}
