package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"

	windowsassets "github.com/mumg/ai_secretary/windows"
	"github.com/mumg/ai_secretary/windows/internal/cleaner"
	"github.com/mumg/ai_secretary/windows/internal/i18n"
)

var version = "dev"

type options struct {
	cleaner.Options
	Yes, DryRun bool
}

func main() {
	interactive := true
	for _, arg := range os.Args[1:] {
		if arg == "--yes" || arg == "--dry-run" || arg == "--version" || arg == "--help" || arg == "-h" {
			interactive = false
		}
	}
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		if interactive {
			showMessage(fmt.Sprintf(i18n.Tr("Удаление не завершено. Данные не удалялись.\n\n%s\n\nЗакройте приложение и повторите запуск cleaner."), err), false)
		}
		os.Exit(1)
	}
}
func run(args []string) error {
	f := flag.NewFlagSet("AI Secretary Cleaner", flag.ContinueOnError)
	o := options{}
	f.StringVar(&o.Root, "root", "", "installation directory (auto-detected by default)")
	f.StringVar(&o.Data, "data", "", "additional persistent data directory to preserve")
	f.BoolVar(&o.Yes, "yes", false, "explicitly confirm removal without dialogs (administrator required)")
	f.BoolVar(&o.DryRun, "dry-run", false, "print the removal plan as JSON without changing anything")
	language := f.String("language", "", "interface language: ru, en, zh")
	showLicenses := f.Bool("licenses", false, "print bundled third-party licenses")
	showVersion := f.Bool("version", false, "print cleaner build version")
	if err := f.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return nil
		}
		return err
	}
	if f.NArg() != 0 {
		return fmt.Errorf("unexpected arguments: %s", strings.Join(f.Args(), " "))
	}
	if *showLicenses {
		for _, path := range []string{"third_party/Go-LICENSE", "third_party/golang.org_x_sys/LICENSE", "third_party/golang.org_x_crypto/LICENSE", "third_party/software.sslmate.com_src_go-pkcs12/LICENSE"} {
			data, err := windowsassets.LicenseFiles.ReadFile(path)
			if err != nil {
				return err
			}
			fmt.Printf("%s\n%s\n", path, data)
		}
		return nil
	}
	if *showVersion {
		fmt.Println(version)
		return nil
	}
	if *language != "" {
		i18n.Set(*language)
	}
	return execute(o, args)
}
func printPlan(plan *cleaner.Plan) error {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(plan)
}
