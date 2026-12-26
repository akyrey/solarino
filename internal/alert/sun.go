package alert

import (
	"math"
	"time"
)

// Location is a place on Earth, in degrees north and east.
type Location struct{ Latitude, Longitude float64 }

// sunElevation returns the height of the sun above the horizon in degrees, accurate to about one degree.
func sunElevation(at time.Time, place Location) float64 {
	const degree = math.Pi / 180
	utc := at.UTC()
	hour := float64(utc.Hour()) + float64(utc.Minute())/60
	year := 2 * math.Pi / 365 * (float64(utc.YearDay()-1) + (hour-12)/24)

	// Approximations by NOAA for the equation of time (minutes) and the declination (radians).
	equation := 229.18 * (0.000075 + 0.001868*math.Cos(year) - 0.032077*math.Sin(year) -
		0.014615*math.Cos(2*year) - 0.040849*math.Sin(2*year))
	declination := 0.006918 - 0.399912*math.Cos(year) + 0.070257*math.Sin(year) -
		0.006758*math.Cos(2*year) + 0.000907*math.Sin(2*year) - 0.002697*math.Cos(3*year) + 0.00148*math.Sin(3*year)

	solarMinutes := hour*60 + equation + 4*place.Longitude
	hourAngle := (solarMinutes/4 - 180) * degree
	latitude := place.Latitude * degree
	return math.Asin(math.Sin(latitude)*math.Sin(declination)+
		math.Cos(latitude)*math.Cos(declination)*math.Cos(hourAngle)) / degree
}
