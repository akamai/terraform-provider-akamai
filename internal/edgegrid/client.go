// Package edgegrid provides a client for interacting with Akamai's Open API.
package edgegrid

import (
	apr "github.com/akamai/AkamaiOPEN-edgegrid-golang/v15/pkg/accountprotection"
	"github.com/akamai/AkamaiOPEN-edgegrid-golang/v15/pkg/apidefinitions"
	v0 "github.com/akamai/AkamaiOPEN-edgegrid-golang/v15/pkg/apidefinitions/v0"
	"github.com/akamai/AkamaiOPEN-edgegrid-golang/v15/pkg/appsec"
	"github.com/akamai/AkamaiOPEN-edgegrid-golang/v15/pkg/botman"
	"github.com/akamai/AkamaiOPEN-edgegrid-golang/v15/pkg/clientlists"
	"github.com/akamai/AkamaiOPEN-edgegrid-golang/v15/pkg/cloudaccess"
	"github.com/akamai/AkamaiOPEN-edgegrid-golang/v15/pkg/cloudcertificates"
	"github.com/akamai/AkamaiOPEN-edgegrid-golang/v15/pkg/cloudlets"
	v3 "github.com/akamai/AkamaiOPEN-edgegrid-golang/v15/pkg/cloudlets/v3"
	"github.com/akamai/AkamaiOPEN-edgegrid-golang/v15/pkg/cloudwrapper"
	"github.com/akamai/AkamaiOPEN-edgegrid-golang/v15/pkg/cps"
	"github.com/akamai/AkamaiOPEN-edgegrid-golang/v15/pkg/datastream"
	datastreamv4 "github.com/akamai/AkamaiOPEN-edgegrid-golang/v15/pkg/datastream/v4"
	"github.com/akamai/AkamaiOPEN-edgegrid-golang/v15/pkg/dns"
	"github.com/akamai/AkamaiOPEN-edgegrid-golang/v15/pkg/domainownership"
	"github.com/akamai/AkamaiOPEN-edgegrid-golang/v15/pkg/eaa"
	"github.com/akamai/AkamaiOPEN-edgegrid-golang/v15/pkg/edgeworkers"
	"github.com/akamai/AkamaiOPEN-edgegrid-golang/v15/pkg/gtm"
	"github.com/akamai/AkamaiOPEN-edgegrid-golang/v15/pkg/hapi"
	"github.com/akamai/AkamaiOPEN-edgegrid-golang/v15/pkg/iam"
	"github.com/akamai/AkamaiOPEN-edgegrid-golang/v15/pkg/imaging"
	"github.com/akamai/AkamaiOPEN-edgegrid-golang/v15/pkg/mtlskeystore"
	"github.com/akamai/AkamaiOPEN-edgegrid-golang/v15/pkg/mtlstruststore"
	"github.com/akamai/AkamaiOPEN-edgegrid-golang/v15/pkg/networklists"
	"github.com/akamai/AkamaiOPEN-edgegrid-golang/v15/pkg/papi"
	"github.com/akamai/AkamaiOPEN-edgegrid-golang/v15/pkg/reportinggroups"
	"github.com/akamai/AkamaiOPEN-edgegrid-golang/v15/pkg/session"
)

// Client is the interface for the Akamai Edgegrid client.
type Client interface {
	GetAccountProtection() apr.AccountProtection

	GetAPIDefinitions() apidefinitions.APIDefinitions

	GetAPIDefinitionsV0() v0.APIDefinitions

	GetAPPSEC() appsec.APPSEC

	GetBotMan() botman.BotMan

	GetClientLists() clientlists.ClientLists

	GetCloudAccess() cloudaccess.CloudAccess

	GetCloudCertificates() cloudcertificates.CloudCertificates

	GetCloudletsV2() cloudlets.Cloudlets

	GetCloudletsV3() v3.Cloudlets

	GetCloudWrapper() cloudwrapper.CloudWrapper

	GetCPS() cps.CPS

	GetDataStream() datastream.DS
	GetDataStreamV4() datastreamv4.DS

	GetDNS() dns.DNS

	GetDomainOwnership() domainownership.DomainOwnership

	GetEAA() eaa.EAA

	GetEdgeWorkers() edgeworkers.Edgeworkers

	GetGTM() gtm.GTM

	GetHAPI() hapi.HAPI

	GetIAM() iam.IAM

	GetImaging() imaging.Imaging

	GetMTLSKeystore() mtlskeystore.MTLSKeystore

	GetMTLSTruststore() mtlstruststore.MTLSTruststore

	GetNetworkLists() networklists.NetworkList

	GetPAPI() papi.PAPI

	GetReportingGroups() reportinggroups.ReportingGroups
}

var (
	_ Client = &ClientImpl{}
)

// ClientImpl is the implementation of the Client interface used in production.
type ClientImpl struct {
	sess session.Session
}

// NewClientImpl creates a new instance of ClientImpl with the provided session.
func NewClientImpl(sess session.Session) *ClientImpl {
	return &ClientImpl{
		sess: sess,
	}
}

// GetAccountProtection returns the Account Protection client for managing account security.
func (c *ClientImpl) GetAccountProtection() apr.AccountProtection {
	return apr.Client(c.sess)
}

// GetAPIDefinitions returns the API Definitions client for managing API definitions.
func (c *ClientImpl) GetAPIDefinitions() apidefinitions.APIDefinitions {
	return apidefinitions.Client(c.sess)
}

// GetAPIDefinitionsV0 returns the API Definitions V0 client for managing API definitions.
func (c *ClientImpl) GetAPIDefinitionsV0() v0.APIDefinitions {
	return v0.Client(c.sess)
}

// GetAPPSEC returns the APPSEC client for managing application security.
func (c *ClientImpl) GetAPPSEC() appsec.APPSEC {
	return appsec.Client(c.sess)
}

// GetBotMan returns the Bot Manager client for managing bot mitigation.
func (c *ClientImpl) GetBotMan() botman.BotMan {
	return botman.Client(c.sess)
}

// GetClientLists returns the Client Lists client for managing client lists.
func (c *ClientImpl) GetClientLists() clientlists.ClientLists {
	return clientlists.Client(c.sess)
}

// GetCloudAccess returns the Cloud Access client for managing cloud access.
func (c *ClientImpl) GetCloudAccess() cloudaccess.CloudAccess {
	return cloudaccess.Client(c.sess)
}

// GetCloudCertificates returns the CCM client for managing cloud certificates.
func (c *ClientImpl) GetCloudCertificates() cloudcertificates.CloudCertificates {
	return cloudcertificates.Client(c.sess)
}

// GetCloudletsV2 returns the Cloudlets V2 client for managing cloudlets.
func (c *ClientImpl) GetCloudletsV2() cloudlets.Cloudlets {
	return cloudlets.Client(c.sess)
}

// GetCloudletsV3 returns the Cloudlets V3 client for managing cloudlets.
func (c *ClientImpl) GetCloudletsV3() v3.Cloudlets {
	return v3.Client(c.sess)
}

// GetCloudWrapper returns the CloudWrapper client for managing cloud wrapper.
func (c *ClientImpl) GetCloudWrapper() cloudwrapper.CloudWrapper {
	return cloudwrapper.Client(c.sess)
}

// GetCPS returns the CPS client for managing certificates.
func (c *ClientImpl) GetCPS() cps.CPS {
	return cps.Client(c.sess)
}

// GetDataStream returns the DataStream client for managing data streams.
func (c *ClientImpl) GetDataStream() datastream.DS {
	return datastream.Client(c.sess)
}

// GetDataStreamV4 returns the DataStream V4 client for managing data streams.
func (c *ClientImpl) GetDataStreamV4() datastreamv4.DS {
	return datastreamv4.Client(c.sess)
}

// GetDNS returns the DNS client for managing DNS zones.
func (c *ClientImpl) GetDNS() dns.DNS {
	return dns.Client(c.sess)
}

// GetDomainOwnership returns the Domain Ownership client for managing domain ownership.
func (c *ClientImpl) GetDomainOwnership() domainownership.DomainOwnership {
	return domainownership.Client(c.sess)
}

// GetEAA returns the EAA client for managing Enterprise Application Access.
func (c *ClientImpl) GetEAA() eaa.EAA {
	return eaa.Client(c.sess)
}

// GetEdgeWorkers returns the EdgeWorkers client for managing EdgeWorkers.
func (c *ClientImpl) GetEdgeWorkers() edgeworkers.Edgeworkers {
	return edgeworkers.Client(c.sess)
}

// GetGTM returns the GTM client for managing Global Traffic Management.
func (c *ClientImpl) GetGTM() gtm.GTM {
	return gtm.Client(c.sess)
}

// GetHAPI returns the HAPI client for managing hostnames APIs.
func (c *ClientImpl) GetHAPI() hapi.HAPI {
	return hapi.Client(c.sess)
}

// GetIAM returns the IAM client for managing identity and access management.
func (c *ClientImpl) GetIAM() iam.IAM {
	return iam.Client(c.sess)
}

// GetImaging returns the Imaging client for managing images and videos.
func (c *ClientImpl) GetImaging() imaging.Imaging {
	return imaging.Client(c.sess)
}

// GetMTLSKeystore returns the MTLS Keystore client for managing mTLS keystores.
func (c *ClientImpl) GetMTLSKeystore() mtlskeystore.MTLSKeystore {
	return mtlskeystore.Client(c.sess)
}

// GetMTLSTruststore returns the MTLS Truststore client for managing mTLS truststores.
func (c *ClientImpl) GetMTLSTruststore() mtlstruststore.MTLSTruststore {
	return mtlstruststore.Client(c.sess)
}

// GetNetworkLists returns the Network Lists client for managing network lists.
func (c *ClientImpl) GetNetworkLists() networklists.NetworkList {
	return networklists.Client(c.sess)
}

// GetPAPI returns the PAPI client for managing property APIs.
func (c *ClientImpl) GetPAPI() papi.PAPI {
	return papi.Client(c.sess)
}

// GetReportingGroups returns the Reporting Groups client for managing reporting groups.
func (c *ClientImpl) GetReportingGroups() reportinggroups.ReportingGroups {
	return reportinggroups.Client(c.sess)
}
