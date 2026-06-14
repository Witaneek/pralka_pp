package store

import (
	"errors"
	"path/filepath"
	"testing"
	"time"

	"pralka/internal/domain"
)

// fakeHasher to szybka atrapa hashera używana w testach (bez kosztownego
// bcrypta).
type fakeHasher struct{}

func (fakeHasher) Hash(p string) (string, error) { return "h:" + p, nil }
func (fakeHasher) Compare(h, p string) bool      { return h == "h:"+p }

func newSeededStore(t *testing.T) *Store {
	t.Helper()
	s := New(fakeHasher{})
	if err := s.Seed(); err != nil {
		t.Fatalf("Seed: %v", err)
	}
	return s
}

func TestSeedCreatesFourOfEachClass(t *testing.T) {
	s := newSeededStore(t)

	for _, kind := range []string{"user", "device", "program", "reservation"} {
		if got := len(s.Collection(kind)); got != SeedCount {
			t.Errorf("klasa %q: %d obiektów, oczekiwano %d", kind, got, SeedCount)
		}
	}
	if s.Size() != 4*SeedCount {
		t.Errorf("Size = %d, oczekiwano %d", s.Size(), 4*SeedCount)
	}

	// Klucze "<kind>_<ordinal>" muszą istnieć (np. user_1).
	if _, ok := s.Get("user", 1); !ok {
		t.Errorf("brak obiektu pod kluczem user_1")
	}
	if _, ok := s.Get("device", 4); !ok {
		t.Errorf("brak obiektu pod kluczem device_4")
	}
}

func TestCollectionIsSortedByOrdinal(t *testing.T) {
	s := newSeededStore(t)
	col := s.Collection("device")
	for i := 1; i < len(col); i++ {
		if col[i-1].Ordinal() > col[i].Ordinal() {
			t.Fatalf("kolekcja nie jest posortowana rosnąco po numerze porządkowym")
		}
	}
}

func TestCollectionUnknownKindIsEmpty(t *testing.T) {
	s := newSeededStore(t)
	if got := s.Collection("cat"); len(got) != 0 {
		t.Errorf("nieznana klasa powinna zwrócić pustą kolekcję, otrzymano %d", len(got))
	}
}

func TestFirstNotOfKindIsDeterministic(t *testing.T) {
	s := newSeededStore(t)
	// Dla nieistniejącej klasy "cat" zwracany jest pierwszy obiekt wg
	// posortowanego klucza, czyli device_1.
	e, ok := s.FirstNotOfKind("cat")
	if !ok {
		t.Fatal("oczekiwano obiektu zastępczego")
	}
	if e.Kind() != "device" || e.Ordinal() != 1 {
		t.Errorf("FirstNotOfKind = %s_%d, oczekiwano device_1", e.Kind(), e.Ordinal())
	}
}

func TestRegisterAndAuthenticate(t *testing.T) {
	s := newSeededStore(t)

	u, err := s.Register("Nowy Student", "nowy@student.pl", "tajne123")
	if err != nil {
		t.Fatalf("Register: %v", err)
	}
	if u.UserID != SeedCount+1 {
		t.Errorf("nowy użytkownik powinien dostać kolejny numer (%d), otrzymał %d", SeedCount+1, u.UserID)
	}
	if u.PasswordHash != "" {
		t.Errorf("zwrócony użytkownik nie powinien zawierać hasha hasła")
	}

	// Duplikat e-maila.
	if _, err := s.Register("Inny", "nowy@student.pl", "tajne123"); !errors.Is(err, ErrEmailTaken) {
		t.Errorf("oczekiwano ErrEmailTaken, otrzymano %v", err)
	}

	// Poprawne logowanie.
	if _, err := s.Authenticate("nowy@student.pl", "tajne123"); err != nil {
		t.Errorf("logowanie poprawnymi danymi nie powiodło się: %v", err)
	}
	// Błędne hasło.
	if _, err := s.Authenticate("nowy@student.pl", "zle"); !errors.Is(err, ErrInvalidLogin) {
		t.Errorf("oczekiwano ErrInvalidLogin, otrzymano %v", err)
	}
}

func TestCreateReservationSuccess(t *testing.T) {
	s := newSeededStore(t)
	u, _ := s.Register("Test", "test@student.pl", "tajne123")

	day := startOfToday()
	from := day.Add(6 * time.Hour)
	to := from.Add(time.Hour)

	res, err := s.CreateReservation(u.UserID, 1, 1, from, to)
	if err != nil {
		t.Fatalf("CreateReservation: %v", err)
	}
	if res.ReservationID == 0 || !res.IsActive() {
		t.Errorf("nieprawidłowa utworzona rezerwacja: %+v", res)
	}
}

func TestCreateReservationRejectsOverlap(t *testing.T) {
	s := newSeededStore(t)
	u, _ := s.Register("Test", "test@student.pl", "tajne123")
	day := startOfToday()

	if _, err := s.CreateReservation(u.UserID, 1, 0, day.Add(6*time.Hour), day.Add(7*time.Hour)); err != nil {
		t.Fatalf("pierwsza rezerwacja: %v", err)
	}
	// Nakładający się przedział na tym samym urządzeniu.
	_, err := s.CreateReservation(u.UserID, 1, 0, day.Add(6*time.Hour+30*time.Minute), day.Add(8*time.Hour))
	if !errors.Is(err, ErrTimeConflict) {
		t.Errorf("oczekiwano ErrTimeConflict, otrzymano %v", err)
	}
}

func TestCreateReservationEnforcesDailyLimit(t *testing.T) {
	s := newSeededStore(t)
	u, _ := s.Register("Test", "test@student.pl", "tajne123")
	day := startOfToday()
	slot := func(h int) (time.Time, time.Time) {
		return day.Add(time.Duration(h) * time.Hour), day.Add(time.Duration(h)*time.Hour + 30*time.Minute)
	}

	// Dwie rezerwacje tego samego dnia (różne urządzenia) — dozwolone.
	f1, t1 := slot(6)
	if _, err := s.CreateReservation(u.UserID, 1, 0, f1, t1); err != nil {
		t.Fatalf("rezerwacja 1: %v", err)
	}
	f2, t2 := slot(6)
	if _, err := s.CreateReservation(u.UserID, 2, 0, f2, t2); err != nil {
		t.Fatalf("rezerwacja 2: %v", err)
	}
	// Trzecia tego samego dnia — przekroczenie limitu.
	f3, t3 := slot(6)
	if _, err := s.CreateReservation(u.UserID, 3, 0, f3, t3); !errors.Is(err, ErrDailyLimit) {
		t.Errorf("oczekiwano ErrDailyLimit, otrzymano %v", err)
	}
}

func TestCreateReservationRejectsProgramMismatch(t *testing.T) {
	s := newSeededStore(t)
	u, _ := s.Register("Test", "test@student.pl", "tajne123")
	day := startOfToday()
	from, to := day.Add(6*time.Hour), day.Add(7*time.Hour)

	// Urządzenie 3 to suszarka; program 1 (Szybki) jest dla pralki → niezgodność.
	if _, err := s.CreateReservation(u.UserID, 3, 1, from, to); !errors.Is(err, ErrProgramMismatch) {
		t.Errorf("oczekiwano ErrProgramMismatch (suszarka + program pralki), otrzymano %v", err)
	}
	// Urządzenie 1 to pralka; program 4 (Suszenie) jest dla suszarki → niezgodność.
	if _, err := s.CreateReservation(u.UserID, 1, 4, from, to); !errors.Is(err, ErrProgramMismatch) {
		t.Errorf("oczekiwano ErrProgramMismatch (pralka + program suszenia), otrzymano %v", err)
	}
	// Poprawne dopasowanie: suszarka 3 + program suszenia 4.
	if _, err := s.CreateReservation(u.UserID, 3, 4, from, to); err != nil {
		t.Errorf("zgodny program powinien zostać przyjęty, błąd: %v", err)
	}
}

func TestCreateReservationRejectsUnavailableDevice(t *testing.T) {
	s := newSeededStore(t)
	u, _ := s.Register("Test", "test@student.pl", "tajne123")
	day := startOfToday()
	// Urządzenie 4 jest niedostępne (seed).
	_, err := s.CreateReservation(u.UserID, 4, 0, day.Add(6*time.Hour), day.Add(7*time.Hour))
	if !errors.Is(err, ErrDeviceUnavail) {
		t.Errorf("oczekiwano ErrDeviceUnavail, otrzymano %v", err)
	}
}

func TestCreateReservationRejectsInvalidRange(t *testing.T) {
	s := newSeededStore(t)
	u, _ := s.Register("Test", "test@student.pl", "tajne123")
	day := startOfToday()
	_, err := s.CreateReservation(u.UserID, 1, 0, day.Add(7*time.Hour), day.Add(6*time.Hour))
	if !errors.Is(err, ErrInvalidRange) {
		t.Errorf("oczekiwano ErrInvalidRange, otrzymano %v", err)
	}
}

func TestDeviceBusyMap(t *testing.T) {
	s := newSeededStore(t)
	u, _ := s.Register("Test", "test@student.pl", "tajne123")
	day := startOfToday()
	from := day.Add(6 * time.Hour) // 06:00
	to := day.Add(7 * time.Hour)   // 07:00
	if _, err := s.CreateReservation(u.UserID, 1, 0, from, to); err != nil {
		t.Fatalf("CreateReservation: %v", err)
	}

	// W trakcie rezerwacji urządzenie 1 jest zajęte do 07:00.
	mid := day.Add(6*time.Hour + 30*time.Minute)
	busy := s.DeviceBusyMap(mid)
	if until, ok := busy[1]; !ok || !until.Equal(to) {
		t.Errorf("urządzenie 1 powinno być zajęte do %v, mapa: %v", to, busy)
	}
	// Inne urządzenie nie jest zajęte o tej porze.
	if _, ok := busy[3]; ok {
		t.Errorf("urządzenie 3 nie powinno być zajęte o %v", mid)
	}
	// Po zakończeniu rezerwacji urządzenie jest wolne.
	if _, ok := s.DeviceBusyMap(day.Add(8 * time.Hour))[1]; ok {
		t.Errorf("urządzenie 1 nie powinno być zajęte o 08:00")
	}

	// Anulowanie zwalnia urządzenie.
	res := s.ReservationsByUser(u.UserID)[0]
	if err := s.CancelReservation(res.ReservationID, u); err != nil {
		t.Fatalf("CancelReservation: %v", err)
	}
	if _, ok := s.DeviceBusyMap(mid)[1]; ok {
		t.Errorf("po anulowaniu urządzenie 1 nie powinno być zajęte")
	}
}

func TestCancelReservation(t *testing.T) {
	s := newSeededStore(t)
	owner, _ := s.Register("Wlasciciel", "wl@student.pl", "tajne123")
	other, _ := s.Register("Obcy", "obcy@student.pl", "tajne123")
	day := startOfToday()
	res, _ := s.CreateReservation(owner.UserID, 1, 0, day.Add(6*time.Hour), day.Add(7*time.Hour))

	// Obcy student nie może anulować cudzej rezerwacji.
	if err := s.CancelReservation(res.ReservationID, other); !errors.Is(err, ErrForbidden) {
		t.Errorf("oczekiwano ErrForbidden, otrzymano %v", err)
	}
	// Właściciel może.
	if err := s.CancelReservation(res.ReservationID, owner); err != nil {
		t.Fatalf("anulowanie przez właściciela: %v", err)
	}
	got, _ := s.Get("reservation", res.ReservationID)
	if got.(domain.Reservation).IsActive() {
		t.Errorf("rezerwacja powinna być anulowana")
	}
}

func TestAdminDeviceManagement(t *testing.T) {
	s := newSeededStore(t)
	d, err := s.AddDevice(domain.DeviceWasher, domain.StatusAvailable)
	if err != nil {
		t.Fatalf("AddDevice: %v", err)
	}
	if d.DeviceID != SeedCount+1 {
		t.Errorf("nowe urządzenie powinno dostać numer %d, otrzymało %d", SeedCount+1, d.DeviceID)
	}
	upd, err := s.UpdateDeviceStatus(d.DeviceID, domain.StatusUnavailable)
	if err != nil {
		t.Fatalf("UpdateDeviceStatus: %v", err)
	}
	if upd.Status != domain.StatusUnavailable {
		t.Errorf("status nie został zaktualizowany")
	}
	// Nieprawidłowy typ urządzenia.
	if _, err := s.AddDevice("toaster", domain.StatusAvailable); !errors.Is(err, ErrBadDevice) {
		t.Errorf("oczekiwano ErrBadDevice, otrzymano %v", err)
	}
}

func TestSetUserRole(t *testing.T) {
	s := newSeededStore(t)
	admin, _ := s.GetUser(1) // seedowany administrator (jedyny)
	student3, _ := s.GetUser(3)

	// Student nie może zmieniać ról.
	if _, err := s.SetUserRole(4, domain.RoleAdmin, student3); !errors.Is(err, ErrForbidden) {
		t.Errorf("oczekiwano ErrForbidden, otrzymano %v", err)
	}
	// Nieprawidłowa rola.
	if _, err := s.SetUserRole(2, "superuser", admin); !errors.Is(err, ErrBadRole) {
		t.Errorf("oczekiwano ErrBadRole, otrzymano %v", err)
	}
	// Nie wolno zdegradować ostatniego administratora.
	if _, err := s.SetUserRole(1, domain.RoleStudent, admin); !errors.Is(err, ErrLastAdmin) {
		t.Errorf("oczekiwano ErrLastAdmin, otrzymano %v", err)
	}

	// Administrator mianuje kolejnego administratora.
	u2, err := s.SetUserRole(2, domain.RoleAdmin, admin)
	if err != nil {
		t.Fatalf("mianowanie admina: %v", err)
	}
	if !u2.IsAdmin() {
		t.Errorf("użytkownik 2 powinien być administratorem")
	}
	// Teraz są dwaj administratorzy — degradacja pierwszego jest dozwolona.
	if _, err := s.SetUserRole(1, domain.RoleStudent, admin); err != nil {
		t.Errorf("degradacja przy dwóch adminach powinna się udać, błąd: %v", err)
	}
}

func TestSnapshotRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")

	s1 := New(fakeHasher{})
	s1.SetSnapshotPath(path)
	if err := s1.Seed(); err != nil {
		t.Fatalf("Seed: %v", err)
	}
	u, _ := s1.Register("Po Migawce", "po@student.pl", "tajne123")

	// Wczytanie do nowego magazynu.
	s2 := New(fakeHasher{})
	if err := s2.Load(path); err != nil {
		t.Fatalf("Load: %v", err)
	}
	if s2.Size() != s1.Size() {
		t.Errorf("rozmiar po wczytaniu = %d, oczekiwano %d", s2.Size(), s1.Size())
	}
	if _, ok := s2.GetUser(u.UserID); !ok {
		t.Errorf("zarejestrowany użytkownik nie przetrwał zapisu/odczytu migawki")
	}
	// Liczniki muszą być odtworzone — kolejny użytkownik dostaje następny numer.
	next, _ := s2.Register("Kolejny", "kolejny@student.pl", "tajne123")
	if next.UserID != u.UserID+1 {
		t.Errorf("licznik nie został odtworzony: nowy id %d, oczekiwano %d", next.UserID, u.UserID+1)
	}
}
