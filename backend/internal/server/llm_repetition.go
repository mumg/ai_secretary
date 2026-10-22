package server

import "strings"

// Stop only long, exact, consecutive repeats. Normal lists and recurring JSON
// keys are not loops; whitespace and short boilerplate are insufficient.
func repeatingLLMOutput(text string) bool {
	const repeats = 8
	if len(text) < 4096 || len(strings.TrimSpace(text[len(text)-512:])) < 32 {
		return false
	}
	for width := 512; width <= min(4096, len(text)/repeats); width++ {
		tail := text[len(text)-width:]
		repeated := true
		for n := 2; n <= repeats; n++ {
			if text[len(text)-n*width:len(text)-(n-1)*width] != tail {
				repeated = false
				break
			}
		}
		if repeated {
			return true
		}
	}
	return false
}
