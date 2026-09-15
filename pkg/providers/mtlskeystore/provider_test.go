package mtlskeystore

import (
	"testing"
	"time"

	"github.com/akamai/terraform-provider-akamai/v12/pkg/common/testutils"
	"github.com/hashicorp/terraform-plugin-framework/resource"
)

func TestMain(m *testing.M) {
	testutils.TestRunner(m)
}

type (
	// CustomPollingSubprovider is an MTLSKeystore subprovider with customizable polling parameters
	// for testing purposes.
	CustomPollingSubprovider struct {
		Subprovider
		pollingInterval time.Duration
		pollingTimeout  time.Duration
	}

	CustomAkamaiPollingSubprovider struct {
		Subprovider
		pollingInterval time.Duration
	}
)

func NewCustomPollingSubprovider(pollingInterval, pollingTimeout time.Duration) *CustomPollingSubprovider {
	return &CustomPollingSubprovider{
		pollingInterval: pollingInterval,
		pollingTimeout:  pollingTimeout,
	}
}

func NewCustomAkamaiPollingSubprovider(pollingInterval time.Duration) *CustomAkamaiPollingSubprovider {
	return &CustomAkamaiPollingSubprovider{
		pollingInterval: pollingInterval,
	}
}

func (p *CustomPollingSubprovider) FrameworkResources() []func() resource.Resource {
	return []func() resource.Resource{
		NewClientCertificateAkamaiResource,
		NewClientCertificateThirdPartyResource,
		NewClientCertificateUploadResourceCustomPolling(p.pollingInterval, p.pollingTimeout),
	}
}

func (p *CustomAkamaiPollingSubprovider) FrameworkResources() []func() resource.Resource {
	return []func() resource.Resource{
		NewClientCertificateAkamaiResourceCustomPolling(p.pollingInterval),
		NewClientCertificateThirdPartyResource,
		NewClientCertificateUploadResource,
	}
}

func NewClientCertificateAkamaiResourceCustomPolling(pollingInterval time.Duration) func() resource.Resource {
	return func() resource.Resource {
		return &clientCertificateAkamaiResource{
			pollingInterval: pollingInterval,
		}
	}
}

func NewClientCertificateUploadResourceCustomPolling(pollingInterval, pollingTimeout time.Duration) func() resource.Resource {
	return func() resource.Resource {
		return &clientCertificateUploadResource{
			pollingInterval: pollingInterval,
			pollingTimeout:  pollingTimeout,
		}
	}
}
