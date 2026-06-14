package domain

import "fmt"

// Typy oraz statusy urządzeń pralniczych.
const (
	DeviceWasher = "washer" // pralka
	DeviceDryer  = "dryer"  // suszarka

	StatusAvailable   = "available"   // dostępne
	StatusUnavailable = "unavailable" // niedostępne (np. serwis)
)

// Device reprezentuje urządzenie pralnicze (pralkę lub suszarkę).
type Device struct {
	DeviceID int
	Type     string // washer | dryer
	Status   string // available | unavailable
}

// NewDevice to konstruktor klasy Device.
func NewDevice(id int, deviceType, status string) Device {
	return Device{DeviceID: id, Type: deviceType, Status: status}
}

func (d Device) Kind() string { return "device" }
func (d Device) Ordinal() int { return d.DeviceID }

func (d Device) String() string {
	return fmt.Sprintf("Device{id=%d, type=%s, status=%s}", d.DeviceID, d.Type, d.Status)
}

// Equals porównuje dwa urządzenia po wszystkich polach.
func (d Device) Equals(other Device) bool {
	return d.DeviceID == other.DeviceID &&
		d.Type == other.Type &&
		d.Status == other.Status
}

// IsAvailable informuje, czy urządzenie jest oznaczone jako dostępne.
func (d Device) IsAvailable() bool { return d.Status == StatusAvailable }
