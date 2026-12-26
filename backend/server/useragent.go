package server

import (
	"regexp"
	"strings"
)

// browsers and systems are looked for in this order: most browsers also name
// the ones they're made to look like ("Chrome … Safari … Edg").
var (
	browsers = [][2]string{
		{"Edg", "Edge"}, {"OPR/", "Opera"}, {"SamsungBrowser/", "Samsung Internet"}, {"FxiOS/", "Firefox"},
		{"Firefox/", "Firefox"}, {"CriOS/", "Chrome"}, {"GSA/", "Google app"}, {"DuckDuckGo/", "DuckDuckGo"},
		{"HeadlessChrome/", "Headless Chrome"}, {"Chrome/", "Chrome"}, {"Safari/", "Safari"},
	}
	systems = [][2]string{
		{"iPhone", "iPhone"}, {"iPad", "iPad"}, {"Android", "Android"}, {"CrOS", "Chromebook"},
		{"Windows", "Windows"}, {"Macintosh", "Mac"}, {"Linux", "Linux"},
	}
	botName = regexp.MustCompile(`(?i)[\w.-]*(?:bot|spider|crawler)\b`)
)

// deviceName turns a user agent into "Safari, iPhone", or for anything that
// isn't a browser, its own first word ("curl"). It's for reading: an iPad says
// it's a Mac, and anyone can claim to be anything.
func deviceName(ua string) string {
	if bot := botName.FindString(ua); bot != "" {
		return bot
	}
	first := func(names [][2]string) string {
		for _, n := range names {
			if strings.Contains(ua, n[0]) {
				return n[1]
			}
		}
		return ""
	}
	browser, system := first(browsers), first(systems)
	switch {
	case browser != "" && system != "":
		return browser + ", " + system
	case browser+system != "":
		return browser + system
	}
	name, _, _ := strings.Cut(ua, "/")
	name, _, _ = strings.Cut(name, " ")
	return name
}
