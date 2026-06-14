package domain

import (
	"fmt"
	"time"
)

// Statusy rezerwacji.
const (
	ReservationActive    = "active"    // aktywna
	ReservationCancelled = "cancelled" // anulowana
)

// Reservation reprezentuje pojedynczą rezerwację urządzenia przez użytkownika
// w określonym przedziale czasowym.
type Reservation struct {
	ReservationID int
	UserID        int
	DeviceID      int
	ProgramID     int // 0 = brak przypisanego programu (opcjonalny)
	DateFrom      time.Time
	DateTo        time.Time
	Status        string // active | cancelled
}

// NewReservation to konstruktor klasy Reservation. Nowa rezerwacja jest
// domyślnie aktywna.
func NewReservation(id, userID, deviceID, programID int, from, to time.Time) Reservation {
	return Reservation{
		ReservationID: id,
		UserID:        userID,
		DeviceID:      deviceID,
		ProgramID:     programID,
		DateFrom:      from,
		DateTo:        to,
		Status:        ReservationActive,
	}
}

func (r Reservation) Kind() string { return "reservation" }
func (r Reservation) Ordinal() int { return r.ReservationID }

func (r Reservation) String() string {
	return fmt.Sprintf("Reservation{id=%d, user=%d, device=%d, program=%d, %s–%s, status=%s}",
		r.ReservationID, r.UserID, r.DeviceID, r.ProgramID,
		r.DateFrom.Format("2006-01-02 15:04"), r.DateTo.Format("15:04"), r.Status)
}

// Equals porównuje dwie rezerwacje po wszystkich polach.
func (r Reservation) Equals(other Reservation) bool {
	return r.ReservationID == other.ReservationID &&
		r.UserID == other.UserID &&
		r.DeviceID == other.DeviceID &&
		r.ProgramID == other.ProgramID &&
		r.DateFrom.Equal(other.DateFrom) &&
		r.DateTo.Equal(other.DateTo) &&
		r.Status == other.Status
}

// IsActive informuje, czy rezerwacja jest aktywna.
func (r Reservation) IsActive() bool { return r.Status == ReservationActive }

// Overlaps sprawdza, czy dwie rezerwacje nakładają się w czasie na tym samym
// urządzeniu. Używane są przedziały półotwarte [from, to), dzięki czemu
// rezerwacje "stykające się" (jedna kończy się dokładnie wtedy, gdy zaczyna
// kolejna) nie są traktowane jako kolizja.
func (r Reservation) Overlaps(other Reservation) bool {
	if r.DeviceID != other.DeviceID {
		return false
	}
	return r.DateFrom.Before(other.DateTo) && other.DateFrom.Before(r.DateTo)
}

// Covers informuje, czy rezerwacja obejmuje podany moment w czasie
// (from <= t < to). Wykorzystywane do wyznaczania statusu "zajęte" urządzenia
// w czasie rzeczywistym.
func (r Reservation) Covers(t time.Time) bool {
	return !r.DateFrom.After(t) && t.Before(r.DateTo)
}

// SameDay informuje, czy rezerwacja rozpoczyna się w podanym dniu
// kalendarzowym (wykorzystywane przy limicie 2 rezerwacji dziennie).
func (r Reservation) SameDay(day time.Time) bool {
	y1, m1, d1 := r.DateFrom.Date()
	y2, m2, d2 := day.Date()
	return y1 == y2 && m1 == m2 && d1 == d2
}
