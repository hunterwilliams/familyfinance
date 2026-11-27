package tz

import "time"

// Location is Asia/Bangkok (UTC+7 year-round; same offset as Etc/GMT-7).
func Location() *time.Location {
	loc, err := time.LoadLocation("Asia/Bangkok")
	if err != nil {
		return time.FixedZone("UTC+7", 7*60*60)
	}
	return loc
}

func Now() time.Time {
	return time.Now().In(Location())
}

func Today() string {
	return Now().Format("2006-01-02")
}

func Month() string {
	return Now().Format("2006-01")
}
