package main

import (
	"fmt"
	"os"

	"gioui.org/app"
	"hyprland-settings/internal/config"
	"hyprland-settings/internal/ui"
)

func main() {
	cfg, err := config.LoadAny()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Warning: could not load a Hyprland config: %v\n", err)
		fmt.Fprintf(os.Stderr, "Starting with default configuration.\n")
		cfg = config.New()
	}

	go func() {
		if err := ui.Run(cfg); err != nil {
			fmt.Fprintf(os.Stderr, "Failed to run UI: %v\n", err)
			os.Exit(1)
		}
		os.Exit(0)
	}()

	app.Main()
}
