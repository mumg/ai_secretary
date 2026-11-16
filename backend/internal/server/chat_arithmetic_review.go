package server

import (
	"fmt"
	"math/big"
	"regexp"
	"strings"
	"unicode"
)

var chatIntegerSum = regexp.MustCompile(`([0-9]+(?:\+[0-9]+)+)=(?:\*\*)?([0-9]+)`)

// Check explicit nonnegative integer sums exactly, independently of the LLM
// verifier. Other arithmetic and numbers without an equation stay with the
// ordinary source review; this is not a general formula or table evaluator.
func chatIntegerSumProblem(answer string) string {
	text := strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return -1
		}
		return r
	}, answer)
	for _, match := range chatIntegerSum.FindAllStringSubmatchIndex(text, -1) {
		start, end := match[0], match[1]
		// Never reinterpret a suffix of a decimal, negative or scientific
		// number as an integer. A sentence's final period is permitted.
		if start > 0 && strings.ContainsRune(".,-eE/^+", rune(text[start-1])) {
			continue
		}
		if start > 0 && text[start-1] == '*' && (start < 2 || text[start-2] != '*' || (start > 2 && text[start-3] >= '0' && text[start-3] <= '9')) {
			continue
		}
		if end < len(text) && (text[end] == 'e' || text[end] == 'E' || ((text[end] == '.' || text[end] == ',') && end+1 < len(text) && text[end+1] >= '0' && text[end+1] <= '9')) {
			continue
		}
		expression, claimed := text[match[2]:match[3]], text[match[4]:match[5]]
		if len(expression) > 8000 || len(claimed) > 8000 {
			continue
		}
		sum := new(big.Int)
		for _, operand := range strings.Split(expression, "+") {
			n, _ := new(big.Int).SetString(operand, 10)
			sum.Add(sum, n)
		}
		actual, _ := new(big.Int).SetString(claimed, 10)
		if sum.Cmp(actual) != 0 {
			return fmt.Sprintf("В итоговом ответе неверная сумма: %s=%s. Точное сложение этих слагаемых даёт %s. Исправь итог, сохрани исходные данные и проверь согласованность ответа.", expression, claimed, sum.String())
		}
	}
	return ""
}
