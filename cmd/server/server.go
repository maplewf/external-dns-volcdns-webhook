package server

import (
	"context"
	"fmt"
	"os/signal"
	"syscall"
	"time"

	"external-dns-volcdns-webhook/pkg/volcengine"

	log "github.com/sirupsen/logrus"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
	"sigs.k8s.io/external-dns/provider/webhook/api"
)

// Initialize the start command
var (
	StartCmd = &cobra.Command{
		Use:   "start",
		Short: "Start the webhook server",
		Run: func(cmd *cobra.Command, args []string) {
			startServer()
		},
	}

	readTimeOut  int
	writeTimeOut int
)

func init() {
	// Bind flags to the start command
	StartCmd.Flags().Int("port", 8888, "Port to listen on")
	StartCmd.Flags().IntVarP(&readTimeOut, "read_timeout", "", 60, "Read timeout in seconds")
	StartCmd.Flags().IntVarP(&writeTimeOut, "write_timeout", "", 60, "Write timeout in seconds")

	// Bind flags to Viper
	err := viper.BindPFlag("port", StartCmd.Flags().Lookup("port"))
	if err != nil {
		log.Fatalf("failed to bind flags: %v", err)
	}
}

func startServer() {
	// Read the configuration file
	if err := viper.ReadInConfig(); err != nil {
		log.Infof("No configuration file found: %v\n", err)
	}
	// Read configuration values
	port := viper.GetInt("port")
	accessKey := viper.GetString("access_key")
	secretKey := viper.GetString("secret_key")
	regionID := viper.GetString("region")
	stsEndpoint := viper.GetString("sts_endpoint")
	oidcTokenFile := viper.GetString("oidc_token_file")
	oidcRoleTrn := viper.GetString("oidc_role_trn")
	domainFilter := viper.GetString("domain_filter")

	// Print debug logs if enabled
	log.Debugf("Starting server with configuration: port=%d, access_key=%s, secret_key=%s, region=%s, oidc_token_file=%s, oidc_role_trn=%s \n",
		port, volcengine.MaskSecret(accessKey), volcengine.MaskSecret(secretKey), regionID, oidcTokenFile, oidcRoleTrn)

	options := []volcengine.Option{
		volcengine.WithRegion(regionID),
	}
	if accessKey != "" && secretKey != "" {
		log.Infof("Using static credentials with access_key=%s and secret_key=%s\n", volcengine.MaskSecret(accessKey), volcengine.MaskSecret(secretKey))
		options = append(options, volcengine.WithStaticCredentials(accessKey, secretKey))
	} else if oidcTokenFile != "" && oidcRoleTrn != "" {
		log.Infof("Using oidc token file with oidcTokenFile=%s oidc_role_trn=%s \n", oidcTokenFile, oidcRoleTrn)
		options = append(options, volcengine.WithOIDCCredentials(stsEndpoint, oidcRoleTrn, oidcTokenFile))
	} else {
		// Default to env or whatever SDK finds if nothing provided?
		// Or panic? Reference panics.
		// panic("aksk or oidc token file is required")
		// Actually SDK can load from env vars VOLCENGINE_ACCESS_KEY etc.
		// But let's follow reference strictness or maybe allow SDK defaults.
		// I'll leave it as is, but maybe not panic if not provided, just try SDK default.
		// But for now, stick to explicit config or env.
	}
	
	if domainFilter != "" {
		log.Infof("Using domain_filter=%s\n", domainFilter)
		options = append(options, volcengine.WithDomainFilter(domainFilter))
	}

	provider, err := volcengine.NewVolcengineProvider(options)
	if err != nil {
		panic(err)
	}

	ctx, stop := signal.NotifyContext(context.Background(),
		syscall.SIGTERM, // Normal termination signal
		syscall.SIGINT,  // Ctrl+C interrupt
	)
	defer stop()

	startedChan := make(chan struct{})
	go api.StartHTTPApi(
		provider, startedChan,
		time.Duration(readTimeOut)*time.Second,
		time.Duration(writeTimeOut)*time.Second,
		fmt.Sprintf("0.0.0.0:%d", port),
	)

	// Wait for the HTTP server to start and then set the healthy and ready flags
	<-startedChan
	log.Infof("Listening on port %d...\n", port)

	<-ctx.Done()
	log.Infof("Shutting down...\n")
}
