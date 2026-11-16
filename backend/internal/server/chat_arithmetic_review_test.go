package server

import "testing"

func TestChatFinalIntegerSumCannotPassWithWrongResult(t *testing.T) {
	for _, text := range []string{
		"731 + 1 189 + 2 080 = **3 000 руб.**",
		"325 + 675 + 1000 = 1999",
		"9007199254740993 + 2 = 9007199254740994",
	} {
		if chatIntegerSumProblem(text) == "" {
			t.Error("wrong explicit sum accepted", text)
		}
	}
	for _, text := range []string{
		"731 + 1\u202f189 + 2\u00a0080 = **4 000 руб.**",
		"325 + 675 + 1000 = 2000",
		"9007199254740993 + 2 = 9007199254740995",
		"Сроки: 13 и 17 дней. Код DEMO-12.",
		"1,5 + 2,5 = 4,0",
		"Цена 1.5 + 2.5 = 4.0",
		"2 * 3 + 4 = 10",
		"2**3 + 4 = 12",
	} {
		if problem := chatIntegerSumProblem(text); problem != "" {
			t.Error("valid or unsupported statement rejected", text, problem)
		}
	}
	// A permissive model review cannot override the deterministic failure.
	q := &request{}
	review := q.chatCompletionReview(nil, nil, nil, M{"answer": "731 + 1189 + 2080 = 3000", "completion": M{"status": "achieved"}}, nil, nil)
	if review["valid"] != false {
		t.Fatal("wrong result reached or passed model completion review", review)
	}
}
