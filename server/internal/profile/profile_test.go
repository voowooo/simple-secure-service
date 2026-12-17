package profile

import (
	"strings"
	"testing"
)

const validTrack = "https://open.spotify.com/track/14rFTLv2L9tZ0CdOIiMX6F?si=849329e6551f4c54"

func TestNormalizeBio(t *testing.T) {
	valid := []string{"", "  Привет  ", strings.Repeat("я", MaxBioLength)}
	for _, input := range valid {
		if _, ok := NormalizeBio(input); !ok {
			t.Fatalf("bio %q was rejected, want valid", input)
		}
	}

	normalized, ok := NormalizeBio("  Привет  ")
	if !ok || normalized != "Привет" {
		t.Fatalf("normalized bio = %q, %v", normalized, ok)
	}

	invalid := []string{
		strings.Repeat("я", MaxBioLength+1),
		"строка\nс переносом",
		"таб\tвнутри",
	}
	for _, input := range invalid {
		if _, ok := NormalizeBio(input); ok {
			t.Fatalf("bio %q was accepted, want rejection", input)
		}
	}
}

func TestNormalizeDisplayName(t *testing.T) {
	valid := []string{"", "  Алиса  ", strings.Repeat("я", MaxDisplayNameLength)}
	for _, input := range valid {
		if _, ok := NormalizeDisplayName(input); !ok {
			t.Fatalf("name %q was rejected, want valid", input)
		}
	}

	normalized, ok := NormalizeDisplayName("  Алиса  ")
	if !ok || normalized != "Алиса" {
		t.Fatalf("normalized name = %q, %v", normalized, ok)
	}

	invalid := []string{
		strings.Repeat("я", MaxDisplayNameLength+1),
		"строка\nс переносом",
		"таб\tвнутри",
	}
	for _, input := range invalid {
		if _, ok := NormalizeDisplayName(input); ok {
			t.Fatalf("name %q was accepted, want rejection", input)
		}
	}
}

func TestNormalizeSpotifyTrackURL(t *testing.T) {
	valid := []string{
		"",
		validTrack,
		"https://open.spotify.com/track/14rFTLv2L9tZ0CdOIiMX6F",
	}
	for _, input := range valid {
		if _, ok := NormalizeSpotifyTrackURL(input); !ok {
			t.Fatalf("link %q was rejected, want valid", input)
		}
	}

	normalized, ok := NormalizeSpotifyTrackURL("  " + validTrack + "  ")
	if !ok || normalized != validTrack {
		t.Fatalf("normalized link = %q, %v", normalized, ok)
	}

	invalid := []string{
		"http://open.spotify.com/track/14rFTLv2L9tZ0CdOIiMX6F",
		"https://open.spotify.com/album/14rFTLv2L9tZ0CdOIiMX6F",
		"https://open.spotify.com/playlist/14rFTLv2L9tZ0CdOIiMX6F",
		"https://open.spotify.com/track/short",
		"https://open.spotify.com/track/14rFTLv2L9tZ0CdOIiMX6F/extra",
		"https://open.spotify.com/track/14rFTLv2L9tZ0CdOIiMX6F?si=abc&si=def",
		"https://open.spotify.com/track/14rFTLv2L9tZ0CdOIiMX6F?utm_source=copy-link",
		"https://open.spotify.com/track/14rFTLv2L9tZ0CdOIiMX6F#fragment",
		"https://example.com/track/14rFTLv2L9tZ0CdOIiMX6F",
		"https://open.spotify.com.evil.example/track/14rFTLv2L9tZ0CdOIiMX6F",
		"https://user:pass@open.spotify.com/track/14rFTLv2L9tZ0CdOIiMX6F",
	}
	for _, input := range invalid {
		if _, ok := NormalizeSpotifyTrackURL(input); ok {
			t.Fatalf("link %q was accepted, want rejection", input)
		}
	}
}
