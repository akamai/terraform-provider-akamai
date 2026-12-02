// Package eaa contains implementation for Akamai Terraform sub-provider responsible for Enterprise Application Access.
package eaa

import (
	"github.com/akamai/terraform-provider-akamai/v12/pkg/subprovider"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

// Subprovider gathers EAA resources and data sources.
type Subprovider struct{}

var _ subprovider.Subprovider = &Subprovider{}

// NewSubprovider returns a new EAA subprovider.
func NewSubprovider() *Subprovider {
	return &Subprovider{}
}

// SDKResources returns the EAA resources implemented using terraform-plugin-sdk.
func (p *Subprovider) SDKResources() map[string]*schema.Resource {
	return map[string]*schema.Resource{}
}

// SDKDataSources returns the EAA data sources implemented using terraform-plugin-sdk.
func (p *Subprovider) SDKDataSources() map[string]*schema.Resource {
	return map[string]*schema.Resource{}
}

// FrameworkResources returns the EAA resources implemented using terraform-plugin-framework.
func (p *Subprovider) FrameworkResources() []func() resource.Resource {
	return []func() resource.Resource{
		NewApplicationResource,
		NewCACertificateResource,
		NewConnectorResource,
		NewCustomAppCertificateResource,
	}
}

// FrameworkDataSources returns the EAA data sources implemented using terraform-plugin-framework.
func (p *Subprovider) FrameworkDataSources() []func() datasource.DataSource {
	return []func() datasource.DataSource{
		NewAppCategoriesDataSource,
		NewApplicationsDataSource,
		NewConnectorsDataSource,
		NewIDPsDataSource,
		NewPopsDataSource,
		NewTLSCipherSuitesDataSource,
	}
}
