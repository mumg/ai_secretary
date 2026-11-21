package chat

const (
	maxToolRounds         = 24
	maxConsecutiveStalled = 3
)

// NeedsFinalAnswer reserves the next model round for a text-only result.
// Waiting for tools or the user does not consume a round.
func NeedsFinalAnswer(toolRounds, consecutiveStalled int) bool {
	return toolRounds >= maxToolRounds || consecutiveStalled >= maxConsecutiveStalled
}
