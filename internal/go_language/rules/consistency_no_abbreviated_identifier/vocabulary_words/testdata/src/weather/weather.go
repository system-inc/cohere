// Package weather stands in for a package we do not own, whose names hold `temp`, as a weather service's client's do.
// The rule is not run over it: its names are the ones temporarywords must be allowed to call and set.
package weather

// Reading is the dependency's own type, so its Temp field keeps the dependency's spelling wherever it is set.
type Reading struct {
	Temp     float64
	Humidity float64
}

// CurrentTemp is the dependency's own function, so a call of it declares nothing.
func CurrentTemp(city string) float64 {
	return float64(len(city))
}

// Describe takes the dependency's Reading.
func Describe(reading Reading) string {
	if reading.Temp > reading.Humidity {
		return "warm"
	}
	return "humid"
}
