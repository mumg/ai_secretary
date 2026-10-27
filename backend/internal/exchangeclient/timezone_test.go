package exchangeclient

import "testing"

func TestWindowsTimeZoneUsesCLDRAndAliases(t *testing.T) {
	for name, want := range map[string]string{"Europe/Moscow": "Russian Standard Time", "UTC": "UTC", "Etc/UTC": "UTC", "America/New_York": "Eastern Standard Time", "US/Eastern": "Eastern Standard Time", "Asia/Kolkata": "India Standard Time", "Australia/NSW": "AUS Eastern Standard Time"} {
		if got, ok := WindowsTimeZone(name); !ok || got != want {
			t.Errorf("%s: %q, %v; want %q", name, got, ok, want)
		}
	}
	if _, ok := WindowsTimeZone("Synthetic/Unknown"); ok {
		t.Fatal("unsupported zone silently accepted")
	}
}
