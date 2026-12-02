// Package providers allows to import list of sub-providers
package providers

import (
	// This is where providers are imported, so they can register themselves
	_ "github.com/akamai/terraform-provider-akamai/v12/pkg/providers/accountprotection"
	_ "github.com/akamai/terraform-provider-akamai/v12/pkg/providers/apidefinitions"
	_ "github.com/akamai/terraform-provider-akamai/v12/pkg/providers/appsec"
	_ "github.com/akamai/terraform-provider-akamai/v12/pkg/providers/botman"
	_ "github.com/akamai/terraform-provider-akamai/v12/pkg/providers/clientlists"
	_ "github.com/akamai/terraform-provider-akamai/v12/pkg/providers/cloudaccess"
	_ "github.com/akamai/terraform-provider-akamai/v12/pkg/providers/cloudcertificates"
	_ "github.com/akamai/terraform-provider-akamai/v12/pkg/providers/cloudlets"
	_ "github.com/akamai/terraform-provider-akamai/v12/pkg/providers/cloudwrapper"
	_ "github.com/akamai/terraform-provider-akamai/v12/pkg/providers/cps"
	_ "github.com/akamai/terraform-provider-akamai/v12/pkg/providers/datastream"
	_ "github.com/akamai/terraform-provider-akamai/v12/pkg/providers/dns"
	_ "github.com/akamai/terraform-provider-akamai/v12/pkg/providers/eaa"
	_ "github.com/akamai/terraform-provider-akamai/v12/pkg/providers/edgeworkers"
	_ "github.com/akamai/terraform-provider-akamai/v12/pkg/providers/gtm"
	_ "github.com/akamai/terraform-provider-akamai/v12/pkg/providers/iam"
	_ "github.com/akamai/terraform-provider-akamai/v12/pkg/providers/imaging"
	_ "github.com/akamai/terraform-provider-akamai/v12/pkg/providers/mtlskeystore"
	_ "github.com/akamai/terraform-provider-akamai/v12/pkg/providers/mtlstruststore"
	_ "github.com/akamai/terraform-provider-akamai/v12/pkg/providers/networklists"
	_ "github.com/akamai/terraform-provider-akamai/v12/pkg/providers/property"
	_ "github.com/akamai/terraform-provider-akamai/v12/pkg/providers/reportinggroups"
)
