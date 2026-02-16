package volcengine

import (
	"strings"

	"github.com/volcengine/volcengine-go-sdk/volcengine/credentials"
)

const defaultStsEndpoint = "sts.volcengineapi.com"

func WithStaticCredentials(accessKey, secretKey string) Option {
	return func(c *Config) {
		c.Credentials = credentials.NewStaticCredentials(accessKey, secretKey, "")
	}
}

func WithOIDCCredentials(stsEndpoint, oidcRoleTrn, oidcTokenFilePath string) Option {
	if stsEndpoint == "" {
		stsEndpoint = defaultStsEndpoint
	}
	return func(c *Config) {
		p := credentials.NewOIDCCredentialsProviderFromEnv()
		p.OIDCTokenFilePath = oidcTokenFilePath
		p.RoleTrn = oidcRoleTrn
		p.Endpoint = stsEndpoint
		p.RoleSessionName = "external-dns"

		c.Credentials = credentials.NewCredentials(p)
	}
}

func WithDomainFilter(domainFilter string) Option {
	return func(c *Config) {
		c.DomainFilter = strings.Split(domainFilter, ",")
	}
}

func WithRegion(region string) Option {
	return func(c *Config) {
		c.RegionID = region
	}
}
