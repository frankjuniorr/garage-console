// Command gcon is the terminal interface of Garage Console.
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"garage-console/cli/internal/client"
	"garage-console/cli/internal/tui"
)

var version = "dev"

const usage = `gcon — Garage Console no terminal

Uso:
  gcon             abre a interface (pede o login na primeira vez)
  gcon logout      apaga a sessão salva
  gcon version     mostra a versão
  gcon help        mostra esta ajuda

A sessão fica em ~/.config/garage-console/config.json (ou $GCON_CONFIG).`

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, lipgloss.NewStyle().Foreground(lipgloss.Color("#FF9B9B")).Render("erro:"), err)
		os.Exit(1)
	}
}

func run(args []string) error {
	command := ""
	if len(args) > 0 {
		command = args[0]
	}
	switch command {
	case "version", "--version", "-v":
		fmt.Println("gcon", version)
		return nil
	case "help", "--help", "-h":
		fmt.Println(usage)
		return nil
	case "logout":
		cfg, err := client.LoadConfig()
		if err != nil {
			return err
		}
		cfg.Token = ""
		return cfg.Save()
	case "":
	default:
		return fmt.Errorf("comando desconhecido %q (veja gcon help)", command)
	}
	cfg, err := client.LoadConfig()
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM)
	defer stop()
	_, err = tea.NewProgram(tui.New(ctx, cfg), tea.WithContext(ctx)).Run()
	return err
}
