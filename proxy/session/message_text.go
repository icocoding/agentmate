package session

// MaxMessageTextBytes is the UTF-8 byte limit of a user-authored message.
const MaxMessageTextBytes = 24_000

// IsMessageTextOperation identifies operations that accept a user-authored message.
func IsMessageTextOperation(method, decision string) bool {
	switch method {
	case "threads.create", "messages.send", "messages.steer":
		return true
	case "messages.queue":
		return decision == "edit"
	default:
		return false
	}
}
