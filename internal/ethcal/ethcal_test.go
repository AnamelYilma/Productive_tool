package ethcal

import (
	"fmt"
	"testing"
	"time"
)

func TestKnownAnchorDates(t *testing.T) {
	cases := []struct {
		name       string
		gy, gm, gd int
		ey, em, ed int
		monthName  string
	}{
		{"Eth 2015 Pagume 6 (leap day)", 2023, 9, 11, 2015, 13, 6, "Pagume"},
		{"Eth 2016 New Year", 2023, 9, 12, 2016, 1, 1, "Meskerem"},
		{"Eth 2016 Pagume 5", 2024, 9, 10, 2016, 13, 5, "Pagume"},
		{"Eth 2017 New Year", 2024, 9, 11, 2017, 1, 1, "Meskerem"},
		{"Eth 2018 New Year", 2025, 9, 11, 2018, 1, 1, "Meskerem"},
		{"Eth 2019 New Year", 2026, 9, 11, 2019, 1, 1, "Meskerem"},
		{"Eth 2019 Tahsas 21", 2026, 12, 30, 2019, 4, 21, "Tahsas"},
		{"Eth 2019 Pagume 6 (leap day)", 2027, 9, 11, 2019, 13, 6, "Pagume"},
		{"Eth 2020 New Year", 2027, 9, 12, 2020, 1, 1, "Meskerem"},
		{"Gregorian leap day 2024-02-29", 2024, 2, 29, 2016, 6, 21, "Yekatit"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := GregorianToEthiopian(tc.gy, tc.gm, tc.gd)
			if err != nil {
				t.Fatalf("GregorianToEthiopian(%d-%02d-%02d) unexpected error: %v", tc.gy, tc.gm, tc.gd, err)
			}
			if got.Year != tc.ey || got.Month != tc.em || got.Day != tc.ed {
				t.Errorf("GregorianToEthiopian(%d-%02d-%02d) = %04d-%02d-%02d, want %04d-%02d-%02d",
					tc.gy, tc.gm, tc.gd, got.Year, got.Month, got.Day, tc.ey, tc.em, tc.ed)
			}
			if got.MonthName != tc.monthName {
				t.Errorf("MonthName = %q, want %q", got.MonthName, tc.monthName)
			}
			wantFormatted := fmt.Sprintf("%s %d, %d", tc.monthName, tc.ed, tc.ey)
			if got.Formatted != wantFormatted {
				t.Errorf("Formatted = %q, want %q", got.Formatted, wantFormatted)
			}

			gy, gm, gd, err := EthiopianToGregorian(tc.ey, tc.em, tc.ed)
			if err != nil {
				t.Fatalf("EthiopianToGregorian(%d-%02d-%02d) unexpected error: %v", tc.ey, tc.em, tc.ed, err)
			}
			if gy != tc.gy || gm != tc.gm || gd != tc.gd {
				t.Errorf("EthiopianToGregorian(%d-%02d-%02d) = %04d-%02d-%02d, want %04d-%02d-%02d",
					tc.ey, tc.em, tc.ed, gy, gm, gd, tc.gy, tc.gm, tc.gd)
			}
		})
	}
}

func TestLeapYearsAndMonthDays(t *testing.T) {
	cases := []struct {
		year     int
		wantLeap bool
		wantPag  int
	}{
		{2015, true, 6},
		{2016, false, 5},
		{2017, false, 5},
		{2018, false, 5},
		{2019, true, 6},
		{2020, false, 5},
	}

	for _, tc := range cases {
		if got := IsEthiopianLeapYear(tc.year); got != tc.wantLeap {
			t.Errorf("IsEthiopianLeapYear(%d) = %v, want %v", tc.year, got, tc.wantLeap)
		}
		if got := DaysInEthiopianMonth(tc.year, 13); got != tc.wantPag {
			t.Errorf("DaysInEthiopianMonth(%d, 13) = %d, want %d", tc.year, got, tc.wantPag)
		}
		for m := 1; m <= 12; m++ {
			if got := DaysInEthiopianMonth(tc.year, m); got != 30 {
				t.Errorf("DaysInEthiopianMonth(%d, %d) = %d, want 30", tc.year, m, got)
			}
		}
	}
	if got := DaysInEthiopianMonth(2019, 0); got != 0 {
		t.Errorf("DaysInEthiopianMonth(2019, 0) = %d, want 0", got)
	}
	if got := DaysInEthiopianMonth(2019, 14); got != 0 {
		t.Errorf("DaysInEthiopianMonth(2019, 14) = %d, want 0", got)
	}
}

func TestISOHelpersAndErrors(t *testing.T) {
	eth, err := FromISODate("2026-12-30")
	if err != nil {
		t.Fatalf("FromISODate failed: %v", err)
	}
	if eth.Year != 2019 || eth.Month != 4 || eth.Day != 21 {
		t.Fatalf("FromISODate(2026-12-30) = %+v, want 2019-04-21", eth)
	}

	iso, err := ToISODate(2019, 4, 21)
	if err != nil {
		t.Fatalf("ToISODate failed: %v", err)
	}
	if iso != "2026-12-30" {
		t.Fatalf("ToISODate(2019, 4, 21) = %q, want 2026-12-30", iso)
	}

	if _, err := FromISODate("2026-02-30"); err == nil {
		t.Error("expected error for invalid Gregorian date 2026-02-30")
	}
	if _, err := FromISODate("2026-12-3"); err == nil {
		t.Error("expected error for malformed ISO date")
	}
	if _, err := ToISODate(2016, 13, 6); err == nil {
		t.Error("expected error for Pagume 6 in non-leap Ethiopian year 2016")
	}
	if _, err := ToISODate(2019, 1, 31); err == nil {
		t.Error("expected error for day 31 in Ethiopian month")
	}
	if _, err := ToISODate(2019, 14, 1); err == nil {
		t.Error("expected error for month 14")
	}
}

func TestFiveYearDailyRoundTrip(t *testing.T) {
	start := time.Date(2023, 1, 1, 0, 0, 0, 0, time.UTC)
	end := time.Date(2028, 12, 31, 0, 0, 0, 0, time.UTC)

	for d := start; !d.After(end); d = d.AddDate(0, 0, 1) {
		eth, err := GregorianToEthiopian(d.Year(), int(d.Month()), d.Day())
		if err != nil {
			t.Fatalf("GregorianToEthiopian(%s) error: %v", d.Format("2006-01-02"), err)
		}
		if eth.Month < 1 || eth.Month > 13 {
			t.Fatalf("invalid eth month %d for %s", eth.Month, d.Format("2006-01-02"))
		}
		if max := DaysInEthiopianMonth(eth.Year, eth.Month); eth.Day < 1 || eth.Day > max {
			t.Fatalf("invalid eth day %d (max %d) for %s -> %+v", eth.Day, max, d.Format("2006-01-02"), eth)
		}
		gy, gm, gd, err := EthiopianToGregorian(eth.Year, eth.Month, eth.Day)
		if err != nil {
			t.Fatalf("EthiopianToGregorian(%+v) error: %v", eth, err)
		}
		if gy != d.Year() || gm != int(d.Month()) || gd != d.Day() {
			t.Fatalf("round-trip mismatch: %s -> %+v -> %04d-%02d-%02d",
				d.Format("2006-01-02"), eth, gy, gm, gd)
		}
	}
}
