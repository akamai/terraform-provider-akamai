package akamai

import (
	"context"

	"github.com/akamai/terraform-provider-akamai/v12/internal/edgegrid"
	"github.com/akamai/terraform-provider-akamai/v12/pkg/cache"
	"github.com/akamai/terraform-provider-akamai/v12/pkg/meta"
	"github.com/akamai/terraform-provider-akamai/v12/pkg/subprovider"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ provider.Provider = &TestProvider{}

// TestProvider is a version of Provider used for testing purposes
type TestProvider struct {
	Provider
	client edgegrid.Client
	cache  *cache.Cache
}

// NewTestFrameworkProviderWithCache returns a test provider using the supplied client and cache.
func NewTestFrameworkProviderWithCache(client edgegrid.Client, testCache *cache.Cache, subproviders ...subprovider.Subprovider) func() provider.Provider {
	return func() provider.Provider {
		return &TestProvider{
			Provider: Provider{
				subproviders: subproviders,
				cache:        testCache,
			},
			client: client,
			cache:  testCache,
		}
	}
}

// Configure sets a meta.OperationMeta wired to the mock client directly, skipping Provider.Configure entirely -
// parsing the provider config block and building a real session/client there would only be thrown away here.
func (p *TestProvider) Configure(ctx context.Context, req provider.ConfigureRequest, resp *provider.ConfigureResponse) {
	if p.client == nil {
		resp.Diagnostics.AddError(
			"Client Not Set",
			"The Akamai client was not set in the test provider.",
		)
		return
	}

	m := meta.NewTestMeta(p.client)
	resp.DataSourceData = m
	resp.ResourceData = m
	resp.ActionData = m

	if p.cache != nil {
		var data ProviderModel
		resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
		if resp.Diagnostics.HasError() {
			return
		}
		if data.CacheEnabled.IsNull() {
			data.CacheEnabled = types.BoolValue(DefaultCacheEnabled)
		}
		p.cache.Enable(data.CacheEnabled.ValueBool())
		m.SetCache(p.cache)
	}
}
