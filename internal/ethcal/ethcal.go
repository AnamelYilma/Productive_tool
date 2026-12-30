package ethcal

import (
	"fmt"
	"time"
)

// ethEpoch is the JDN offset for the Ethiopian calendar epoch (Beyene-Kudlek / Dershowitz-Reingold),
// where Ethiopian 1/1/1 equals Julian August 29, 8 CE (JDN 1724221 = ethEpoch + 365).
const ethEpoch = 1723856

// MonthNames are the 13 Ethiopian month names in Latin transliteration.
var MonthNames = [13]string{
	"Meskerem",
	"Tikimt",
	"Hidar",
	"Tahsas",
	"Tir",
	"Yekatit",
	"Megabit",
	"Miazia",
	"Ginbot",
	"Sene",
	"Hamle",
	"Nehase",
	"Pagume",
}

// MonthNamesAm are the 13 Ethiopian month names in Amharic (Ge'ez script).
var MonthNamesAm = [13]string{
	"መስከረም",
	"ጥቅምት",
	"ኅዳር",
	"ታኅሣሥ",
	"ጥር",
	"የካቲት",
	"መጋቢት",
	"ሚያዝያ",
	"ግንቦት",
	"ሰኔ",
	"ሐምሌ",
	"ነሐሴ",
	"ጳጉሜ",
}

// EthDate represents a date in the Ethiopian calendar.
type EthDate struct {
	Year        int    `json:"year"`
	Month       int    `json:"month"`
	Day         int    `json:"day"`
	MonthName   string `json:"month_name"`
	MonthNameAm string `json:"month_name_am"`
	Formatted   string `json:"formatted"`
}

// IsEthiopianLeapYear reports whether the given Ethiopian year has 6 days in Pagume.
// For positive Ethiopian years, a year is a leap year when year%4 == 3.
func IsEthiopianLeapYear(year int) bool {
	return ((year%4)+4)%4 == 3
}

// DaysInEthiopianMonth returns the number of days in the specified Ethiopian month (1..13).
// Returns 0 for invalid months outside 1..13.
func DaysInEthiopianMonth(year, month int) int {
	if month >= 1 && month <= 12 {
		return 30
	}
	if month == 13 {
		if IsEthiopianLeapYear(year) {
			return 6
		}
		return 5
	}
	return 0
}

// GregorianToEthiopian converts a proleptic Gregorian calendar date to an EthDate.
func GregorianToEthiopian(year, month, day int) (EthDate, error) {
	if err := validateGregorian(year, month, day); err != nil {
		return EthDate{}, err
	}
	jdn := gregorianToJDN(year, month, day)
	ey, em, ed := jdnToEthiopian(jdn)
	if ey < 1 {
		return EthDate{}, fmt.Errorf("gregorian date %04d-%02d-%02d precedes Ethiopian epoch", year, month, day)
	}
	return newEthDate(ey, em, ed), nil
}

// EthiopianToGregorian converts an Ethiopian calendar date to a Gregorian (year, month, day).
func EthiopianToGregorian(year, month, day int) (int, int, int, error) {
	if year < 1 {
		return 0, 0, 0, fmt.Errorf("invalid ethiopian year %d: must be >= 1", year)
	}
	maxDay := DaysInEthiopianMonth(year, month)
	if maxDay == 0 {
		return 0, 0, 0, fmt.Errorf("invalid ethiopian month %d: must be 1..13", month)
	}
	if day < 1 || day > maxDay {
		return 0, 0, 0, fmt.Errorf("invalid ethiopian day %d for %d-%02d: must be 1..%d", day, year, month, maxDay)
	}
	jdn := ethiopianToJDN(year, month, day)
	gy, gm, gd := jdnToGregorian(jdn)
	return gy, gm, gd, nil
}

// FromISODate parses a Gregorian YYYY-MM-DD string and returns the equivalent EthDate.
func FromISODate(iso string) (EthDate, error) {
	if len(iso) != 10 {
		return EthDate{}, fmt.Errorf("invalid ISO date %q: expected YYYY-MM-DD", iso)
	}
	t, err := time.Parse("2006-01-02", iso)
	if err != nil || t.Format("2006-01-02") != iso {
		return EthDate{}, fmt.Errorf("invalid ISO date %q: expected valid YYYY-MM-DD", iso)
	}
	return GregorianToEthiopian(t.Year(), int(t.Month()), t.Day())
}

// ToISODate converts an Ethiopian date to a Gregorian YYYY-MM-DD string.
func ToISODate(year, month, day int) (string, error) {
	gy, gm, gd, err := EthiopianToGregorian(year, month, day)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%04d-%02d-%02d", gy, gm, gd), nil
}

func newEthDate(year, month, day int) EthDate {
	name := MonthNames[month-1]
	nameAm := MonthNamesAm[month-1]
	return EthDate{
		Year:        year,
		Month:       month,
		Day:         day,
		MonthName:   name,
		MonthNameAm: nameAm,
		Formatted:   fmt.Sprintf("%s %d, %d", name, day, year),
	}
}

func validateGregorian(year, month, day int) error {
	if year < 1 {
		return fmt.Errorf("invalid gregorian year %d: must be >= 1", year)
	}
	if month < 1 || month > 12 {
		return fmt.Errorf("invalid gregorian month %d: must be 1..12", month)
	}
	t := time.Date(year, time.Month(month), day, 0, 0, 0, 0, time.UTC)
	if t.Year() != year || int(t.Month()) != month || t.Day() != day {
		return fmt.Errorf("invalid gregorian date %04d-%02d-%02d", year, month, day)
	}
	return nil
}

func gregorianToJDN(year, month, day int) int {
	a := (14 - month) / 12
	y := year + 4800 - a
	m := month + 12*a - 3
	return day + (153*m+2)/5 + 365*y + y/4 - y/100 + y/400 - 32045
}

func jdnToGregorian(jdn int) (int, int, int) {
	a := jdn + 32044
	b := (4*a + 3) / 146097
	c := a - (146097*b)/4
	d := (4*c + 3) / 1461
	e := c - (1461*d)/4
	m := (5*e + 2) / 153
	day := e - (153*m+2)/5 + 1
	month := m + 3 - 12*(m/10)
	year := 100*b + d - 4800 + m/10
	return year, month, day
}

func ethiopianToJDN(year, month, day int) int {
	return (ethEpoch + 365) + 365*(year-1) + year/4 + 30*month + day - 31
}

func jdnToEthiopian(jdn int) (int, int, int) {
	diff := jdn - ethEpoch
	r := diff % 1461
	if r < 0 {
		r += 1461
	}
	q := (diff - r) / 1461
	n := (r % 365) + 365*(r/1460)
	year := 4*q + r/365 - r/1460
	month := n/30 + 1
	day := n%30 + 1
	return year, month, day
}
