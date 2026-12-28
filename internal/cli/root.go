package cli

import (
	"fmt"
	"os"

	"github.com/cassianobraz/tradutray/internal/config"
	"github.com/cassianobraz/tradutray/internal/desktop"
	"github.com/spf13/cobra"
)

func Execute() error {
	root := &cobra.Command{
		Use:           "tradutray",
		Short:         "A small English and Portuguese translator in the Windows system tray",
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(_ *cobra.Command, _ []string) error {
			return runApp(false)
		},
	}
	root.AddCommand(newRunCommand(), newStartupCommand())
	return root.Execute()
}

func newRunCommand() *cobra.Command {
	var startHidden bool
	command := &cobra.Command{
		Use:   "run",
		Short: "Run TraduTray in the system tray",
		RunE: func(_ *cobra.Command, _ []string) error {
			return runApp(startHidden)
		},
	}
	command.Flags().BoolVar(&startHidden, "background", false, "Start hidden in the notification area")
	return command
}

func runApp(startHidden bool) error {
	return desktop.Run(config.Load(), startHidden)
}

func newStartupCommand() *cobra.Command {
	command := &cobra.Command{Use: "startup", Short: "Manage starting TraduTray with Windows"}
	command.AddCommand(&cobra.Command{
		Use:   "enable",
		Short: "Start TraduTray when the current Windows user signs in",
		RunE: func(_ *cobra.Command, _ []string) error {
			executable, err := os.Executable()
			if err != nil {
				return fmt.Errorf("find application executable: %w", err)
			}
			return enableStartup(executable)
		},
	})
	command.AddCommand(&cobra.Command{
		Use:   "disable",
		Short: "Remove TraduTray from Windows startup",
		RunE:  func(_ *cobra.Command, _ []string) error { return disableStartup() },
	})
	return command
}
