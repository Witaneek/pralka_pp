package domain

import "fmt"

// Program reprezentuje program prania/suszenia możliwy do wyboru przy
// rezerwacji. Pole DeviceType wskazuje, dla jakiego typu urządzenia program
// jest przeznaczony (np. programy suszenia tylko dla suszarek). Dzięki temu
// rozszerzanie listy programów sprowadza się do dodania kolejnego obiektu z
// odpowiednim DeviceType.
type Program struct {
	ProgramID       int
	Name            string // np. "Szybki", "Delikatny"
	Type            string // kategoria programu, np. "standard", "eco", "dry"
	DurationMinutes int    // czas trwania w minutach
	DeviceType      string // typ urządzenia: washer | dryer
}

// NewProgram to konstruktor klasy Program.
func NewProgram(id int, name, programType string, durationMinutes int, deviceType string) Program {
	return Program{
		ProgramID:       id,
		Name:            name,
		Type:            programType,
		DurationMinutes: durationMinutes,
		DeviceType:      deviceType,
	}
}

func (p Program) Kind() string { return "program" }
func (p Program) Ordinal() int { return p.ProgramID }

func (p Program) String() string {
	return fmt.Sprintf("Program{id=%d, name=%q, type=%s, duration=%dmin, device=%s}",
		p.ProgramID, p.Name, p.Type, p.DurationMinutes, p.DeviceType)
}

// Equals porównuje dwa programy po wszystkich polach.
func (p Program) Equals(other Program) bool {
	return p.ProgramID == other.ProgramID &&
		p.Name == other.Name &&
		p.Type == other.Type &&
		p.DurationMinutes == other.DurationMinutes &&
		p.DeviceType == other.DeviceType
}

// AppliesTo informuje, czy program można uruchomić na urządzeniu danego typu.
func (p Program) AppliesTo(deviceType string) bool {
	return p.DeviceType == deviceType
}
