package store

import (
	"encoding/json"
	"os"
	"sort"

	"pralka/internal/domain"
)

// snapshotData to serializowalna (JSON) postać stanu magazynu. Numery
// porządkowe (liczniki) są odtwarzane przy wczytywaniu na podstawie obiektów,
// więc nie trzeba ich zapisywać.
type snapshotData struct {
	Users        []domain.User        `json:"users"`
	Devices      []domain.Device      `json:"devices"`
	Programs     []domain.Program     `json:"programs"`
	Reservations []domain.Reservation `json:"reservations"`
}

// marshalLocked buduje migawkę bieżącego stanu i serializuje ją do JSON.
// Wymaga trzymania blokady (odczytu lub zapisu).
func (s *Store) marshalLocked() ([]byte, error) {
	var snap snapshotData
	for _, e := range s.objects {
		switch v := e.(type) {
		case domain.User:
			snap.Users = append(snap.Users, v)
		case domain.Device:
			snap.Devices = append(snap.Devices, v)
		case domain.Program:
			snap.Programs = append(snap.Programs, v)
		case domain.Reservation:
			snap.Reservations = append(snap.Reservations, v)
		}
	}
	sort.Slice(snap.Users, func(i, j int) bool { return snap.Users[i].UserID < snap.Users[j].UserID })
	sort.Slice(snap.Devices, func(i, j int) bool { return snap.Devices[i].DeviceID < snap.Devices[j].DeviceID })
	sort.Slice(snap.Programs, func(i, j int) bool { return snap.Programs[i].ProgramID < snap.Programs[j].ProgramID })
	sort.Slice(snap.Reservations, func(i, j int) bool {
		return snap.Reservations[i].ReservationID < snap.Reservations[j].ReservationID
	})
	return json.MarshalIndent(snap, "", "  ")
}

// persistLocked zapisuje migawkę stanu do pliku (jeśli skonfigurowano ścieżkę).
// Wymaga trzymania blokady zapisu. Zapis jest atomowy (zapis do pliku
// tymczasowego + zmiana nazwy), aby nie pozostawić uszkodzonej migawki.
func (s *Store) persistLocked() {
	if s.snapshotPath == "" {
		return
	}
	data, err := s.marshalLocked()
	if err != nil {
		s.logf("[STORE] błąd serializacji migawki: %v", err)
		return
	}
	tmp := s.snapshotPath + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		s.logf("[STORE] błąd zapisu migawki: %v", err)
		return
	}
	if err := os.Rename(tmp, s.snapshotPath); err != nil {
		s.logf("[STORE] błąd zamiany migawki: %v", err)
	}
}

// Save wymusza natychmiastowy zapis migawki na dysk.
func (s *Store) Save() {
	s.mu.RLock()
	defer s.mu.RUnlock()
	s.persistLocked()
}

// Load wczytuje stan magazynu z pliku migawki. Zwraca os.ErrNotExist, gdy plik
// nie istnieje (wywołujący powinien wtedy wykonać Seed).
func (s *Store) Load(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var snap snapshotData
	if err := json.Unmarshal(data, &snap); err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	s.objects = make(map[string]domain.Entity)
	s.counters = make(map[string]int)
	for _, u := range snap.Users {
		s.putLocked(u)
	}
	for _, d := range snap.Devices {
		s.putLocked(d)
	}
	for _, p := range snap.Programs {
		// Zgodność wstecz: starsze migawki nie miały pola DeviceType — wnioskujemy
		// je z kategorii programu ("dry" → suszarka, w przeciwnym razie pralka).
		if p.DeviceType == "" {
			if p.Type == "dry" {
				p.DeviceType = domain.DeviceDryer
			} else {
				p.DeviceType = domain.DeviceWasher
			}
		}
		s.putLocked(p)
	}
	for _, r := range snap.Reservations {
		s.putLocked(r)
	}
	s.snapshotPath = path
	return nil
}

// LoadOrSeed próbuje wczytać stan z pliku; jeśli plik nie istnieje, wykonuje
// Seed i zapisuje pierwszą migawkę. Ścieżka migawki zostaje zapamiętana.
func (s *Store) LoadOrSeed(path string) error {
	err := s.Load(path)
	if err == nil {
		return nil
	}
	if !os.IsNotExist(err) {
		return err
	}
	s.SetSnapshotPath(path)
	return s.Seed()
}
