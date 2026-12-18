package segment

import (
	"fmt"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/diag"
)

// FromProviderData returns the client the provider configured, or nil (with
// an error) when the provider data is of an unexpected type. A nil
// providerData (the provider is not configured yet) returns nil silently.
func FromProviderData(providerData any, diags *diag.Diagnostics) *Client {
	if providerData == nil {
		return nil
	}
	c, ok := providerData.(*Client)
	if !ok {
		diags.AddError("Unexpected provider data", fmt.Sprintf("expected *segment.Client, got %T", providerData))
		return nil
	}
	return c
}

// Ready reports whether c is usable, adding an error to diags when it is not
// (the provider's url or token were unknown during this plan).
func Ready(c *Client, diags *diag.Diagnostics) bool {
	if c == nil {
		diags.AddError("Segment provider not configured",
			"The az-segment provider has no client: its url or token were not known when this ran.")
		return false
	}
	return true
}

// SplitID splits an import ID of the form a:b[:c...] into exactly n parts.
func SplitID(id string, n int, format string, diags *diag.Diagnostics) []string {
	parts := strings.Split(id, ":")
	if len(parts) != n {
		diags.AddError("Unexpected import identifier", fmt.Sprintf("expected %s, got %q", format, id))
		return nil
	}
	for _, p := range parts {
		if p == "" {
			diags.AddError("Unexpected import identifier", fmt.Sprintf("expected %s, got %q", format, id))
			return nil
		}
	}
	return parts
}
