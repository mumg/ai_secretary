package server

import (
	"regexp"
	"strings"
)

var statusOnlyMailPrefix = regexp.MustCompile(`(?i)^\s*(?:fyi\b|для\s+информации\b|на\s+данный\s+момент\s+задачи\s+следующие\s*:|текущие\s+задачи\s*:)`)
var explicitMailAssignment = regexp.MustCompile(`(?i)(?:^|[^\pL])(?:прошу|пожалуйста|поручаю|сделай|сделайте|выполни|выполните)(?:$|[^\pL])`)
var explicitDelegationEvidence = regexp.MustCompile(`(?i)(?:^|[^\pL])(?:прошу|пожалуйста|поручаю|попрошу|назначаю|сделай|сделайте|выполни|выполните|подготовь|подготовьте|обнови|обновите|отправь|отправьте|пришли|пришлите|поделись|поделитесь|проверь|проверьте|собери|соберите|возьми|возьмите|донеси|донесите|ответственным|ответственная|ответственный)(?:$|[^\pL])`)

// A new outgoing delegation needs evidence of an assignment in the author's
// current text. A reference to a colleague's earlier work is not an assignment.
func outgoingDelegationEvidence(event M, body, evidence string) bool {
	current := currentEmailText(event, body)
	return strings.Contains(clean(current), evidence) && explicitDelegationEvidence.MatchString(evidence)
}

// A status list or FYI forward describes work; bare infinitives in that list
// do not assign it to the recipient. A direct request in the sender's own text
// still permits creating a delegation.
func statusOnlyOutgoingMail(body string) bool {
	if !statusOnlyMailPrefix.MatchString(body) {
		return false
	}
	own := body
	for _, separator := range []string{"\nОт:", "\nFrom:", "\nС уважением,"} {
		if index := strings.Index(own, separator); index >= 0 {
			own = own[:index]
		}
	}
	return !explicitMailAssignment.MatchString(own)
}
