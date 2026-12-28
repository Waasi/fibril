package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"

	"github.com/waasi/fibril/pkgs/conventions"
	"github.com/waasi/fibril/pkgs/generator/project"
	"github.com/waasi/fibril/pkgs/models"
)

const describeTimeout = 15 * time.Second

func newRoutesCommand() *cobra.Command {
	var asJSON bool
	command := &cobra.Command{
		Use:   "routes",
		Short: "List every route the app serves",
		Args:  cobra.NoArgs,
		RunE: func(command *cobra.Command, _ []string) error {
			found, err := project.Find(".")
			if err != nil {
				return err
			}
			routes, err := readRoutes(command, found.Root)
			if err != nil {
				return err
			}
			if asJSON {
				encoder := json.NewEncoder(command.OutOrStdout())
				encoder.SetIndent("", "  ")
				return encoder.Encode(routes)
			}
			return printRoutes(command, routes)
		},
	}
	command.Flags().BoolVar(&asJSON, "json", false, "print JSON")
	return command
}

func readRoutes(command *cobra.Command, root string) (routes []models.RouteInfo, err error) {
	folder, err := os.MkdirTemp("", "fibril-routes")
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(folder)) }()
	server, output := filepath.Join(folder, "server"), filepath.Join(folder, "routes.json")
	runner := runnerFor(command, root)
	runner.Stdout = runner.Stderr
	if err := runner.Run(command.Context(), "go", "build", "-o", server, "./cmd/server"); err != nil {
		return nil, fmt.Errorf("build ./cmd/server: %w", err)
	}
	ctx, cancel := context.WithTimeout(command.Context(), describeTimeout)
	defer cancel()
	runner.Environment = []string{conventions.RoutesFileVariable + "=" + output}
	if err := runner.Run(ctx, server); err != nil {
		return nil, fmt.Errorf("read routes from ./cmd/server: %w", err)
	}
	content, err := os.ReadFile(output)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, errors.New("cmd/server listed no routes: start the app with conventions.Serve")
	}
	if err != nil {
		return nil, err
	}
	return routes, json.Unmarshal(content, &routes)
}

func printRoutes(command *cobra.Command, routes []models.RouteInfo) error {
	table := tabwriter.NewWriter(command.OutOrStdout(), 0, 0, 2, ' ', 0)
	_, _ = fmt.Fprintln(table, "METHOD\tPATH\tHANDLER\tMIDDLEWARES")
	for _, route := range routes {
		_, _ = fmt.Fprintf(table, "%s\t%s\t%s\t%s\n", route.Method, route.Path, route.Handler, strings.Join(route.Middlewares, ", "))
	}
	return table.Flush()
}
