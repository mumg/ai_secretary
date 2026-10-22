//go:build windows

package main

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"unsafe"

	"github.com/mumg/ai_secretary/windows/internal/cleaner"
	"github.com/mumg/ai_secretary/windows/internal/i18n"
	"github.com/mumg/ai_secretary/windows/internal/setup"
	"golang.org/x/sys/windows"
)

func showMessage(text string, confirm bool) bool {
	flags := uintptr(0x40 | 0x10000)
	if confirm {
		flags = 0x24 | 0x100 | 0x10000
	}
	body := windows.StringToUTF16Ptr(text)
	title := windows.StringToUTF16Ptr(i18n.Tr("Удаление AI Secretary с сохранением данных"))
	result, _, _ := windows.NewLazySystemDLL("user32.dll").NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(body)), uintptr(unsafe.Pointer(title)), flags)
	return result == 6
}
func execute(o options, args []string) error {
	if !windows.GetCurrentProcessToken().IsElevated() {
		if o.Yes || o.DryRun {
			return errors.New(i18n.Tr("Запустите cleaner от имени администратора."))
		}
		self, err := os.Executable()
		if err != nil {
			return err
		}
		err = windows.ShellExecute(0, windows.StringToUTF16Ptr("runas"), windows.StringToUTF16Ptr(self), windows.StringToUTF16Ptr(setup.CommandLine(args...)), nil, 1)
		if errors.Is(err, windows.ERROR_CANCELLED) {
			return nil
		}
		return err
	}
	mutex, err := windows.CreateMutex(nil, false, windows.StringToUTF16Ptr("AISecretarySetup"))
	if mutex != 0 {
		defer windows.CloseHandle(mutex)
	}
	if errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		return errors.New(i18n.Tr("Другой установщик или cleaner уже запущен."))
	}
	if err != nil {
		return err
	}
	inv, err := cleaner.NativeInventory()
	if err != nil {
		return err
	}
	plan, err := cleaner.MakePlan(inv, o.Options)
	if err != nil {
		return err
	}
	if o.DryRun {
		return printPlan(plan)
	}
	if plan == nil {
		message := i18n.Tr("Установка AI Secretary не найдена. Данные не изменены.")
		fmt.Println(message)
		if !o.Yes {
			showMessage(message, false)
		}
		return nil
	}
	if !o.Yes && !showMessage(fmt.Sprintf(i18n.Tr("Удалить установленную программу AI Secretary?\n\nПапка программы: %s\n\nДанные остаются:\n%s\n\nСлужбы будут остановлены. Повреждённый деинсталлятор запускаться не будет."), plan.Root, strings.Join(plan.Data, "\n")), true) {
		return nil
	}
	fmt.Println(i18n.Tr("Закрываем интерфейс и останавливаем службы…"))
	for _, service := range plan.Services {
		fmt.Println(service.Name)
	}
	if err := cleaner.Apply(plan, cleaner.NativeHost{}); err != nil {
		return err
	}
	message := fmt.Sprintf(i18n.Tr("Программа удалена. Данные сохранены:\n%s\n\nТеперь можно запустить установщик AI Secretary снова."), strings.Join(append(plan.Data, plan.Preserved...), "\n"))
	fmt.Println(message)
	if !o.Yes {
		showMessage(message, false)
	}
	return nil
}
