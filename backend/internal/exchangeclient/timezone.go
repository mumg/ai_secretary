package exchangeclient

import (
	"embed"
	"encoding/xml"
	"strings"
)

// Unicode CLDR release 48; source URLs and license are retained with the data.
//
//go:embed cldr/windowsZones.xml cldr/timezone.xml
var timeZoneData embed.FS

var windowsTimeZones = func() map[string]string {
	var windows struct {
		Zones []struct {
			Windows string `xml:"other,attr"`
			IANA    string `xml:"type,attr"`
		} `xml:"windowsZones>mapTimezones>mapZone"`
	}
	data, err := timeZoneData.ReadFile("cldr/windowsZones.xml")
	if err != nil {
		panic(err)
	}
	if err = xml.Unmarshal(data, &windows); err != nil {
		panic(err)
	}
	result := map[string]string{}
	for _, zone := range windows.Zones {
		for _, name := range strings.Fields(zone.IANA) {
			result[name] = zone.Windows
		}
	}
	var aliases struct {
		Types []struct {
			Aliases string `xml:"alias,attr"`
		} `xml:"keyword>key>type"`
	}
	data, err = timeZoneData.ReadFile("cldr/timezone.xml")
	if err != nil {
		panic(err)
	}
	if err = xml.Unmarshal(data, &aliases); err != nil {
		panic(err)
	}
	for _, group := range aliases.Types {
		names := strings.Fields(group.Aliases)
		for _, name := range names {
			if target := result[name]; target != "" {
				for _, alias := range names {
					result[alias] = target
				}
				break
			}
		}
	}
	return result
}()

func WindowsTimeZone(iana string) (string, bool) {
	value, ok := windowsTimeZones[iana]
	return value, ok
}
