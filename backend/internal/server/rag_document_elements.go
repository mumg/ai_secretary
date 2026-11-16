package server

import "strings"

// The objects of a document come from the model's first answer (guided by the
// selected skill), never from server rules for one format. The server only
// splits uncovered objects into portions and checks that every object ID
// reached a card.
const knowledgeElementPortion = 10

func knowledgeElementPortions(elements []string) [][]string {
	portions := [][]string{}
	for start := 0; start < len(elements); start += knowledgeElementPortion {
		portions = append(portions, elements[start:min(start+knowledgeElementPortion, len(elements))])
	}
	return portions
}

func knowledgeUncoveredElements(elements []string, notes []M) []string {
	var text strings.Builder
	for _, note := range notes {
		text.WriteString(str(note, "key") + "\n" + str(note, "title") + "\n" + str(note, "content") + "\n")
	}
	all := text.String()
	missing := []string{}
	for _, id := range elements {
		if !strings.Contains(all, id) {
			missing = append(missing, id)
		}
	}
	return missing
}
