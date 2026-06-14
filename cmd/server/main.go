// Polecenie server uruchamia w jednym procesie dwa serwery działające na
// wspólnym, zsynchronizowanym magazynie obiektów:
//   - serwer TCP zgodny z protokołem projektu (handshake OK/REFUSED,
//     MAX_CLIENTS, serializacja kolekcji, celowy błąd rzutowania),
//   - serwer HTTP udostępniający interfejs graficzny (Web GUI) i REST API
//     systemu rezerwacji Pralka++.
package main

import (
	"context"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"pralka/internal/auth"
	"pralka/internal/store"
	"pralka/internal/tcpserver"
	"pralka/internal/web"
)

func main() {
	httpAddr := flag.String("http", ":8080", "adres serwera HTTP (Web GUI)")
	tcpAddr := flag.String("tcp", ":9000", "adres serwera TCP (protokół projektu)")
	snapshot := flag.String("snapshot", "pralka_state.json", "ścieżka pliku migawki stanu (puste = bez zapisu)")
	maxDelay := flag.Duration("maxdelay", 400*time.Millisecond, "górna granica losowego opóźnienia serwera TCP")
	flag.Parse()

	logger := log.New(os.Stdout, "", log.LstdFlags)

	// Wspólny magazyn: wczytaj migawkę lub utwórz dane startowe (po 4 obiekty
	// każdej klasy).
	st := store.New(auth.NewHasher())
	st.SetLogger(logger)
	if *snapshot != "" {
		if err := st.LoadOrSeed(*snapshot); err != nil {
			logger.Fatalf("inicjalizacja magazynu nie powiodła się: %v", err)
		}
		logger.Printf("[STORE] stan gotowy (%d obiektów), migawka: %s", st.Size(), *snapshot)
	} else {
		if err := st.Seed(); err != nil {
			logger.Fatalf("inicjalizacja magazynu nie powiodła się: %v", err)
		}
		logger.Printf("[STORE] stan gotowy (%d obiektów), bez zapisu na dysk", st.Size())
	}

	// Serwer TCP.
	tcpSrv := tcpserver.New(st, *maxDelay, logger)
	if err := tcpSrv.Listen(*tcpAddr); err != nil {
		logger.Fatalf("nie można uruchomić serwera TCP: %v", err)
	}
	go tcpSrv.Serve()

	// Serwer HTTP.
	httpSrv := &http.Server{Addr: *httpAddr, Handler: web.New(st, logger).Handler()}
	go func() {
		logger.Printf("[HTTP] Web GUI dostępne na http://localhost%s", *httpAddr)
		if err := httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Fatalf("serwer HTTP zakończył się błędem: %v", err)
		}
	}()

	// Oczekiwanie na sygnał zakończenia i łagodne zamknięcie.
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	<-stop
	logger.Printf("Zatrzymywanie serwerów...")

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = httpSrv.Shutdown(ctx)
	_ = tcpSrv.Close()
	st.Save()
	logger.Printf("Zapisano stan. Do widzenia.")
}
