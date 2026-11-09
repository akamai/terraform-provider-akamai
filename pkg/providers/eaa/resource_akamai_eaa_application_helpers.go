package eaa

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"

	"github.com/akamai/AkamaiOPEN-edgegrid-golang/v15/pkg/eaa"
	"github.com/akamai/terraform-provider-akamai/v12/pkg/common/tf"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type (
	// enumValue maps the name of an enum value used in HCL to the id the API uses.
	enumValue struct {
		name string
		id   int64
	}

	// enum is an ordered list of enum values; the order is the one shown in validation errors.
	enum []enumValue
)

var (
	appProfileEnum = enum{
		{"http", 1}, {"sharepoint", 2}, {"jira", 3}, {"rdp", 4}, {"vnc", 5},
		{"ssh", 6}, {"jenkins", 7}, {"confluence", 8}, {"tcp", 9}, {"smb", 10},
	}
	appTypeEnum       = enum{{"enterprise", 1}, {"saas", 2}, {"bookmark", 3}, {"tunnel", 4}}
	clientAppModeEnum = enum{{"tcp", 1}, {"tunnel", 2}}
	appDomainEnum     = enum{{"custom", 1}, {"wapp", 2}}
)

// names returns the HCL names of the enum values.
func (e enum) names() []string {
	names := make([]string, 0, len(e))
	for _, v := range e {
		names = append(names, v.name)
	}
	return names
}

// toID returns the API id of the given name.
func (e enum) toID(name string) (int64, bool) {
	for _, v := range e {
		if v.name == name {
			return v.id, true
		}
	}
	return 0, false
}

// toName returns the HCL name of the given API id, or the id as a decimal string when it's unknown.
func (e enum) toName(id int64) string {
	for _, v := range e {
		if v.id == id {
			return v.name
		}
	}
	return strconv.FormatInt(id, 10)
}

// isNotFound reports whether err is an EAA API not-found error.
func isNotFound(err error) bool {
	return errors.Is(err, eaa.ErrNotFound)
}

// listAll walks every page of an EAA list endpoint. fetch returns the items and pagination metadata of the page
// at the given offset. The walk advances by the limit the API reports and stops on the last page (no next link)
// or an empty page.
func listAll[T any](fetch func(offset int64) ([]T, eaa.PaginationMeta, error)) ([]T, error) {
	var all []T
	var offset int64
	for {
		items, meta, err := fetch(offset)
		if err != nil {
			return nil, err
		}
		all = append(all, items...)
		if meta.Next == nil || len(items) == 0 {
			return all, nil
		}
		offset += meta.Limit
	}
}

// elementsAser is a list or set value.
type elementsAser interface {
	attr.Value
	ElementsAs(ctx context.Context, target any, allowUnhandled bool) diag.Diagnostics
}

// elementsOf decodes the elements of a list or set. A null, unknown or zero value has no elements.
func elementsOf[T any](ctx context.Context, v elementsAser) ([]T, diag.Diagnostics) {
	var elements []T
	if !tf.IsKnown(v) {
		return elements, nil
	}
	diags := v.ElementsAs(ctx, &elements, false)
	return elements, diags
}

// orderLike orders items to match prior: items whose key is in prior come first, in prior order, and the rest
// follow in their original order. It keeps list attributes stable when the API returns them in another order.
func orderLike[T any](items []T, prior []string, key func(T) string) []T {
	position := make(map[string]int, len(prior))
	for i, k := range prior {
		if _, ok := position[k]; !ok {
			position[k] = i
		}
	}
	ordered := slices.Clone(items)
	slices.SortStableFunc(ordered, func(a, b T) int {
		pa, okA := position[key(a)]
		pb, okB := position[key(b)]
		switch {
		case okA && okB:
			return cmp.Compare(pa, pb)
		case okA:
			return -1
		case okB:
			return 1
		}
		return 0
	})
	return ordered
}

// stringOrNull returns the pointed-to string, or null when the pointer is nil or the string is empty.
func stringOrNull(p *string) types.String {
	return tf.StringValueOrNullIfEmpty(types.StringPointerValue(p).ValueString())
}

// knownOrNull returns v, or null when v is unknown. Computed attributes must be known after apply.
func knownOrNull(v types.String) types.String {
	if v.IsUnknown() {
		return types.StringNull()
	}
	return v
}

// resolveAppCategory returns the category the PUT sends: the configured one looked up by name, or nil when it isn't
// set, which the PUT sends as null to clear it.
func resolveAppCategory(ctx context.Context, client eaa.EAA, contractID string, name types.String) (*eaa.AppCategory, error) {
	if !tf.IsKnown(name) {
		return nil, nil
	}
	resp, err := client.ListAppCategories(ctx, eaa.ListAppCategoriesRequest{ContractID: contractID})
	if err != nil {
		return nil, err
	}
	for _, category := range resp.Categories {
		if category.Name == name.ValueString() {
			return &category, nil
		}
	}
	return nil, fmt.Errorf("app category %q not found", name.ValueString())
}

// listAppBundles returns every app bundle.
func listAppBundles(ctx context.Context, client eaa.EAA, contractID string) ([]eaa.AppBundle, error) {
	return listAll(func(offset int64) ([]eaa.AppBundle, eaa.PaginationMeta, error) {
		resp, err := client.ListAppBundles(ctx, eaa.ListAppBundlesRequest{ContractID: contractID, Limit: maxPageSize, Offset: offset})
		if err != nil {
			return nil, eaa.PaginationMeta{}, err
		}
		return resp.Objects, resp.Meta, nil
	})
}

// resolveAppBundle returns the UUID of the app bundle with the given name.
func resolveAppBundle(ctx context.Context, client eaa.EAA, contractID, name string) (string, error) {
	bundles, err := listAppBundles(ctx, client, contractID)
	if err != nil {
		return "", err
	}
	for _, bundle := range bundles {
		if bundle.Name == name {
			return bundle.UUIDURL, nil
		}
	}
	return "", fmt.Errorf("app bundle %q not found", name)
}

// resolvePOP returns the UUID of the first POP in the given region.
func resolvePOP(ctx context.Context, client eaa.EAA, region string) (string, error) {
	pops, err := listAll(func(offset int64) ([]eaa.Pop, eaa.PaginationMeta, error) {
		// `shared` returns every POP available to the account.
		resp, err := client.ListPops(ctx, eaa.ListPopsRequest{Shared: "true", Limit: maxPageSize, Offset: offset})
		if err != nil {
			return nil, eaa.PaginationMeta{}, err
		}
		return resp.Pops, resp.Meta, nil
	})
	if err != nil {
		return "", err
	}
	for _, pop := range pops {
		if pop.Region == region {
			return pop.UUIDURL, nil
		}
	}
	return "", fmt.Errorf("POP region %q not found", region)
}

// listThinCertificates returns every certificate of the given type.
func listThinCertificates(ctx context.Context, client eaa.EAA, contractID string, certType int64) ([]eaa.ThinCertificateResponse, error) {
	return listAll(func(offset int64) ([]eaa.ThinCertificateResponse, eaa.PaginationMeta, error) {
		resp, err := client.ListThinCertificates(ctx, eaa.ListThinCertificatesRequest{
			ContractID: contractID,
			CertType:   certType,
			Limit:      maxPageSize,
			Offset:     offset,
		})
		if err != nil {
			return nil, eaa.PaginationMeta{}, err
		}
		return resp.Objects, resp.Meta, nil
	})
}

// customDomainCert returns the certificate of a custom-domain application. A self-signed certificate is the
// application certificate named after the host, created when it doesn't exist yet; it returns nil when the host
// is empty, which keeps the current certificate. An uploaded certificate is looked up by cert_name.
func customDomainCert(ctx context.Context, client eaa.EAA, contractID string, plan applicationResourceModel, host string) (*string, error) {
	if tf.IsKnown(plan.CertType) && plan.CertType.ValueString() == "uploaded" {
		name := plan.CertName.ValueString()
		if !tf.IsKnown(plan.CertName) || name == "" {
			return nil, errors.New(`cert_name is required when cert_type is "uploaded"`)
		}
		certs, err := listThinCertificates(ctx, client, contractID, eaa.CertTypeAppInt)
		if err != nil {
			return nil, err
		}
		for _, cert := range certs {
			if cert.Name == name {
				return &cert.UUIDURL, nil
			}
		}
		return nil, fmt.Errorf("uploaded certificate %q not found", name)
	}

	if host == "" {
		return nil, nil
	}
	certs, err := listThinCertificates(ctx, client, contractID, eaa.CertTypeAppSSCInt)
	if err != nil {
		return nil, err
	}
	for _, cert := range certs {
		if cert.Name == host {
			return &cert.UUIDURL, nil
		}
	}
	created, err := client.CreateCertificate(ctx, eaa.CreateCertificateRequest{
		ContractID: contractID,
		Body:       eaa.CreateCertificateBody{HostName: host, CertType: eaa.CertTypeAppSSCInt},
	})
	if err != nil {
		return nil, err
	}
	return &created.UUIDURL, nil
}

// certTypeName returns the cert_type of a certificate: application self-signed certificates are `self_signed`,
// the rest `uploaded`.
func certTypeName(certType int64) string {
	if certType == eaa.CertTypeAppSSCInt {
		return "self_signed"
	}
	return "uploaded"
}

// int64OrNull returns v, or null when v is 0 (the API leaves the field out).
func int64OrNull(v int64) types.Int64 {
	if v == 0 {
		return types.Int64Null()
	}
	return types.Int64Value(v)
}
