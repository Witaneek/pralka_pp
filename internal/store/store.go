// Package store przechowuje wszystkie obiekty domeny w jednej mapie z kluczem
// "<kind>_<ordinal>" (np. "user_1") — zgodnie z wymaganiami projektu. Zawiera
// też reguły biznesowe systemu Pralka++ (mechanizm Conflict Check) oraz
// bezpieczny dla współbieżności dostęp (sync.RWMutex), ponieważ z magazynu
// korzystają jednocześnie serwer TCP i serwer HTTP.
package store

import (
	"errors"
	"log"
	"sort"
	"strconv"
	"sync"
	"time"

	"pralka/internal/domain"
)

// Stałe reguł biznesowych wynikające ze specyfikacji Pralka++.
const (
	// MaxReservationsPerDay to maksymalna liczba aktywnych rezerwacji jednego
	// użytkownika w ciągu jednego dnia.
	MaxReservationsPerDay = 2
	// SeedCount to liczba obiektów każdej klasy tworzonych przy starcie
	// serwera ("po cztery obiekty każdej klasy").
	SeedCount = 4
)

// Błędy zwracane przez operacje biznesowe.
var (
	ErrNotFound        = errors.New("nie znaleziono obiektu")
	ErrEmailTaken      = errors.New("adres e-mail jest już zajęty")
	ErrInvalidLogin    = errors.New("nieprawidłowy e-mail lub hasło")
	ErrDeviceUnavail   = errors.New("urządzenie jest niedostępne")
	ErrTimeConflict    = errors.New("urządzenie jest już zarezerwowane w tym czasie")
	ErrDailyLimit      = errors.New("przekroczono dzienny limit rezerwacji (maks. 2)")
	ErrInvalidRange    = errors.New("nieprawidłowy zakres czasu rezerwacji")
	ErrForbidden       = errors.New("brak uprawnień do tej operacji")
	ErrBadDevice       = errors.New("nieprawidłowy typ lub status urządzenia")
	ErrProgramMismatch = errors.New("wybrany program nie pasuje do typu urządzenia")
	ErrBadRole         = errors.New("nieprawidłowa rola użytkownika")
	ErrLastAdmin       = errors.New("nie można odebrać uprawnień ostatniemu administratorowi")
)

// Hasher abstrahuje hashowanie haseł, dzięki czemu magazyn można testować
// jednostkowo bez wolnego bcrypta (testy podstawiają atrapę).
type Hasher interface {
	Hash(password string) (string, error)
	Compare(hash, password string) bool
}

// Store to współdzielony, bezpieczny wątkowo magazyn obiektów domeny.
type Store struct {
	mu           sync.RWMutex
	objects      map[string]domain.Entity // klucz: "<kind>_<ordinal>"
	counters     map[string]int           // najwyższy numer porządkowy per klasa
	hasher       Hasher
	snapshotPath string // pusta wartość = brak zapisu na dysk
	logger       *log.Logger
}

// New tworzy pusty magazyn korzystający z podanego hashera.
func New(hasher Hasher) *Store {
	return &Store{
		objects:  make(map[string]domain.Entity),
		counters: make(map[string]int),
		hasher:   hasher,
	}
}

// SetSnapshotPath włącza zapisywanie migawki stanu do pliku JSON po każdej
// modyfikacji.
func (s *Store) SetSnapshotPath(path string) { s.snapshotPath = path }

// SetLogger ustawia logger używany m.in. do raportowania błędów zapisu migawki.
func (s *Store) SetLogger(l *log.Logger) { s.logger = l }

func (s *Store) logf(format string, args ...any) {
	if s.logger != nil {
		s.logger.Printf(format, args...)
	}
}

// key buduje klucz mapy z nazwy klasy i numeru porządkowego.
func key(kind string, ordinal int) string {
	return kind + "_" + strconv.Itoa(ordinal)
}

// putLocked wstawia obiekt do mapy i aktualizuje licznik klasy. Wymaga
// trzymania blokady zapisu.
func (s *Store) putLocked(e domain.Entity) {
	s.objects[key(e.Kind(), e.Ordinal())] = e
	if e.Ordinal() > s.counters[e.Kind()] {
		s.counters[e.Kind()] = e.Ordinal()
	}
}

// nextOrdinalLocked zwraca kolejny wolny numer porządkowy dla klasy. Wymaga
// trzymania blokady zapisu.
func (s *Store) nextOrdinalLocked(kind string) int {
	s.counters[kind]++
	return s.counters[kind]
}

// Seed tworzy po cztery obiekty każdej klasy z różnymi danymi i umieszcza je
// w mapie (inicjalizacja serwera wymagana przez specyfikację).
func (s *Store) Seed() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.objects = make(map[string]domain.Entity)
	s.counters = make(map[string]int)

	// --- 4 x User (1 administrator + 3 studentów) ---
	type seedUser struct {
		name, email, password string
		role                  domain.Role
	}
	users := []seedUser{
		{"Administrator", "admin@pralka.local", "admin123", domain.RoleAdmin},
		{"Jan Kowalski", "jan@student.pl", "haslo123", domain.RoleStudent},
		{"Anna Nowak", "anna@student.pl", "haslo123", domain.RoleStudent},
		{"Piotr Wiśniewski", "piotr@student.pl", "haslo123", domain.RoleStudent},
	}
	for _, u := range users {
		hash, err := s.hasher.Hash(u.password)
		if err != nil {
			return err
		}
		id := s.nextOrdinalLocked("user")
		s.putLocked(domain.NewUser(id, u.name, u.email, hash, u.role))
	}

	// --- 4 x Device (pralki i suszarki, różne statusy) ---
	devices := []struct {
		dtype, status string
	}{
		{domain.DeviceWasher, domain.StatusAvailable},
		{domain.DeviceWasher, domain.StatusAvailable},
		{domain.DeviceDryer, domain.StatusAvailable},
		{domain.DeviceDryer, domain.StatusUnavailable}, // np. w serwisie
	}
	for _, d := range devices {
		id := s.nextOrdinalLocked("device")
		s.putLocked(domain.NewDevice(id, d.dtype, d.status))
	}

	// --- 4 x Program ---
	programs := []struct {
		name, ptype string
		duration    int
		deviceType  string
	}{
		{"Szybki", "standard", 30, domain.DeviceWasher},
		{"Bawełna", "standard", 90, domain.DeviceWasher},
		{"Delikatny", "eco", 60, domain.DeviceWasher},
		{"Suszenie", "dry", 45, domain.DeviceDryer},
	}
	for _, p := range programs {
		id := s.nextOrdinalLocked("program")
		s.putLocked(domain.NewProgram(id, p.name, p.ptype, p.duration, p.deviceType))
	}

	// --- 4 x Reservation (przykładowe, nienakładające się) ---
	day := startOfToday()
	reservations := []struct {
		userID, deviceID, programID int
		fromH, fromM, toH, toM      int
	}{
		{2, 1, 2, 10, 0, 11, 30}, // Jan, pralka 1
		{3, 2, 1, 12, 0, 12, 30}, // Anna, pralka 2
		{4, 3, 4, 9, 0, 9, 45},   // Piotr, suszarka 3
		{2, 2, 3, 14, 0, 15, 0},  // Jan, pralka 2 (druga rezerwacja Jana dziś)
	}
	for _, r := range reservations {
		id := s.nextOrdinalLocked("reservation")
		from := day.Add(time.Duration(r.fromH)*time.Hour + time.Duration(r.fromM)*time.Minute)
		to := day.Add(time.Duration(r.toH)*time.Hour + time.Duration(r.toM)*time.Minute)
		s.putLocked(domain.NewReservation(id, r.userID, r.deviceID, r.programID, from, to))
	}

	s.persistLocked()
	return nil
}

func startOfToday() time.Time {
	now := time.Now()
	return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)
}

// Size zwraca liczbę obiektów w mapie (przydatne w testach).
func (s *Store) Size() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.objects)
}

// Get zwraca obiekt spod klucza "<kind>_<ordinal>".
func (s *Store) Get(kind string, ordinal int) (domain.Entity, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	e, ok := s.objects[key(kind, ordinal)]
	return e, ok
}

// Collection zwraca posortowaną (po numerze porządkowym) kolekcję wszystkich
// obiektów danej klasy. Dla nieznanej klasy zwraca pustą kolekcję.
func (s *Store) Collection(kind string) []domain.Entity {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var out []domain.Entity
	for _, e := range s.objects {
		if e.Kind() == kind {
			out = append(out, e)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Ordinal() < out[j].Ordinal() })
	return out
}

// FirstNotOfKind zwraca pierwszy (deterministycznie, wg posortowanego klucza)
// obiekt o klasie innej niż podana. Wykorzystywane do celowego wywołania błędu
// rzutowania: gdy klient prosi o klasę, której nie ma w mapie, serwer odsyła
// obiekt innego typu.
func (s *Store) FirstNotOfKind(kind string) (domain.Entity, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	keys := make([]string, 0, len(s.objects))
	for k, e := range s.objects {
		if e.Kind() != kind {
			keys = append(keys, k)
		}
	}
	if len(keys) == 0 {
		return nil, false
	}
	sort.Strings(keys)
	return s.objects[keys[0]], true
}

// ---------------------------------------------------------------------------
// Operacje biznesowe — użytkownicy
// ---------------------------------------------------------------------------

// Register zakłada nowe konto studenta. Zwraca błąd, jeśli e-mail jest zajęty.
func (s *Store) Register(name, email, password string) (domain.User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	for _, e := range s.objects {
		if u, ok := e.(domain.User); ok && u.Email == email {
			return domain.User{}, ErrEmailTaken
		}
	}
	hash, err := s.hasher.Hash(password)
	if err != nil {
		return domain.User{}, err
	}
	id := s.nextOrdinalLocked("user")
	u := domain.NewUser(id, name, email, hash, domain.RoleStudent)
	s.putLocked(u)
	s.persistLocked()
	return u.Sanitized(), nil
}

// Authenticate weryfikuje dane logowania i zwraca użytkownika bez hasha hasła.
func (s *Store) Authenticate(email, password string) (domain.User, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, e := range s.objects {
		if u, ok := e.(domain.User); ok && u.Email == email {
			if s.hasher.Compare(u.PasswordHash, password) {
				return u.Sanitized(), nil
			}
			return domain.User{}, ErrInvalidLogin
		}
	}
	return domain.User{}, ErrInvalidLogin
}

// GetUser zwraca użytkownika (bez hasha) po identyfikatorze.
func (s *Store) GetUser(id int) (domain.User, bool) {
	e, ok := s.Get("user", id)
	if !ok {
		return domain.User{}, false
	}
	return e.(domain.User).Sanitized(), true
}

// Users zwraca posortowaną listę wszystkich użytkowników (bez hashy haseł).
func (s *Store) Users() []domain.User {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var out []domain.User
	for _, e := range s.objects {
		if u, ok := e.(domain.User); ok {
			out = append(out, u.Sanitized())
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].UserID < out[j].UserID })
	return out
}

// SetUserRole zmienia rolę użytkownika (operacja administratora — m.in.
// mianowanie kolejnych administratorów). Nie pozwala odebrać uprawnień
// ostatniemu administratorowi, aby nie zablokować dostępu do panelu.
func (s *Store) SetUserRole(targetID int, role domain.Role, requester domain.User) (domain.User, error) {
	if role != domain.RoleStudent && role != domain.RoleAdmin {
		return domain.User{}, ErrBadRole
	}
	if !requester.IsAdmin() {
		return domain.User{}, ErrForbidden
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	e, ok := s.objects[key("user", targetID)]
	if !ok {
		return domain.User{}, ErrNotFound
	}
	u := e.(domain.User)
	if u.IsAdmin() && role == domain.RoleStudent && s.countAdminsLocked() <= 1 {
		return domain.User{}, ErrLastAdmin
	}
	u.Role = role
	s.putLocked(u)
	s.persistLocked()
	return u.Sanitized(), nil
}

// countAdminsLocked zlicza administratorów. Wymaga trzymania blokady.
func (s *Store) countAdminsLocked() int {
	n := 0
	for _, e := range s.objects {
		if u, ok := e.(domain.User); ok && u.IsAdmin() {
			n++
		}
	}
	return n
}

// ---------------------------------------------------------------------------
// Operacje biznesowe — urządzenia i programy
// ---------------------------------------------------------------------------

// Devices zwraca posortowaną listę urządzeń.
func (s *Store) Devices() []domain.Device {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var out []domain.Device
	for _, e := range s.objects {
		if d, ok := e.(domain.Device); ok {
			out = append(out, d)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].DeviceID < out[j].DeviceID })
	return out
}

// Programs zwraca posortowaną listę programów.
func (s *Store) Programs() []domain.Program {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var out []domain.Program
	for _, e := range s.objects {
		if p, ok := e.(domain.Program); ok {
			out = append(out, p)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ProgramID < out[j].ProgramID })
	return out
}

// AddDevice dodaje nowe urządzenie (operacja administratora).
func (s *Store) AddDevice(deviceType, status string) (domain.Device, error) {
	if (deviceType != domain.DeviceWasher && deviceType != domain.DeviceDryer) ||
		(status != domain.StatusAvailable && status != domain.StatusUnavailable) {
		return domain.Device{}, ErrBadDevice
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	id := s.nextOrdinalLocked("device")
	d := domain.NewDevice(id, deviceType, status)
	s.putLocked(d)
	s.persistLocked()
	return d, nil
}

// UpdateDeviceStatus zmienia status urządzenia (operacja administratora).
func (s *Store) UpdateDeviceStatus(id int, status string) (domain.Device, error) {
	if status != domain.StatusAvailable && status != domain.StatusUnavailable {
		return domain.Device{}, ErrBadDevice
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.objects[key("device", id)]
	if !ok {
		return domain.Device{}, ErrNotFound
	}
	d := e.(domain.Device)
	d.Status = status
	s.putLocked(d)
	s.persistLocked()
	return d, nil
}

// ---------------------------------------------------------------------------
// Operacje biznesowe — rezerwacje (mechanizm Conflict Check)
// ---------------------------------------------------------------------------

// CreateReservation tworzy rezerwację po przejściu kontroli konfliktów
// (Conflict Check): poprawność danych, dostępność urządzenia, brak nakładania
// się w czasie oraz dzienny limit rezerwacji użytkownika.
func (s *Store) CreateReservation(userID, deviceID, programID int, from, to time.Time) (domain.Reservation, error) {
	if !to.After(from) {
		return domain.Reservation{}, ErrInvalidRange
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, ok := s.objects[key("user", userID)]; !ok {
		return domain.Reservation{}, ErrNotFound
	}
	de, ok := s.objects[key("device", deviceID)]
	if !ok {
		return domain.Reservation{}, ErrNotFound
	}
	device := de.(domain.Device)
	if !device.IsAvailable() {
		return domain.Reservation{}, ErrDeviceUnavail
	}
	if programID != 0 {
		pe, ok := s.objects[key("program", programID)]
		if !ok {
			return domain.Reservation{}, ErrNotFound
		}
		// Program musi pasować do typu urządzenia (np. suszenie tylko na
		// suszarce). Walidacja po stronie serwera — niezależnie od UI.
		if !pe.(domain.Program).AppliesTo(device.Type) {
			return domain.Reservation{}, ErrProgramMismatch
		}
	}

	candidate := domain.NewReservation(0, userID, deviceID, programID, from, to)
	if err := s.checkConflictsLocked(candidate); err != nil {
		return domain.Reservation{}, err
	}

	candidate.ReservationID = s.nextOrdinalLocked("reservation")
	s.putLocked(candidate)
	s.persistLocked()
	return candidate, nil
}

// checkConflictsLocked realizuje regułę Conflict Check. Wymaga trzymania
// blokady. Zwraca nil, gdy rezerwacja jest dozwolona.
func (s *Store) checkConflictsLocked(candidate domain.Reservation) error {
	daily := 0
	for _, e := range s.objects {
		res, ok := e.(domain.Reservation)
		if !ok || !res.IsActive() {
			continue
		}
		if res.UserID == candidate.UserID && res.SameDay(candidate.DateFrom) {
			daily++
		}
		if res.Overlaps(candidate) {
			return ErrTimeConflict
		}
	}
	if daily >= MaxReservationsPerDay {
		return ErrDailyLimit
	}
	return nil
}

// CancelReservation anuluje rezerwację. Operację może wykonać właściciel
// rezerwacji lub administrator.
func (s *Store) CancelReservation(reservationID int, requester domain.User) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.objects[key("reservation", reservationID)]
	if !ok {
		return ErrNotFound
	}
	res := e.(domain.Reservation)
	if requester.UserID != res.UserID && !requester.IsAdmin() {
		return ErrForbidden
	}
	res.Status = domain.ReservationCancelled
	s.putLocked(res)
	s.persistLocked()
	return nil
}

// ReservationsByUser zwraca rezerwacje danego użytkownika, posortowane wg czasu
// rozpoczęcia.
func (s *Store) ReservationsByUser(userID int) []domain.Reservation {
	return s.filterReservations(func(r domain.Reservation) bool { return r.UserID == userID })
}

// ActiveReservations zwraca wszystkie aktywne rezerwacje (podgląd dostępności).
func (s *Store) ActiveReservations() []domain.Reservation {
	return s.filterReservations(func(r domain.Reservation) bool { return r.IsActive() })
}

// DeviceBusyMap zwraca mapę deviceID → czas zakończenia aktywnej rezerwacji
// obejmującej moment 'at'. Urządzenia nieobecne w mapie są w danej chwili wolne.
// Służy do wyznaczania statusu "zajęte" urządzenia w czasie rzeczywistym.
func (s *Store) DeviceBusyMap(at time.Time) map[int]time.Time {
	s.mu.RLock()
	defer s.mu.RUnlock()
	busy := make(map[int]time.Time)
	for _, e := range s.objects {
		r, ok := e.(domain.Reservation)
		if !ok || !r.IsActive() || !r.Covers(at) {
			continue
		}
		if cur, exists := busy[r.DeviceID]; !exists || r.DateTo.After(cur) {
			busy[r.DeviceID] = r.DateTo
		}
	}
	return busy
}

// AllReservations zwraca wszystkie rezerwacje (podgląd administratora).
func (s *Store) AllReservations() []domain.Reservation {
	return s.filterReservations(func(domain.Reservation) bool { return true })
}

func (s *Store) filterReservations(keep func(domain.Reservation) bool) []domain.Reservation {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var out []domain.Reservation
	for _, e := range s.objects {
		if r, ok := e.(domain.Reservation); ok && keep(r) {
			out = append(out, r)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].DateFrom.Before(out[j].DateFrom) })
	return out
}
