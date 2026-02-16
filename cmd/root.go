package cmd

import (
	"fmt"
	"os"
	"path"
	"runtime"

	"external-dns-volcdns-webhook/cmd/server"

	"github.com/sirupsen/logrus"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

var (
	logLevel = "info"

	rootCmd = &cobra.Command{
		Use: "external-dns-volcdns-webhook",
		PersistentPreRun: func(cmd *cobra.Command, args []string) {
			lev, err := logrus.ParseLevel(logLevel)
			if err != nil {
				fmt.Printf("Error parsing log level: %s\n", err)
				lev = logrus.InfoLevel
			}
			logrus.SetLevel(lev)
			logrus.SetFormatter(&logrus.TextFormatter{
				CallerPrettyfier: func(f *runtime.Frame) (string, string) {
					filename := path.Base(f.File)
					return f.Function, fmt.Sprintf("%s:%d", filename, f.Line)
				},
			})
			logrus.SetReportCaller(true)
		},
	}
)

func Execute() {
	err := rootCmd.Execute()
	if err != nil {
		os.Exit(1)
	}
}

func init() {
	rootCmd.PersistentFlags().StringVar(&logLevel, "log-level", logLevel, "log level")
	rootCmd.AddCommand(server.StartCmd)

	// Bind environment variables
	viper.SetEnvPrefix("VOLCENGINE") // Prefix for environment variables
	viper.MustBindEnv("access_key")
	viper.MustBindEnv("secret_key")
	viper.MustBindEnv("region")
	viper.MustBindEnv("sts_endpoint")
	viper.MustBindEnv("oidc_token_file")
	viper.MustBindEnv("oidc_role_trn")
	viper.MustBindEnv("domain_filter")
}
