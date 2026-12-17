package profile

import (
	"net/url"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	MaxBioLength         = 100
	MaxDisplayNameLength = 40
)

var (
	trackIDPattern = regexp.MustCompile(`^[0-9A-Za-z]{22}$`)
	siPattern      = regexp.MustCompile(`^[0-9A-Za-z]{1,64}$`)
)

// NormalizeDisplayName validates the public display name. The name is chosen
// by the user and never derived from the email address, so registering a
// misleading email cannot change how a user appears to others. An empty name
// is allowed and means "use the neutral default".
func NormalizeDisplayName(value string) (string, bool) {
	value = strings.TrimSpace(value)
	if utf8.RuneCountInString(value) > MaxDisplayNameLength {
		return "", false
	}
	if strings.IndexFunc(value, unicode.IsControl) >= 0 {
		return "", false
	}
	return value, true
}

// NormalizeBio trims the description and enforces the 100-character limit.
// An empty description is valid. Control characters (including newlines) are
// rejected to match the database constraint.
func NormalizeBio(value string) (string, bool) {
	value = strings.TrimSpace(value)
	if utf8.RuneCountInString(value) > MaxBioLength {
		return "", false
	}
	if strings.IndexFunc(value, unicode.IsControl) >= 0 {
		return "", false
	}
	return value, true
}

// NormalizeSpotifyTrackURL accepts only a single Spotify track link:
//
//	https://open.spotify.com/track/<22-char id>
//	https://open.spotify.com/track/<22-char id>?si=<token>
//
// An empty string means "no link" and is valid. Anything else is rejected.
func NormalizeSpotifyTrackURL(value string) (string, bool) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", true
	}
	if len(value) > 256 {
		return "", false
	}

	parsed, err := url.Parse(value)
	if err != nil {
		return "", false
	}

	if parsed.Scheme != "https" {
		return "", false
	}
	if parsed.Host != "open.spotify.com" || parsed.Port() != "" {
		return "", false
	}
	if parsed.User != nil || parsed.Fragment != "" {
		return "", false
	}
	if !strings.HasPrefix(parsed.Path, "/track/") {
		return "", false
	}

	trackID := strings.TrimPrefix(parsed.Path, "/track/")
	if !trackIDPattern.MatchString(trackID) {
		return "", false
	}

	if parsed.RawQuery != "" {
		query, err := url.ParseQuery(parsed.RawQuery)
		if err != nil || len(query) != 1 {
			return "", false
		}

		siValues, ok := query["si"]
		if !ok || len(siValues) != 1 || !siPattern.MatchString(siValues[0]) {
			return "", false
		}
	}

	return value, true
}
