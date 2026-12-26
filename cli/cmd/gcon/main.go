// Command gcon is the terminal interface of Garage Console.
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"runtime/debug"
	"syscall"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	"garage-console/cli/internal/client"
	"garage-console/cli/internal/tui"
)

// Set by the release build (-ldflags -X).
var (
	version = "dev"
	commit  = ""
	date    = ""
)

func main() {
	if err := newRoot().Execute(); err != nil {
		fmt.Fprintln(os.Stderr, lipgloss.NewStyle().Foreground(lipgloss.Color("#FF9B9B")).Render("erro:"), err)
		os.Exit(1)
	}
}

// buildInfo falls back to what Go records about the git checkout on local builds.
func buildInfo() tui.Build {
	b := tui.Build{Version: version, Commit: commit, Date: date}
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, s := range info.Settings {
			switch {
			case s.Key == "vcs.revision" && b.Commit == "":
				b.Commit = s.Value
			case s.Key == "vcs.time" && b.Date == "":
				b.Date = s.Value
			}
		}
	}
	return b
}

func newRoot() *cobra.Command {
	v := viper.New()
	v.SetEnvPrefix("GCON")
	v.AutomaticEnv()

	root := &cobra.Command{
		Use:   "gcon",
		Short: "Garage Console no terminal",
		Long: `gcon — Garage Console no terminal

Sem subcomando, abre a interface (pede o login na primeira vez).
A sessão fica em ~/.config/garage-console/config.json; --config e $GCON_CONFIG mudam o arquivo,
--url e $GCON_URL o endereço do console.`,
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) > 0 {
				return fmt.Errorf("comando desconhecido %q (veja gcon help)", args[0])
			}
			return nil
		},
		SilenceUsage:  true,
		SilenceErrors: true,
		Version:       version,
		PersistentPreRunE: func(*cobra.Command, []string) error {
			// The client saves the session to the same file it was read from.
			if path := v.GetString("config"); path != "" {
				return os.Setenv("GCON_CONFIG", path)
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, err := loadConfig(v)
			if err != nil {
				return err
			}
			ctx, stop := signal.NotifyContext(cmd.Context(), syscall.SIGTERM)
			defer stop()
			_, err = tea.NewProgram(tui.New(ctx, cfg, buildInfo()), tea.WithContext(ctx)).Run()
			return err
		},
	}
	root.SetContext(context.Background())
	root.SetVersionTemplate("gcon {{.Version}}\n")
	root.PersistentFlags().String("config", "", "arquivo da sessão")
	root.Flags().String("url", "", "endereço do console, ex.: https://garage.exemplo")
	cobra.CheckErr(v.BindPFlag("config", root.PersistentFlags().Lookup("config")))
	cobra.CheckErr(v.BindPFlag("url", root.Flags().Lookup("url")))

	root.AddCommand(
		&cobra.Command{
			Use:   "logout",
			Short: "apaga a sessão salva",
			Args:  cobra.NoArgs,
			RunE: func(*cobra.Command, []string) error {
				cfg, err := client.LoadConfig()
				if err != nil {
					return err
				}
				cfg.Token = ""
				return cfg.Save()
			},
		},
		&cobra.Command{
			Use:   "version",
			Short: "mostra a versão",
			Args:  cobra.NoArgs,
			Run: func(cmd *cobra.Command, _ []string) {
				fmt.Fprintln(cmd.OutOrStdout(), "gcon", version)
			},
		},
	)
	translate(root)
	return root
}

const usageTemplate = `Uso:
  {{.UseLine}}{{if .HasAvailableSubCommands}}
  {{.CommandPath}} [comando]

Comandos:{{range .Commands}}{{if (or .IsAvailableCommand (eq .Name "help"))}}
  {{rpad .Name .NamePadding }} {{.Short}}{{end}}{{end}}{{end}}{{if .HasAvailableLocalFlags}}

Opções:
{{.LocalFlags.FlagUsages | trimTrailingWhitespaces}}{{end}}{{if .HasAvailableInheritedFlags}}

Opções globais:
{{.InheritedFlags.FlagUsages | trimTrailingWhitespaces}}{{end}}
`

// translate replaces the English texts cobra generates.
func translate(root *cobra.Command) {
	root.SetUsageTemplate(usageTemplate)
	root.SetHelpCommand(&cobra.Command{
		Use:   "help [comando]",
		Short: "mostra a ajuda",
		RunE: func(cmd *cobra.Command, args []string) error {
			target, _, err := cmd.Root().Find(args)
			if err != nil {
				return err
			}
			return target.Help()
		},
	})
	root.InitDefaultCompletionCmd()
	for _, c := range append(root.Commands(), root) {
		if c.Name() == "completion" {
			c.Short = "gera o autocompletar do shell"
		}
		c.Flags().BoolP("help", "h", false, "mostra a ajuda")
	}
	root.Flags().BoolP("version", "v", false, "mostra a versão")
}

// loadConfig is the saved session, with the address overridden by --url or $GCON_URL.
func loadConfig(v *viper.Viper) (client.Config, error) {
	cfg, err := client.LoadConfig()
	if err != nil {
		return cfg, err
	}
	if url := v.GetString("url"); url != "" && url != cfg.URL {
		cfg.URL, cfg.Token = url, "" // a session is never sent to another address
	}
	return cfg, nil
}
