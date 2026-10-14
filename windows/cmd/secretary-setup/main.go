package main

import (
	"errors"
	"flag"
	"fmt"
	"github.com/mumg/ai_secretary/windows/internal/i18n"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/mumg/ai_secretary/windows/internal/setup"
)

var version = "dev"

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, i18n.Tr("Ошибка установки:"), err)
		os.Exit(1)
	}
}
func run(args []string) error {
	if len(args) == 0 {
		return errors.New(i18n.Tr("ожидается configure, prepare, remove, export-client, check-runtime или version"))
	}
	command := args[0]
	if command == "version" {
		fmt.Println(version)
		return nil
	}
	switch command {
	case "configure", "prepare", "remove", "export-client", "check-runtime":
	default:
		return errors.New(i18n.Tr("неизвестная команда"))
	}
	f := flag.NewFlagSet(command, flag.ContinueOnError)
	language := f.String("language", "", "interface language: ru, en, zh")
	root := f.String("root", "", "program directory")
	data := f.String("data", "", "persistent data directory")
	target := f.String("target-version", version, "target release")
	output := f.String("output", "", "client certificate export directory")
	pluginList := f.String("plugin-list", "", "newline-delimited staged plugin packages")
	o := setup.DefaultOptions()
	f.IntVar(&o.EmbeddingPort, "embedding-port", o.EmbeddingPort, "embedding service port")
	f.IntVar(&o.APIPort, "api-port", o.APIPort, "API port")
	f.IntVar(&o.ParserPort, "parser-port", o.ParserPort, "parser port")
	f.IntVar(&o.DatabasePort, "database-port", o.DatabasePort, "database port")
	f.StringVar(&o.PublicHost, "public-host", "", "HTTPS hostname")
	f.StringVar(&o.LLMURL, "llm-url", o.LLMURL, "model API URL")
	if err := f.Parse(args[1:]); err != nil {
		return err
	}
	if *language != "" {
		i18n.Set(*language)
	}
	if f.NArg() != 0 || *root == "" {
		return errors.New(i18n.Tr("нужен --root и корректные параметры"))
	}
	if *pluginList != "" {
		if command != "configure" {
			return errors.New("--plugin-list is only valid for configure")
		}
		files, err := setup.LoadPluginList(*pluginList)
		if err != nil {
			return err
		}
		o.PluginFiles = files
	}
	if runtime.GOOS != "windows" {
		return errors.New(i18n.Tr("установочный помощник запускается только на Windows"))
	}
	program, err := filepath.Abs(*root)
	if err != nil {
		return err
	}
	if command == "check-runtime" {
		e := setup.New(program, "")
		e.Log = os.Stdout
		return e.CheckRuntime()
	}
	if err := setup.RequireAdministrator(); err != nil {
		return err
	}
	if *data == "" {
		return errors.New(i18n.Tr("нужен --data"))
	}
	persistent, err := filepath.Abs(*data)
	if err != nil {
		return err
	}
	for _, pair := range [][2]string{{program, persistent}, {persistent, program}} {
		rel, err := filepath.Rel(strings.ToLower(pair[0]), strings.ToLower(pair[1]))
		if err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return errors.New(i18n.Tr("каталоги программы и данных не должны пересекаться"))
		}
	}
	e := setup.New(program, persistent)
	if err := e.SecureDirectory(); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(persistent, "logs"), 0700); err != nil {
		return err
	}
	log, err := os.OpenFile(filepath.Join(persistent, "logs", "installer.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer log.Close()
	e.Log = log
	fmt.Fprintln(log, time.Now().UTC().Format(time.RFC3339), command, "version", version)
	switch command {
	case "configure":
		err = e.Configure(o)
	case "prepare":
		err = e.Prepare(*target)
	case "remove":
		err = e.Remove()
	case "export-client":
		err = e.ExportClient(*output)
	}
	if err != nil {
		fmt.Fprintln(log, i18n.Tr("Ошибка установки:"), err)
		fmt.Fprintln(log, i18n.Tr("Данные сохранены в"), persistent)
		return err
	}
	return log.Sync()
}
