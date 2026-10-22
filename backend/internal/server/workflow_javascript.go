package server

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/dop251/goja"
)

func workflowScriptSource(code string) string {
	return `(function(context,envelope){"use strict";` + "\n" + code + "\n" + `})`
}
func validateWorkflowScript(code string) {
	if strings.TrimSpace(code) == "" || len(code) > 65536 {
		fail(422, "Укажите JavaScript-код размером до 64 КиБ")
	}
	if _, err := goja.Compile("workflow.js", workflowScriptSource(code), true); err != nil {
		fail(422, "Ошибка синтаксиса JavaScript: "+bounded(err.Error(), 500))
	}
}
func workflowJavaScript(ctx context.Context, n workflowNode, env M) M {
	code := str(n.Parameters, "code")
	validateWorkflowScript(code)
	input := workflowJSON(env)
	if len(input) > 8<<20 {
		fail(422, "Вход JavaScript превышает 8 МиБ")
	}
	timeout := int(num(n.Parameters, "timeout_ms"))
	if timeout == 0 {
		timeout = 500
	}
	if timeout < 10 || timeout > 2000 {
		fail(422, "Время JavaScript должно быть от 10 до 2000 мс")
	}
	vm := goja.New()
	vm.SetMaxCallStackSize(128)
	timer := time.AfterFunc(time.Duration(timeout)*time.Millisecond, func() { vm.Interrupt("Превышено время JavaScript") })
	defer timer.Stop()
	stop := context.AfterFunc(ctx, func() { vm.Interrupt("Выполнение JavaScript отменено") })
	defer stop()
	// JSON text, rather than Go maps/functions, is the only host value supplied.
	check(vm.Set("__inputJSON", string(input)))
	result, err := vm.RunString(`(function(){"use strict";
 const envelope=JSON.parse(__inputJSON);delete globalThis.__inputJSON;
 const context=envelope.context;
 const result=(` + workflowScriptSource(code) + `)(context,envelope);
 const output=result===undefined?context:result;
 if(output===null||typeof output!=="object"||Array.isArray(output)||typeof output.then==="function")throw Error("Верните JSON-объект context; асинхронные функции не поддерживаются");
 return JSON.stringify(output);
 })()`)
	if err != nil {
		fail(422, "Ошибка JavaScript: "+bounded(err.Error(), 600))
	}
	serialized := result.String()
	if len(serialized) > 8<<20 {
		fail(422, "Результат JavaScript превышает 8 МиБ")
	}
	var value M
	if json.Unmarshal([]byte(serialized), &value) != nil || value == nil {
		fail(422, "JavaScript должен вернуть JSON-объект context")
	}
	return value
}
