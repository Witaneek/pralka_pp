# Pralka++ - system zarządzania kolejką do pralek

Aplikacja klient–serwer do rezerwacji pralek i suszarek w akademiku, napisana w **Go**.
Projekt udostępnia dwa interfejsy, serwer TCP oraz Web GUI, działające na wspólnym, zsynchronizowanym magazynie danych:

1. **Serwer TCP** realizujący protokół wymagany w zadaniu projektowym (handshake
   `OK`/`REFUSED`, limit `MAX_CLIENTS`, wielowątkowa obsługa klientów, serializacja
   kolekcji obiektów oraz kontrolowany scenariusz błędu rzutowania po stronie klienta).
2. **Serwer HTTP z interfejsem graficznym (Web GUI)** udostępniający funkcje systemu
   Pralka++: rejestrację/logowanie, podgląd dostępności urządzeń, tworzenie i
   anulowanie rezerwacji oraz panel administratora (zarządzanie urządzeniami i
   nadawanie ról, w tym mianowanie kolejnych administratorów).

Domena (klasy `User`, `Device`, `Program`, `Reservation`) pochodzi ze specyfikacji
*Pralka++*, a architektura klient–serwer oraz protokół — z wytycznych przedmiotu
*Programowanie zaawansowane*.

---

## Skład zespołu

- Agnieszka Witan
- Ida Postnikoff

---

## Wymagania

- **Go 1.25 lub nowszy** (projekt korzysta m.in. z iteratorów `range-over-func` oraz
  routingu `net/http` z wzorcami metod i ścieżek).
- Dostęp do internetu przy pierwszej kompilacji (pobranie zależności
  `golang.org/x/crypto` używanej do hashowania haseł bcrypt).
- **Alternatywnie: Docker** — patrz sekcja [Uruchomienie w Dockerze](#uruchomienie-w-dockerze).
  Wtedy lokalna instalacja Go nie jest potrzebna.

Sprawdzenie wersji:

```bash
go version
```

---

## Szybki start

```bash
# 1. Uruchom serwer (TCP :9000 + Web GUI :8080)
go run ./cmd/server

# 2. Otwórz interfejs graficzny w przeglądarce
#    http://localhost:8080

# 3. W osobnym terminalu uruchom klientów TCP
go run ./cmd/client -clients 5
```

### Konta demonstracyjne

| Rola | E-mail | Hasło |
|------|--------|-------|
| Administrator | `admin@pralka.local` | `admin123` |
| Student | `jan@student.pl` | `haslo123` |
| Student | `anna@student.pl` | `haslo123` |
| Student | `piotr@student.pl` | `haslo123` |

Nowe konto studenta można też założyć z poziomu interfejsu (zakładka *Rejestracja*).

---

## Kompilacja

```bash
# Kompilacja obu programów do katalogu bin/
go build -o bin/server ./cmd/server
go build -o bin/client ./cmd/client
# (na Windows powstaną pliki bin/server.exe oraz bin/client.exe)
```

## Uruchomienie serwera

```bash
go run ./cmd/server [flagi]
```

| Flaga | Domyślnie | Opis |
|-------|-----------|------|
| `-http` | `:8080` | adres serwera HTTP (Web GUI) |
| `-tcp` | `:9000` | adres serwera TCP (protokół projektu) |
| `-snapshot` | `pralka_state.json` | plik migawki stanu; `""` wyłącza zapis na dysk |
| `-maxdelay` | `400ms` | górna granica losowego opóźnienia (symulacja obciążenia) |

Przy starcie serwer wczytuje stan z pliku migawki, a jeśli plik nie istnieje — tworzy
**po cztery obiekty każdej klasy** i zapisuje pierwszą migawkę. Stan (w tym nowe
rezerwacje) jest zapisywany po każdej zmianie, więc przeżywa restart.

## Podłączanie klientów TCP

```bash
go run ./cmd/client [flagi]
```

| Flaga | Domyślnie | Opis |
|-------|-----------|------|
| `-addr` | `localhost:9000` | adres serwera TCP |
| `-id` | `1` | ID pierwszego klienta |
| `-clients` | `1` | liczba klientów uruchamianych równolegle |

Każdy klient: łączy się, wysyła ID, odbiera status (`OK`/`REFUSED`), a po akceptacji
kilkukrotnie prosi o kolekcje obiektów różnych klas (`device`, `program`, `user`,
`reservation`) i przetwarza je strumieniowo. Ostatnie żądanie dotyczy klasy `cat`,
której nie ma w mapie — serwer celowo odsyła obiekt innego typu, co wywołuje
**obsłużony błąd rzutowania**.

> Uruchomienie z `-clients 5` przy `MAX_CLIENTS=3` pokazuje limit połączeń: trzech
> klientów dostaje `OK`, a dwóch `REFUSED`.

---

## Uruchomienie w Dockerze

Aplikację można skompilować i uruchomić **bez instalowania Go** — wystarczy Docker.
Obraz budowany jest wieloetapowo (kompilacja w obrazie `golang`, obraz wynikowy to
lekki Alpine ze statyczną binarką; interfejs graficzny jest w niej wkompilowany).

### Wariant A: Docker Compose (zalecany)

```bash
# Budowa obrazu i uruchomienie serwera (Web GUI + TCP)
docker compose up --build

# Web GUI:      http://localhost:8080
# protokół TCP: localhost:9000
```

Uruchomienie klientów TCP (osobny terminal). Usługa `client` ma profil `tools`, więc
nie startuje automatycznie razem z serwerem:

```bash
docker compose run --rm client                                 # 5 klientów (domyślnie)
docker compose run --rm client client -addr server:9000 -clients 2   # własne parametry
```

Zatrzymanie:

```bash
docker compose down       # zatrzymuje kontenery (migawka zostaje w wolumenie)
docker compose down -v    # dodatkowo usuwa wolumen z zapisanym stanem
```

### Wariant B: czysty Docker

```bash
# Budowa obrazu
docker build -t pralka:latest .

# Uruchomienie serwera (z trwałą migawką w wolumenie)
docker run --rm -p 8080:8080 -p 9000:9000 -v pralka-data:/data pralka:latest

# Klient TCP w tym samym obrazie (Docker Desktop — Windows/macOS):
docker run --rm pralka:latest client -addr host.docker.internal:9000 -clients 5
# Na Linuksie:
docker run --rm --network host pralka:latest client -addr localhost:9000 -clients 5
```

> **Trwałość:** stan zapisywany jest do `/data/pralka_state.json` w kontenerze;
> wolumen `pralka-data` zachowuje go między uruchomieniami.

---

## Uruchamianie testów

```bash
# Wszystkie testy
go test ./...

# Szczegółowo, z nazwami przypadków
go test -v ./...

# Wybrany pakiet (np. testy E2E serwera TCP)
go test -v ./internal/tcpserver/
```

### Rodzaje testów

| Typ | Lokalizacja | Co weryfikują |
|-----|-------------|---------------|
| **Jednostkowe** | `internal/domain/domain_test.go` | metody `Equals`, `String`, wykrywanie nakładania się rezerwacji (`Overlaps`, `SameDay`), polimorfizm (`Kind`/`Ordinal`) |
| **Jednostkowe** | `internal/store/store_test.go` | inicjalizacja mapy (po 4 obiekty, klucze `klasa_numer`), reguły biznesowe (Conflict Check: kolizje, limit 2/dzień, dostępność), rejestracja/logowanie, migawka JSON — bez warstwy sieciowej |
| **Integracyjne** | `internal/protocol/protocol_test.go` | serializacja/deserializacja heterogenicznej kolekcji przez `gob` oraz lokalna wymiana komunikatów przez `net.Pipe` (mock gniazd) |
| **Akceptacyjne / E2E** | `internal/tcpserver/e2e_test.go` | obsługa N ≤ MAX_CLIENTS klientów, odrzucenie nadmiarowego klienta (`REFUSED`), prawidłowa obsługa błędu rzutowania po stronie klienta |

---

## Architektura

```
                    ┌─────────────────────────────────────────────┐
                    │                  proces serwera              │
   przeglądarka ───▶│  Serwer HTTP  ─┐                             │
   (Web GUI)        │  (internal/web) │                            │
                    │                 ├─▶  Store (mapa + reguły)    │
   klient TCP   ───▶│  Serwer TCP   ─┘   internal/store            │
   (cmd/client)     │  (internal/tcpserver)   (sync.RWMutex)       │
                    └─────────────────────────────────────────────┘
                                          │
                                  migawka JSON (dysk)
```

Oba serwery operują na **jednym** obiekcie `Store`, dlatego dostęp do mapy jest
chroniony `sync.RWMutex`. Rezerwacja utworzona w Web GUI jest natychmiast widoczna dla
klientów TCP i odwrotnie.

### Struktura projektu

```
pralka++/
├── cmd/
│   ├── server/        # punkt wejścia: uruchamia serwer TCP + HTTP
│   └── client/        # demonstrator klienta protokołu TCP
├── internal/
│   ├── domain/        # modele: User, Device, Program, Reservation (+ interfejs Entity)
│   ├── store/         # mapa "klasa_numer", reguły biznesowe, migawka JSON
│   ├── auth/          # hashowanie haseł (bcrypt), tokeny sesji
│   ├── protocol/      # komunikaty TCP + rejestracja typów gob
│   ├── tcpserver/     # serwer gniazd: MAX_CLIENTS, OK/REFUSED, opóźnienia
│   ├── tcpclient/     # logika klienta: handshake, strumienie, błąd rzutowania
│   └── web/           # REST API + osadzony interfejs graficzny (static/)
├── Dockerfile         # wieloetapowy build + lekki obraz wynikowy (Alpine)
├── docker-compose.yml # uruchomienie serwera (+ klient w profilu "tools")
├── .dockerignore
├── go.mod
└── README.md
```

### Modele danych (4 klasy)

Każda klasa ma co najmniej dwa pola oraz metody: konstruktor (`NewX`), `String()`
(odpowiednik `toString`) i `Equals()`. Wszystkie implementują interfejs `Entity`
(`Kind`, `Ordinal`, `String`), co umożliwia polimorficzne przechowywanie i przesyłanie.

- **User** — `UserID, Name, Email, PasswordHash, Role` (student/administrator)
- **Device** — `DeviceID, Type` (washer/dryer), `Status` (available/unavailable)
- **Program** — `ProgramID, Name, Type, DurationMinutes`
- **Reservation** — `ReservationID, UserID, DeviceID, ProgramID, DateFrom, DateTo, Status`

### Protokół TCP

1. Klient łączy się i wysyła `HELLO` ze swoim `ID`.
2. Serwer próbuje zająć slot (nieblokująco). Odpowiada `OK` albo `REFUSED`
   (przekroczono `MAX_CLIENTS`); fakt przyjęcia/odrzucenia loguje na konsoli.
3. Po `REFUSED` klient kończy działanie.
4. Po `OK` klient wysyła `GET` z nazwą klasy; serwer zwraca zserializowaną kolekcję
   (`gob`) i loguje, co i komu wysłał. Brak danej klasy w mapie → serwer celowo odsyła
   obiekt innego typu (test błędu rzutowania).
5. Klient kończy sesję komunikatem `BYE`.

### Reguły biznesowe (Conflict Check)

- Maksymalnie **2 aktywne rezerwacje dziennie** na użytkownika.
- **Brak nakładania się** rezerwacji na tym samym urządzeniu (przedziały półotwarte —
  rezerwacje stykające się nie kolidują).
- Rezerwacja możliwa tylko na urządzeniu o statusie *dostępne*.
- **Program musi pasować do typu urządzenia** (suszarka → tylko suszenie, pralka →
  programy prania). Reguła wymuszana po stronie serwera i odzwierciedlona w UI;
  dodanie kolejnego programu sprowadza się do podania jego `DeviceType`.
- **Status „zajęte" liczony w czasie rzeczywistym**: jeśli aktywna rezerwacja
  obejmuje bieżącą godzinę, urządzenie pokazywane jest jako *Zajęte* (do godziny
  zwolnienia). Interfejs odświeża dostępność automatycznie co 30 s, więc status
  zmienia się sam wraz z rozpoczęciem/zakończeniem rezerwacji. Status serwisowy
  (*Niedostępne*) ustawiany przez administratora ma pierwszeństwo.
- **Harmonogram** pokazuje wyłącznie rezerwacje trwające i zaplanowane; zakończone
  trafiają do zwijanej sekcji *Historia rezerwacji* (domyślnie zwiniętej).

### Bezpieczeństwo

- Hasła przechowywane jako hash **bcrypt** (nigdy nie są wysyłane do klientów — także
  w protokole TCP obiekty `User` są pozbawiane hasha).
- Uwierzytelnianie sesją (ciasteczko `HttpOnly`).
- Rozdział ról: panel administratora chroniony (HTTP 403 dla studenta).
- Administrator może nadawać i odbierać uprawnienia (mianować kolejnych
  administratorów); ostatni administrator jest chroniony przed degradacją.

---

## Pokrycie kryteriów oceny

| Kryterium (20%) | Gdzie zrealizowane |
|-----------------|--------------------|
| Komunikacja sieciowa | `internal/tcpserver`, `internal/tcpclient`, `internal/protocol` — nawiązywanie/zamykanie połączeń, `OK`/`REFUSED`, przesyłanie obiektów przez gniazda |
| Wielowątkowość i synchronizacja | goroutine na klienta, semafor `MAX_CLIENTS` (nieblokująca odmowa), losowe opóźnienia; współdzielony `Store` chroniony `sync.RWMutex` |
| Serializacja i strumienie danych | `gob` w `internal/protocol`; strumieniowe przetwarzanie kolekcji iteratorami w `internal/tcpclient` |
| Obsługa błędów i polimorfizm | interfejs `Entity`; celowy błąd rzutowania (generyczna asercja typu z `recover`) w `internal/tcpclient` |
| Testy | jednostkowe, integracyjne i E2E (`go test ./...`) |

---

## Deklaracja użycia sztucznej inteligencji

Użycie sztucznej inteligencji Claude Opus 4.8. 
- wsparcie przy tworzeniu dokumentacji (README.md)
- pomoc przy implementacji frontendowej Web GUI
- analiza i weryfikacja poprawności kodu
- wsparcie w pracach nudnych i żmudnych - pisanie i uruchamianie testów :)

## Wsparcie zewnętrzne 
- Partner Agnieszki Witan: 
  - budowanie i uruchamianie za pomocą Dockera
  - konsultacje merytoryczne
  - weryfikacja kodu i rozwiązania 
