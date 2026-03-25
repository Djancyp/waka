package commands

import (
	"fmt"

	"github.com/spf13/cobra"
)

// versionCmd represents the version command
var versionCmd = &cobra.Command{
	Use:   "version",
	Short: "Show version information",
	Long:  `Display the version information of waka including build details.`,
	Run: func(cmd *cobra.Command, args []string) {
		fmt.Printf("🦅 waka version %s\n", version)
		fmt.Println("Built with Go and llama.cpp")
		fmt.Println()
		fmt.Println("Local AI-powered CLI agent")
		fmt.Println("Privacy-first • Offline-capable • Cost-free")
	},
}

func init() {
	rootCmd.AddCommand(versionCmd)
}
