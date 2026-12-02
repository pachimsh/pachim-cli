package cmd

import (
	"github.com/fatih/color"
	"github.com/spf13/cobra"
)

var sitesCmd = &cobra.Command{
	Use:   "sites",
	Short: "List all your Pachim sites",
	RunE:  runSites,
}

func runSites(cmd *cobra.Command, args []string) error {
	creds, err := requireCredentials()
	if err != nil {
		return err
	}

	client := newCatalogAPIClient(creds)

	catalog, err := client.ListCatalog()
	if err != nil {
		return failAPI("Failed to fetch sites", err)
	}

	if jsonFlag {
		return printJSON(catalog)
	}

	entries := flattenCatalog(catalog)
	if len(entries) == 0 {
		color.Yellow("No sites found.")
		return nil
	}

	printCatalogTable(catalog, entries)

	return nil
}
