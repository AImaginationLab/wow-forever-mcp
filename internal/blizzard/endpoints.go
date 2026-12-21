package blizzard

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
)

// Endpoints are the only two URLs the client ever talks to.
type Endpoints struct {
	TokenURL string // e.g. https://oauth.battle.net/token
	APIBase  string // e.g. https://us.api.blizzard.com
}

// RegionEndpoints returns the fixed production endpoints for "us" or "eu".
func RegionEndpoints(region string) (Endpoints, error) {
	switch region {
	case "us", "eu":
		return Endpoints{
			TokenURL: "https://oauth.battle.net/token",
			APIBase:  "https://" + region + ".api.blizzard.com",
		}, nil
	}
	return Endpoints{}, fmt.Errorf("unknown region %q (want us or eu)", region)
}

// parse checks that both endpoints are plain HTTPS URLs and returns them.
func (e Endpoints) parse() (token, api *url.URL, err error) {
	check := func(name, raw string, wantPath bool) (*url.URL, error) {
		u, err := url.Parse(raw)
		if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil ||
			u.RawQuery != "" || u.Fragment != "" || (!wantPath && u.Path != "" && u.Path != "/") {
			return nil, fmt.Errorf("invalid %s endpoint: must be a plain https URL", name)
		}
		return u, nil
	}
	if token, err = check("token", e.TokenURL, true); err != nil {
		return nil, nil, err
	}
	if api, err = check("API", e.APIBase, false); err != nil {
		return nil, nil, err
	}
	api.Path = ""
	return token, api, nil
}

// errRedirect is returned for any redirect: the Blizzard API never needs one,
// and following one could send the bearer token elsewhere.
var errRedirect = errors.New("the Blizzard API answered with a redirect; redirects are refused")

func refuseRedirect(*http.Request, []*http.Request) error { return errRedirect }

// guardTransport refuses any request that is not HTTPS to an allowed host.
type guardTransport struct {
	base  http.RoundTripper
	hosts map[string]bool
}

func (g *guardTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.URL.Scheme != "https" || !g.hosts[req.URL.Host] {
		if req.Body != nil {
			_ = req.Body.Close()
		}
		return nil, fmt.Errorf("blocked request to %s://%s: only the Blizzard API hosts are allowed", req.URL.Scheme, req.URL.Host)
	}
	return g.base.RoundTrip(req)
}
