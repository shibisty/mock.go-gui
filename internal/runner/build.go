package runner

import (
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"mock/oauth2"
	"mock/openapi"
	"mock/postman"
	"mock/presets/github"
	"mock/presets/google"
	"mock/presets/openai"
	"mock/presets/stripe"

	"mock-studio/internal/workspace"
)

// Built is a server's handler, with the routes it answers.
type Built struct {
	Handler http.Handler
	// Routes describe what the server answers: "GET /pets/{id}", or a Postman example
	// "GET /users/{{id}} → 200 Found".
	Routes []string
}

func prismOptions(s *workspace.Server) openapi.Options {
	return openapi.Options{
		Dynamic:          s.Prism.Dynamic,
		Errors:           s.Prism.Errors,
		NoCORS:           !s.CORS,
		IgnoreExamples:   s.Prism.IgnoreExamples,
		Seed:             s.Prism.Seed,
		NoFillProperties: s.Prism.NoFillProperties,
	}
}

func operationRoutes(prefix string, ops []*openapi.Operation) []string {
	out := make([]string, len(ops))
	for i, op := range ops {
		out[i] = strings.ToUpper(op.Method) + " " + prefix + op.Path
	}
	return out
}

// Build makes the handler for a server's settings. doc is the server's document (OpenAPI,
// Postman); baseURL is the address the server listens on, which some presets put in their
// answers.
func Build(s *workspace.Server, doc []byte, baseURL string) (*Built, error) {
	switch s.Kind {
	case workspace.KindOpenAPI:
		m, err := openapi.New(doc, prismOptions(s))
		if err != nil {
			return nil, err
		}
		return &Built{Handler: m, Routes: operationRoutes("", m.Operations())}, nil
	case workspace.KindPostman:
		c, err := postman.Parse(doc)
		if err != nil {
			return nil, err
		}
		if s.Mode == workspace.ModePrism {
			m, err := openapi.New(c.JSON(), prismOptions(s))
			if err != nil {
				return nil, err
			}
			return &Built{Handler: m, Routes: operationRoutes("", m.Operations())}, nil
		}
		env := map[string]string{}
		for _, v := range s.Postman.Environment {
			if v.Key != "" {
				env[v.Key] = v.Value
			}
		}
		m, err := postman.NewPostmanMock(c, postman.MockOptions{
			Environment:  env,
			MatchBody:    s.Postman.MatchBody,
			MatchHeaders: s.Postman.MatchHeaders,
			Delay:        time.Duration(s.Postman.DelayMS) * time.Millisecond,
			NoCORS:       !s.CORS,
			Seed:         s.Postman.Seed,
		})
		if err != nil {
			return nil, err
		}
		return &Built{Handler: m, Routes: m.Examples()}, nil
	case workspace.KindPreset:
		return buildPreset(s, baseURL)
	}
	return nil, fmt.Errorf("unknown kind %q", s.Kind)
}

func buildPreset(s *workspace.Server, baseURL string) (*Built, error) {
	switch p := s.Preset; {
	case p == "stripe" || p == "stripe:beta":
		h, err := stripe.New(stripe.Options{Beta: p == "stripe:beta"})
		if err != nil {
			return nil, err
		}
		return &Built{Handler: h, Routes: []string{"* /v1/... (the Stripe API, as stripe-mock)"}}, nil
	case p == "openai":
		m, err := openai.New(prismOptions(s))
		if err != nil {
			return nil, err
		}
		return &Built{Handler: m, Routes: operationRoutes("", m.Operations())}, nil
	case p == "github":
		port := 0
		if i := strings.LastIndexByte(baseURL, ':'); i != -1 {
			_, _ = fmt.Sscan(baseURL[i+1:], &port)
		}
		h := github.NewServer(github.Options{Port: port, FixturesURL: baseURL})
		routes := []string{"GET /ping", "POST /fixtures {\"scenario\": \"<name>\"}"}
		scenarios := github.Scenarios()
		sort.Strings(scenarios)
		for _, sc := range scenarios {
			routes = append(routes, "scenario "+sc)
		}
		return &Built{Handler: h, Routes: routes}, nil
	case p == "oauth2":
		srv, err := oauth2.NewServer(oauth2.Options{})
		if err != nil {
			return nil, err
		}
		if _, err := srv.Issuer().Keys().Generate("RS256"); err != nil {
			return nil, err
		}
		srv.Issuer().SetURL(baseURL)
		return &Built{Handler: srv.Service(), Routes: []string{
			"GET /.well-known/openid-configuration", "GET /jwks", "POST /token", "GET /authorize",
			"GET /userinfo", "POST /revoke", "GET /endsession", "POST /introspect",
		}}, nil
	case p == "google:signin":
		h := google.NewSignIn(google.SignInOptions{BaseURL: baseURL})
		return &Built{Handler: h, Routes: []string{
			"GET /.well-known/openid-configuration", "GET /o/oauth2/v2/auth", "POST /token", "POST /device/code",
			"GET /tokeninfo", "POST /revoke", "GET /v1/userinfo", "GET /oauth2/v2/userinfo", "GET /oauth2/v3/certs", "GET /oauth2/v1/certs",
		}}, nil
	case strings.HasPrefix(p, "google:"):
		api, err := google.New(strings.TrimPrefix(p, "google:"), google.Options{Prism: prismOptions(s)})
		if err != nil {
			return nil, err
		}
		prefix := "/" + strings.TrimSuffix(api.ServicePath, "/")
		if prefix == "/" {
			prefix = ""
		}
		return &Built{Handler: api, Routes: operationRoutes(prefix, api.Operations())}, nil
	}
	return nil, errors.New("unknown preset " + s.Preset)
}

// Spec is the OpenAPI document of a server, for exporting it as a Postman collection: its
// own document, or the preset's specification. ok is false for servers without one.
func Spec(s *workspace.Server, doc []byte) (spec []byte, ok bool, err error) {
	switch s.Kind {
	case workspace.KindOpenAPI:
		return doc, true, nil
	case workspace.KindPreset:
		switch p := s.Preset; {
		case p == "stripe":
			return stripe.Spec(false), true, nil
		case p == "stripe:beta":
			return stripe.Spec(true), true, nil
		case p == "openai":
			return openai.Spec(), true, nil
		case strings.HasPrefix(p, "google:") && p != "google:signin":
			spec, err := google.OpenAPI(strings.TrimPrefix(p, "google:"))
			return spec, err == nil, err
		}
	}
	return nil, false, nil
}
