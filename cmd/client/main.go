// Polecenie client to demonstrator klienckiej strony protokołu projektu.
// Łączy się z serwerem TCP, przesyła swoje ID i odbiera status (OK/REFUSED),
// a po akceptacji kilkukrotnie prosi o kolekcje obiektów różnych klas,
// przetwarzając je strumieniowo i obsługując celowo wywołany błąd rzutowania.
// Flaga -clients pozwala uruchomić wielu klientów naraz, aby zaobserwować
// działanie limitu MAX_CLIENTS.
package main

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"sync"

	"pralka/internal/protocol"
	"pralka/internal/tcpclient"
)

// request opisuje pojedyncze zapytanie scenariusza: jaką klasę pobrać i jakiego
// typu obiektów klient się spodziewa przy przetwarzaniu.
type request struct {
	kind   string
	expect string
}

// scenario to lista zapytań wykonywanych przez każdego klienta. Ostatnie
// zapytanie dotyczy klasy "cat", której nie ma w mapie serwera — serwer odsyła
// wtedy obiekt innego typu, co wywołuje obsłużony błąd rzutowania.
var scenario = []request{
	{kind: "device", expect: "device"},
	{kind: "program", expect: "program"},
	{kind: "user", expect: "user"},
	{kind: "reservation", expect: "reservation"},
	{kind: "cat", expect: "user"}, // pułapka: celowy błąd rzutowania
}

func main() {
	addr := flag.String("addr", "localhost:9000", "adres serwera TCP")
	id := flag.Int("id", 1, "ID pierwszego klienta")
	clients := flag.Int("clients", 1, "liczba klientów uruchamianych równolegle")
	flag.Parse()

	out := bufio.NewWriter(os.Stdout)
	defer out.Flush()
	var mu sync.Mutex // serializuje wypisywanie z wielu klientów

	var wg sync.WaitGroup
	for i := 0; i < *clients; i++ {
		wg.Add(1)
		go func(clientID int) {
			defer wg.Done()
			runClient(*addr, clientID, out, &mu)
		}(*id + i)
	}
	wg.Wait()
}

func runClient(addr string, clientID int, out *bufio.Writer, mu *sync.Mutex) {
	status, sess, err := tcpclient.Connect(addr, clientID)
	if err != nil {
		mu.Lock()
		fmt.Fprintf(out, "[klient #%d] błąd połączenia: %v\n", clientID, err)
		out.Flush()
		mu.Unlock()
		return
	}

	if status == protocol.StatusRefused {
		mu.Lock()
		fmt.Fprintf(out, "[klient #%d] ODMOWA obsługi (REFUSED) — serwer pełny, kończę.\n", clientID)
		out.Flush()
		mu.Unlock()
		return
	}

	mu.Lock()
	fmt.Fprintf(out, "[klient #%d] połączono (OK)\n", clientID)
	out.Flush()
	mu.Unlock()

	defer sess.Close()

	for _, req := range scenario {
		resp, err := sess.Fetch(req.kind)
		if err != nil {
			mu.Lock()
			fmt.Fprintf(out, "[klient #%d] błąd pobierania %q: %v\n", clientID, req.kind, err)
			out.Flush()
			mu.Unlock()
			return
		}

		mu.Lock()
		fmt.Fprintf(out, "[klient #%d] --- odpowiedź na żądanie klasy %q (status=%s) ---\n",
			clientID, req.kind, resp.Status)
		res := tcpclient.ProcessResponse(out, clientID, req.expect, resp)
		fmt.Fprintf(out, "[klient #%d] przetworzono: %d poprawnych, %d błędów rzutowania\n",
			clientID, res.OK, res.Failed)
		out.Flush()
		mu.Unlock()
	}
}
