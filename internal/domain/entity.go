// Package domain zawiera modele danych systemu Pralka++ (User, Device,
// Program, Reservation) wraz z czystą logiką biznesową (wykrywanie kolizji
// czasowych). Pakiet nie zależy od żadnych zewnętrznych bibliotek, dzięki
// czemu logikę można testować jednostkowo bez warstwy sieciowej.
package domain

// Entity to wspólny interfejs implementowany przez każdy model domeny.
// Umożliwia polimorficzną obsługę obiektów: przechowywanie ich w jednej mapie
// (klucz "<kind>_<ordinal>") oraz przesyłanie jako heterogenicznej kolekcji
// przez gniazdo sieciowe (zob. pakiet internal/protocol).
type Entity interface {
	// Kind zwraca nazwę klasy (małymi literami) używaną jako prefiks klucza
	// w mapie, np. "user" → "user_1", "user_2", ...
	Kind() string
	// Ordinal zwraca numer porządkowy obiektu w obrębie jego klasy.
	Ordinal() int
	// String zwraca czytelną reprezentację obiektu (odpowiednik toString).
	String() string
}
