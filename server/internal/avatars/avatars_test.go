package avatars

import "testing"

func TestListIsACopy(t *testing.T) {
	first := List()
	if len(first) == 0 {
		t.Fatal("whitelist is empty")
	}

	original := first[0]
	first[0] = "changed"

	second := List()
	if second[0] != original {
		t.Fatalf("List() returned shared storage: got %q, want %q", second[0], original)
	}
}

func TestIsAllowed(t *testing.T) {
	if !IsAllowed(Default) {
		t.Fatalf("default avatar %q must be allowed", Default)
	}
	if !IsAllowed("🚀") {
		t.Fatal("rocket must be allowed")
	}
	if IsAllowed("💀") {
		t.Fatal("skull must not be allowed")
	}
	if IsAllowed("") {
		t.Fatal("empty value must not be allowed")
	}
	if IsAllowed("🙂🙂") {
		t.Fatal("two emoji must not be allowed")
	}
	if IsAllowed(" 🙂") {
		t.Fatal("value with a space must not be allowed")
	}
}

func TestWhitelistHasNoDuplicates(t *testing.T) {
	seen := make(map[string]struct{}, len(allowed))
	for _, avatar := range allowed {
		if _, exists := seen[avatar]; exists {
			t.Fatalf("duplicate avatar %q", avatar)
		}
		seen[avatar] = struct{}{}
	}
}
