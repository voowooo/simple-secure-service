package avatars

// Default is used by the frontend when a user has not chosen an avatar yet.
const Default = "🙂"

// allowed is the complete server-side whitelist. A user may only store one of
// these exact strings. Anything else is rejected without explaining why.
var allowed = [...]string{
	"🙂",
	"😎",
	"🤓",
	"😺",
	"🐶",
	"🐱",
	"🐼",
	"🦊",
	"🐸",
	"🦄",
	"🐙",
	"🦋",
	"🌙",
	"⭐",
	"🔥",
	"🌈",
	"🍀",
	"🍕",
	"🎮",
	"🎧",
	"🚀",
	"💎",
	"🧠",
	"👾",
	"💿",
}

var allowedSet = func() map[string]struct{} {
	set := make(map[string]struct{}, len(allowed))
	for _, avatar := range allowed {
		set[avatar] = struct{}{}
	}
	return set
}()

// List returns a copy of the whitelist so callers cannot mutate it.
func List() []string {
	out := make([]string, len(allowed))
	copy(out, allowed[:])
	return out
}

// IsAllowed reports whether value is exactly one of the whitelisted avatars.
func IsAllowed(value string) bool {
	_, ok := allowedSet[value]
	return ok
}
