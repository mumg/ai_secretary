package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"github.com/mumg/ai_secretary/windows/internal/support"
	"os"
	"os/signal"
	"runtime"
	"time"
)

var version = "development"

func run() int {
	relay := flag.String("relay", support.DefaultRelay, "HTTPS relay address")
	flag.Bool("allow-repairs", false, "Compatibility flag; every change still requires a separate local confirmation")
	offline := flag.Bool("offline", false, "Run a local content-free snapshot without remote access")
	showVersion := flag.Bool("version", false, "Print utility version")
	flag.Parse()
	if *showVersion {
		fmt.Println(version)
		return 0
	}
	if runtime.GOOS != "windows" {
		fmt.Fprintln(os.Stderr, "Утилита клиента предназначена для Windows.")
		return 1
	}
	if relaunched, err := support.EnsureAdministrator(); err != nil {
		fmt.Fprintln(os.Stderr, "Права администратора не предоставлены. Диагностика не запущена.")
		return 1
	} else if relaunched {
		return 0
	}
	root, data, logs, e := support.NativePaths()
	if e != nil {
		fmt.Fprintln(os.Stderr, "Не удалось определить локальные каталоги Windows.")
		return 1
	}
	audit, e := support.NewAudit(logs, os.Stdout)
	if e != nil {
		fmt.Fprintln(os.Stderr, "Не удалось открыть защищённый локальный журнал. Диагностика остановлена.")
		return 1
	}
	defer audit.Close()
	fmt.Printf("AI Secretary Support %s\nЖурнал: %s\n", version, audit.Path)
	fmt.Println("Все запросы и передаваемые диагносту ответы показаны открытым JSON в консоли и журнале. В сети они зашифрованы.")
	fmt.Println("Диагност получает технические показатели и очищенные записи журналов, включая URL. Тексты сообщений, названия чатов, участники, локальные пути и ключи не передаются.")
	if e = audit.Append("session_started", map[string]any{"protocol": support.Protocol, "repairs_allowed": false, "repair_confirmation_required": true, "elevated": true, "utility_version": version}); e != nil {
		return 1
	}
	host := support.NewLocalHost(root, data)
	engine := &support.Engine{Host: host, Audit: audit, ConfirmRepair: support.ConfirmLocalRepair}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	ctx, cancel := support.SessionContext(ctx)
	defer cancel()
	if *offline {
		command, _ := json.Marshal(support.Command{ID: 1, Tool: "snapshot"})
		r, e := engine.Execute(ctx, command)
		if e != nil {
			fmt.Fprintln(os.Stderr, "Локальная диагностика завершилась с ошибкой.")
			return 1
		}
		json.NewEncoder(os.Stdout).Encode(r)
		return 0
	}
	credentials := support.NewCredentials()
	transport, e := support.NewTransport(*relay, credentials, true, nil)
	if e != nil {
		fmt.Fprintln(os.Stderr, "Недопустимый адрес HTTPS сервиса поддержки.")
		return 1
	}
	if e = transport.Register(ctx, credentials); e != nil {
		audit.Append("connection_failed", support.Result{Status: "unavailable"})
		fmt.Fprintln(os.Stderr, "Сервис поддержки недоступен. Можно запустить утилиту с --offline.")
		return 1
	}
	defer func() {
		closeCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		transport.Close(closeCtx)
	}()
	if audit.Append("session_registered", map[string]any{"session_id": credentials.ID, "protocol": support.Protocol}) != nil {
		fmt.Fprintln(os.Stderr, "Ошибка записи аудита. Сессия остановлена.")
		return 1
	}
	fmt.Printf("\nКод доступа (действует не более 30 минут):\n%s\n\nПередайте код диагносту. Для немедленного отключения нажмите Ctrl+C.\n", credentials.Code())
	fmt.Println("Каждое изменение потребует отдельного подтверждения в локальном окне. Без подтверждения изменения запрещены.")
	e = support.RunDevice(ctx, transport, credentials, engine)
	closed := support.Result{Status: "ok"}
	if e != nil && ctx.Err() == nil {
		closed.Status = "failed"
	}
	audit.Append("session_closed", closed)
	if ctx.Err() != nil {
		return 0
	}
	if e != nil {
		fmt.Fprintln(os.Stderr, "Сессия завершена: соединение, аудит или проверка протокола недоступны.")
		return 1
	}
	return 0
}
func main() { os.Exit(run()) }
