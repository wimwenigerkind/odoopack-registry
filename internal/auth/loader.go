package auth

import (
	"context"
	"fmt"
	"strings"

	"github.com/wimwenigerkind/odoopack-registry/internal/config"
)

func LoadProviders(ctx context.Context, baseURL string, providers map[string]config.Provider) (map[string]Provider, error) {
	out := make(map[string]Provider, len(providers))
	for name, c := range providers {
		callback := strings.TrimRight(baseURL, "/") + "/auth/" + name + "/callback"
		switch ProviderType(c.Type) {
		case OIDC:
			oc := OIDCConfig{
				Type:                c.Type,
				AllowLogin:          c.AllowLogin,
				AllowRegister:       c.AllowRegister,
				IssuerURL:           c.IssuerURL,
				ClientID:            c.ClientID,
				ClientSecret:        c.ClientSecret,
				GroupClaimName:      c.GroupClaimName,
				AdminGroup:          c.AdminGroup,
				GroupTeamMapRemoval: c.GroupTeamMapRemoval,
				GroupTeamMap:        c.GroupTeamMap,
			}
			p, err := NewOIDCProvider(ctx, name, oc, callback)
			if err != nil {
				return nil, fmt.Errorf("auth.%s: %w", name, err)
			}
			out[name] = p
		case ProviderTypeGitHub:
			out[name] = NewGitHubProvider(name, GitHubConfig{
				AllowLogin:          c.AllowLogin,
				AllowRegister:       c.AllowRegister,
				AllowGitIntegration: c.AllowGitIntegration,
				ClientID:            c.ClientID,
				ClientSecret:        c.ClientSecret,
			}, callback)
		case ProviderTypeBitbucket:
			out[name] = NewBitbucketProvider(name, BitbucketConfig{
				AllowLogin:          c.AllowLogin,
				AllowRegister:       c.AllowRegister,
				AllowGitIntegration: c.AllowGitIntegration,
				ClientID:            c.ClientID,
				ClientSecret:        c.ClientSecret,
			}, callback)
		case ProviderTypeForgejo:
			p, err := NewForgejoProvider(name, ForgejoConfig{
				AllowLogin:          c.AllowLogin,
				AllowRegister:       c.AllowRegister,
				AllowGitIntegration: c.AllowGitIntegration,
				BaseURL:             c.BaseURL,
				ClientID:            c.ClientID,
				ClientSecret:        c.ClientSecret,
			}, callback)
			if err != nil {
				return nil, fmt.Errorf("auth.%s: %w", name, err)
			}
			out[name] = p
		case ProviderTypeEntra:
			p, err := NewEntraProvider(ctx, name, EntraConfig{
				AllowLogin:          c.AllowLogin,
				AllowRegister:       c.AllowRegister,
				TenantID:            c.TenantID,
				ClientID:            c.ClientID,
				ClientSecret:        c.ClientSecret,
				GroupClaimName:      c.GroupClaimName,
				AdminGroup:          c.AdminGroup,
				GroupTeamMapRemoval: c.GroupTeamMapRemoval,
				GroupTeamMap:        c.GroupTeamMap,
			}, callback)
			if err != nil {
				return nil, fmt.Errorf("auth.%s: %w", name, err)
			}
			out[name] = p
		default:
			return nil, fmt.Errorf("auth.%s: unknown type %q", name, c.Type)
		}
	}
	return out, nil
}

// GitIntegrationConfigured reports whether a configured provider allows git
// integration. It builds no provider, so the migration can ask it without
// reaching an OIDC issuer.
func GitIntegrationConfigured(providers map[string]config.Provider) bool {
	for _, c := range providers {
		switch ProviderType(c.Type) {
		case ProviderTypeGitHub, ProviderTypeBitbucket, ProviderTypeForgejo:
			if c.AllowGitIntegration {
				return true
			}
		}
	}
	return false
}
