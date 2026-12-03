package cmd

import "github.com/spf13/cobra"

func init() {
	cobra.EnableCommandSorting = false

	registerCommands()
}

func registerCommands() {
	initOutputFlags()
	initClientFlags()
	initJSONFlag()

	rootCmd.AddCommand(
		loginCmd,
		logoutCmd,
		whoamiCmd,
		profilesCmd,
		workspaceCmd,
		initCmd,
		useCmd,
		linkCmd,
		statusCmd,
		pushCmd,
		selfUpdateCmd,
		deploymentsCmd,
		sitesCmd,
		gitMergeCmd,
		logsCmd,
		rollbackCmd,
		runCmd,
		envCmd,
		approveCmd,
		downCmd,
		upCmd,
		sessionsCmd,
		setupCmd,
		agentCmd,
	)
}
