// Package segfake is an in-memory stand-in for the Segment Public API
// endpoints this provider uses (audiences, destination connections,
// activations), for unit tests. It mimics what the live API was seen doing:
// the audience key is derived from the name at creation and never changes;
// connections are addressed by destination id for PATCH and DELETE; a
// connection's settings are only accepted at creation.
package segfake

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"testing"
)

// Segment is the fake API. Its fields are exported for assertions.
type Segment struct {
	URL string

	mu          sync.Mutex
	seq         int
	Audiences   map[string]map[string]any // id -> audience
	Connections map[string][]map[string]any
	Activations map[string]map[string]any // id -> activation
	Traits      map[string]map[string]any // id -> computed trait
	Locked      int                       // the next N trait updates answer "locked"
	Requests    []string                  // "METHOD path" of every call
	LastAuth    string                    // Authorization header of the last call
	Bodies      []map[string]any          // decoded body of every write
}

// New starts the fake for the duration of the test.
func New(t *testing.T) *Segment {
	t.Helper()
	f := &Segment{
		Audiences:   map[string]map[string]any{},
		Connections: map[string][]map[string]any{},
		Activations: map[string]map[string]any{},
		Traits:      map[string]map[string]any{},
	}
	srv := httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(srv.Close)
	f.URL = srv.URL
	return f
}

var (
	reAudiences   = regexp.MustCompile(`^/spaces/([^/]+)/audiences$`)
	reAudience    = regexp.MustCompile(`^/spaces/([^/]+)/audiences/([^/]+)$`)
	reConnections = regexp.MustCompile(`^/spaces/([^/]+)/audiences/([^/]+)/destination-connections$`)
	reConnection  = regexp.MustCompile(`^/spaces/([^/]+)/audiences/([^/]+)/destination-connections/([^/]+)$`)
	reAddActivate = regexp.MustCompile(`^/spaces/([^/]+)/audiences/([^/]+)/destination-connections/([^/]+)/activations$`)
	reActivation  = regexp.MustCompile(`^/spaces/([^/]+)/audiences/([^/]+)/activations/([^/]+)$`)
	reTraits      = regexp.MustCompile(`^/spaces/([^/]+)/computed-traits$`)
	reTrait       = regexp.MustCompile(`^/spaces/([^/]+)/computed-traits/([^/]+)$`)
	nonKey        = regexp.MustCompile(`[^a-z0-9]+`)
	lowerUpper    = regexp.MustCompile(`([a-z])([A-Z])`)
	letterDigit   = regexp.MustCompile(`([A-Za-z])([0-9])`)
	digitLetter   = regexp.MustCompile(`([0-9])([A-Za-z])`)
)

func (f *Segment) id(prefix string) string {
	f.seq++
	return fmt.Sprintf("%s_%04d", prefix, f.seq)
}

func (f *Segment) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	p := r.URL.Path
	f.Requests = append(f.Requests, r.Method+" "+p)
	f.LastAuth = r.Header.Get("Authorization")
	var body map[string]any
	if r.Method == http.MethodPost || r.Method == http.MethodPatch {
		_ = json.NewDecoder(r.Body).Decode(&body)
		f.Bodies = append(f.Bodies, body)
	}

	switch m := match(p); {
	case m.is(reAudiences) && r.Method == http.MethodPost:
		id := f.id("aud")
		a := map[string]any{
			"id": id, "spaceId": m[1], "name": body["name"], "key": slug(fmt.Sprint(body["name"])),
			"enabled": body["enabled"] == true, "definition": body["definition"], "audienceType": body["audienceType"],
			"status": "Disabled", "createdBy": "x", "updatedBy": "", "createdAt": "t", "updatedAt": "t",
			"computeCadence": map[string]any{"type": "REALTIME"},
			"options":        map[string]any{"includeHistoricalData": false, "filterByExternalIds": []any{"user_id", "email"}},
		}
		if d, ok := body["description"]; ok {
			a["description"] = d
		}
		if o, ok := body["options"].(map[string]any); ok {
			for k, v := range o {
				a["options"].(map[string]any)[k] = v
			}
		}
		f.Audiences[id] = a
		write(w, 200, map[string]any{"audience": a})
	case m.is(reAudiences) && r.Method == http.MethodGet:
		list := []any{}
		for _, a := range f.Audiences {
			list = append(list, a)
		}
		write(w, 200, map[string]any{"audiences": list, "pagination": map[string]any{"current": "MA=="}})
	case m.is(reAudience):
		a, ok := f.Audiences[m[2]]
		if !ok {
			write(w, 404, nil)
			return
		}
		switch r.Method {
		case http.MethodGet:
			write(w, 200, map[string]any{"audience": a})
		case http.MethodPatch:
			for _, k := range []string{"name", "description", "enabled", "definition"} {
				if v, ok := body[k]; ok {
					a[k] = v
				}
			}
			write(w, 200, map[string]any{"audience": a})
		case http.MethodDelete:
			delete(f.Audiences, m[2])
			write(w, 200, map[string]any{"status": "SUCCESS"})
		}
	case m.is(reConnections) && r.Method == http.MethodPost:
		dest := body["destination"].(map[string]any)
		c := map[string]any{
			"id": f.id("ii"), "destinationId": dest["id"], "name": "Dest ", "enabled": true,
			"sourceId": "src", "createdAt": "t", "updatedAt": "t", "settings": map[string]any{},
			"idSyncConfiguration": body["idSyncConfiguration"], "connectionSettings": body["connectionSettings"],
		}
		f.Connections[m[2]] = append(f.Connections[m[2]], c)
		write(w, 200, map[string]any{"connection": map[string]any{"id": c["id"]},
			"idSyncConfiguration": c["idSyncConfiguration"], "connectionSettings": c["connectionSettings"]})
	case m.is(reConnections) && r.Method == http.MethodGet:
		list := []any{}
		for _, c := range f.Connections[m[2]] {
			list = append(list, c)
		}
		write(w, 200, map[string]any{"connections": list})
	case m.is(reConnection):
		i := -1
		for n, c := range f.Connections[m[2]] {
			if c["destinationId"] == m[3] {
				i = n
			}
		}
		if i < 0 {
			write(w, 400, nil, "Destination "+m[3]+" is not connected to this audience")
			return
		}
		switch r.Method {
		case http.MethodPatch:
			if _, ok := body["connectionSettings"]; ok {
				write(w, 400, nil, "send_track is not a valid settings field")
				return
			}
			c := f.Connections[m[2]][i]
			c["idSyncConfiguration"] = body["idSyncConfiguration"]
			write(w, 200, map[string]any{"destination": map[string]any{"id": c["id"]}})
		case http.MethodDelete:
			f.Connections[m[2]] = append(f.Connections[m[2]][:i], f.Connections[m[2]][i+1:]...)
			write(w, 200, map[string]any{"status": "SUCCESS"})
		}
	case m.is(reAddActivate) && r.Method == http.MethodPost:
		id := f.id("act")
		a := map[string]any{
			"id": id, "enabled": body["enabled"], "workspaceId": "ws", "spaceId": m[1], "audienceId": m[2],
			"connectionId": m[3], "activationType": body["activationType"], "activationName": body["activationName"],
			"displayName": body["displayName"], "personalization": withEntities(body["personalization"]),
			"performResync": body["performResync"], "createdAt": "t", "updatedAt": "t",
		}
		f.Activations[id] = a
		write(w, 200, map[string]any{"activation": a})
	case m.is(reActivation):
		a, ok := f.Activations[m[3]]
		if !ok {
			write(w, 404, nil, "Activation not found")
			return
		}
		switch r.Method {
		case http.MethodGet:
			write(w, 200, map[string]any{"activation": a})
		case http.MethodPatch:
			for _, k := range []string{"enabled", "activationName", "displayName", "performResync"} {
				if v, ok := body[k]; ok {
					a[k] = v
				}
			}
			if v, ok := body["personalization"]; ok {
				a["personalization"] = withEntities(v)
			}
			write(w, 200, map[string]any{"activation": a})
		case http.MethodDelete:
			delete(f.Activations, m[3])
			write(w, 200, map[string]any{"status": "SUCCESS"})
		}
	case m.is(reTraits) && r.Method == http.MethodPost:
		id := f.id("ct")
		t := map[string]any{
			"id": id, "spaceId": m[1], "name": body["name"], "key": slug(fmt.Sprint(body["name"])),
			"enabled": body["enabled"] == true, "definition": body["definition"], "status": "Disabled",
			"createdBy": "x", "updatedBy": "", "createdAt": "t", "updatedAt": "t",
			"options": map[string]any{"includeHistoricalData": false, "includeAnonymousUsers": false},
		}
		if d, ok := body["description"]; ok {
			t["description"] = d
		}
		if o, ok := body["options"].(map[string]any); ok {
			for k, v := range o {
				t["options"].(map[string]any)[k] = v
			}
		}
		f.Traits[id] = t
		write(w, 200, map[string]any{"computedTrait": t})
	case m.is(reTraits) && r.Method == http.MethodGet:
		list := []any{}
		for _, t := range f.Traits {
			list = append(list, t)
		}
		write(w, 200, map[string]any{"computedTraits": list, "pagination": map[string]any{"current": "MA=="}})
	case m.is(reTrait):
		t, ok := f.Traits[m[2]]
		if !ok {
			write(w, 404, nil)
			return
		}
		switch r.Method {
		case http.MethodGet:
			write(w, 200, map[string]any{"computedTrait": t})
		case http.MethodPatch:
			if f.Locked > 0 {
				f.Locked--
				write(w, 400, nil, "Computed trait is locked while it is being computed")
				return
			}
			if _, ok := body["options"]; ok {
				write(w, 400, nil, "options is not a valid field")
				return
			}
			for _, k := range []string{"name", "description", "enabled", "definition"} {
				if v, ok := body[k]; ok {
					t[k] = v
				}
			}
			write(w, 200, map[string]any{"computedTrait": t})
		case http.MethodDelete:
			delete(f.Traits, m[2])
			write(w, 200, map[string]any{"status": "SUCCESS"})
		}
	default:
		write(w, 404, nil, "no fake route for "+r.Method+" "+p)
	}
}

// withEntities adds the entities list the API always returns.
func withEntities(p any) any {
	m, _ := p.(map[string]any)
	if m == nil {
		m = map[string]any{"profile": map[string]any{"properties": []any{}}}
	}
	m["entities"] = []any{}
	return m
}

type matcher []string

func match(p string) matcher { return matcher{p} }

// is reports whether the path matches re; the groups are then m[1:].
func (m *matcher) is(re *regexp.Regexp) bool {
	g := re.FindStringSubmatch((*m)[0])
	if g == nil {
		return false
	}
	*m = g
	return true
}

func write(w http.ResponseWriter, status int, data any, message ...string) {
	w.Header().Set("Content-Type", "application/vnd.segment.v1+json")
	w.WriteHeader(status)
	if status >= 400 {
		msg := http.StatusText(status)
		if len(message) > 0 {
			msg = message[0]
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"errors": []any{map[string]any{"type": "error", "message": msg}}})
		return
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"data": data})
}

// slug is the key Segment derives from a name, as seen live: camelCase and
// letter/digit boundaries split, lower case, other runs replaced by _
// ("PO Free shipping W1 19" => po_free_shipping_w_1_19).
func slug(name string) string {
	s := lowerUpper.ReplaceAllString(name, "${1}_${2}")
	s = letterDigit.ReplaceAllString(s, "${1}_${2}")
	s = digitLetter.ReplaceAllString(s, "${1}_${2}")
	return strings.Trim(nonKey.ReplaceAllString(strings.ToLower(s), "_"), "_")
}
