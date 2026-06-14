package domain

import (
	"strings"
	"testing"
	"time"
)

func TestUserEquals(t *testing.T) {
	a := NewUser(1, "Jan", "jan@x.pl", "hashA", RoleStudent)
	// Ta sama tożsamość (id + e-mail), inna nazwa i hash — wciąż równe.
	b := NewUser(1, "Janusz", "jan@x.pl", "hashB", RoleAdmin)
	c := NewUser(2, "Jan", "jan@x.pl", "hashA", RoleStudent)
	d := NewUser(1, "Jan", "inny@x.pl", "hashA", RoleStudent)

	if !a.Equals(b) {
		t.Errorf("oczekiwano równości użytkowników o tym samym id i e-mailu")
	}
	if a.Equals(c) {
		t.Errorf("użytkownicy o różnym id nie powinni być równi")
	}
	if a.Equals(d) {
		t.Errorf("użytkownicy o różnym e-mailu nie powinni być równi")
	}
}

func TestDeviceEquals(t *testing.T) {
	a := NewDevice(1, DeviceWasher, StatusAvailable)
	b := NewDevice(1, DeviceWasher, StatusAvailable)
	c := NewDevice(1, DeviceWasher, StatusUnavailable)

	if !a.Equals(b) {
		t.Errorf("identyczne urządzenia powinny być równe")
	}
	if a.Equals(c) {
		t.Errorf("urządzenia o różnym statusie nie powinny być równe")
	}
}

func TestProgramEquals(t *testing.T) {
	a := NewProgram(1, "Szybki", "standard", 30, DeviceWasher)
	b := NewProgram(1, "Szybki", "standard", 30, DeviceWasher)
	c := NewProgram(1, "Szybki", "standard", 45, DeviceWasher)
	d := NewProgram(1, "Szybki", "standard", 30, DeviceDryer)

	if !a.Equals(b) {
		t.Errorf("identyczne programy powinny być równe")
	}
	if a.Equals(c) {
		t.Errorf("programy o różnym czasie nie powinny być równe")
	}
	if a.Equals(d) {
		t.Errorf("programy o różnym typie urządzenia nie powinny być równe")
	}
}

func TestProgramAppliesTo(t *testing.T) {
	dry := NewProgram(4, "Suszenie", "dry", 45, DeviceDryer)
	if !dry.AppliesTo(DeviceDryer) {
		t.Errorf("program suszenia powinien pasować do suszarki")
	}
	if dry.AppliesTo(DeviceWasher) {
		t.Errorf("program suszenia nie powinien pasować do pralki")
	}
}

func TestReservationEquals(t *testing.T) {
	from := time.Date(2026, 6, 14, 10, 0, 0, 0, time.Local)
	to := from.Add(time.Hour)
	a := NewReservation(1, 2, 3, 4, from, to)
	b := NewReservation(1, 2, 3, 4, from, to)
	c := NewReservation(1, 2, 3, 4, from, to.Add(time.Minute))

	if !a.Equals(b) {
		t.Errorf("identyczne rezerwacje powinny być równe")
	}
	if a.Equals(c) {
		t.Errorf("rezerwacje o różnym czasie zakończenia nie powinny być równe")
	}
}

func TestReservationOverlaps(t *testing.T) {
	base := time.Date(2026, 6, 14, 10, 0, 0, 0, time.Local)
	r := NewReservation(1, 1, 1, 0, base, base.Add(time.Hour)) // 10:00–11:00 urz. 1

	cases := []struct {
		name string
		o    Reservation
		want bool
	}{
		{"nakładające się na tym samym urządzeniu",
			NewReservation(2, 2, 1, 0, base.Add(30*time.Minute), base.Add(90*time.Minute)), true},
		{"stykające się (back-to-back) — brak kolizji",
			NewReservation(3, 2, 1, 0, base.Add(time.Hour), base.Add(2*time.Hour)), false},
		{"rozłączne w czasie",
			NewReservation(4, 2, 1, 0, base.Add(2*time.Hour), base.Add(3*time.Hour)), false},
		{"nakładające się, ale inne urządzenie",
			NewReservation(5, 2, 2, 0, base.Add(30*time.Minute), base.Add(90*time.Minute)), false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := r.Overlaps(c.o); got != c.want {
				t.Errorf("Overlaps = %v, oczekiwano %v", got, c.want)
			}
		})
	}
}

func TestReservationCovers(t *testing.T) {
	base := time.Date(2026, 6, 14, 10, 0, 0, 0, time.Local)
	r := NewReservation(1, 1, 1, 0, base, base.Add(time.Hour)) // 10:00–11:00

	if !r.Covers(base.Add(30 * time.Minute)) {
		t.Errorf("10:30 powinno mieścić się w rezerwacji 10:00–11:00")
	}
	if !r.Covers(base) {
		t.Errorf("początek (10:00) powinien być objęty (przedział [from, to))")
	}
	if r.Covers(base.Add(time.Hour)) {
		t.Errorf("koniec (11:00) nie powinien być objęty (przedział półotwarty)")
	}
	if r.Covers(base.Add(-time.Minute)) {
		t.Errorf("9:59 nie powinno być objęte")
	}
}

func TestReservationSameDay(t *testing.T) {
	from := time.Date(2026, 6, 14, 23, 0, 0, 0, time.Local)
	r := NewReservation(1, 1, 1, 0, from, from.Add(time.Hour))
	if !r.SameDay(time.Date(2026, 6, 14, 1, 0, 0, 0, time.Local)) {
		t.Errorf("oczekiwano tego samego dnia")
	}
	if r.SameDay(time.Date(2026, 6, 15, 1, 0, 0, 0, time.Local)) {
		t.Errorf("nie oczekiwano tego samego dnia")
	}
}

func TestStringContainsKeyFields(t *testing.T) {
	u := NewUser(7, "Ala", "ala@x.pl", "h", RoleStudent)
	if s := u.String(); !strings.Contains(s, "ala@x.pl") || !strings.Contains(s, "7") {
		t.Errorf("String() użytkownika nie zawiera kluczowych pól: %q", s)
	}
	d := NewDevice(3, DeviceDryer, StatusAvailable)
	if s := d.String(); !strings.Contains(s, DeviceDryer) {
		t.Errorf("String() urządzenia nie zawiera typu: %q", s)
	}
}

func TestKindAndOrdinal(t *testing.T) {
	var e Entity = NewUser(5, "X", "x@x.pl", "h", RoleStudent)
	if e.Kind() != "user" || e.Ordinal() != 5 {
		t.Errorf("Kind/Ordinal = %s/%d, oczekiwano user/5", e.Kind(), e.Ordinal())
	}
}

func TestSanitizedRemovesHash(t *testing.T) {
	u := NewUser(1, "Jan", "jan@x.pl", "tajnyHash", RoleStudent)
	if u.Sanitized().PasswordHash != "" {
		t.Errorf("Sanitized() powinno usuwać hash hasła")
	}
}
