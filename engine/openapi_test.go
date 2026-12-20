package engine

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

// T11 bootstrap (11) + T12 LoginGate reads (24) = 35 operations.
// T13 must raise this to 68 and assert exact equality with all routes.
const openAPIOperationCount = 35

// loginGateOpenAPIOperations is the AuthModeLoginGate read group in engine/routes.go.
var loginGateOpenAPIOperations = []string{
	"GET /apis/web/v1/artist/{id}",
	"GET /apis/web/v1/artist/{id}/aliases",
	"GET /apis/web/v1/artist/{id}/interest",
	"GET /apis/web/v1/album/{id}",
	"GET /apis/web/v1/album/{id}/artists",
	"GET /apis/web/v1/album/{id}/aliases",
	"GET /apis/web/v1/album/{id}/interest",
	"GET /apis/web/v1/track/{id}",
	"GET /apis/web/v1/track/{id}/artists",
	"GET /apis/web/v1/track/{id}/aliases",
	"GET /apis/web/v1/track/{id}/interest",
	"GET /apis/web/v1/top/tracks",
	"GET /apis/web/v1/top/albums",
	"GET /apis/web/v1/top/artists",
	"GET /apis/web/v1/artist-countries",
	"GET /apis/web/v1/artist-countries/{country}/artists",
	"GET /apis/web/v1/listens",
	"GET /apis/web/v1/redirects",
	"GET /apis/web/v1/listen-activity",
	"GET /apis/web/v1/first-activity",
	"GET /apis/web/v1/now-playing",
	"GET /apis/web/v1/stats",
	"GET /apis/web/v1/search",
	"GET /apis/web/v1/summary",
}

var openAPIHTTPMethods = map[string]bool{
	"get":     true,
	"put":     true,
	"post":    true,
	"delete":  true,
	"options": true,
	"head":    true,
	"patch":   true,
	"trace":   true,
}

func loadOpenAPISpec(t *testing.T) map[string]any {
	t.Helper()

	data, err := os.ReadFile(filepath.Join("..", "api", "openapi.yaml"))
	require.NoError(t, err)

	var spec map[string]any
	require.NoError(t, yaml.Unmarshal(data, &spec))
	require.NotEmpty(t, spec)
	return spec
}

func openAPIOperations(t *testing.T, spec map[string]any) map[string]map[string]any {
	t.Helper()

	paths, ok := spec["paths"].(map[string]any)
	require.True(t, ok, "paths must be an object")

	ops := map[string]map[string]any{}
	for path, rawPathItem := range paths {
		pathItem, ok := rawPathItem.(map[string]any)
		require.True(t, ok, "path %s must be an object", path)
		for method, rawOp := range pathItem {
			if !openAPIHTTPMethods[strings.ToLower(method)] {
				continue
			}
			op, ok := rawOp.(map[string]any)
			require.True(t, ok, "operation %s %s must be an object", method, path)
			ops[strings.ToUpper(method)+" "+path] = op
		}
	}
	return ops
}

func chiAPIOperations(t *testing.T) map[string]bool {
	t.Helper()

	r, _, _ := newRouteAuthTest(t)
	ops := map[string]bool{}
	err := chi.Walk(r, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		if strings.HasPrefix(route, "/apis/") || strings.HasPrefix(route, "/image/") {
			ops[method+" "+route] = true
		}
		return nil
	})
	require.NoError(t, err)
	return ops
}

func assertInternalRefsResolve(t *testing.T, spec map[string]any) {
	t.Helper()

	var walk func(value any, path string)
	walk = func(value any, path string) {
		switch v := value.(type) {
		case map[string]any:
			for key, child := range v {
				if key == "$ref" {
					ref, ok := child.(string)
					require.True(t, ok, "$ref at %s must be a string", path)
					require.True(t, strings.HasPrefix(ref, "#/"), "$ref %q at %s must be internal", ref, path)
					resolveJSONPointer(t, spec, strings.TrimPrefix(ref, "#/"))
				}
				walk(child, path+"/"+key)
			}
		case []any:
			for i, child := range v {
				walk(child, fmt.Sprintf("%s/%d", path, i))
			}
		}
	}
	walk(spec, "#")
}

func resolveJSONPointer(t *testing.T, spec map[string]any, pointer string) {
	t.Helper()

	var current any = spec
	for _, part := range strings.Split(pointer, "/") {
		part = strings.ReplaceAll(strings.ReplaceAll(part, "~1", "/"), "~0", "~")
		obj, ok := current.(map[string]any)
		require.True(t, ok, "cannot resolve $ref #/%s: not an object at %q", pointer, part)
		next, ok := obj[part]
		require.True(t, ok, "cannot resolve $ref #/%s: missing %q", pointer, part)
		current = next
	}
}

func TestOpenAPISpecMatchesRoutes(t *testing.T) {
	spec := loadOpenAPISpec(t)

	t.Run("metadata and components", func(t *testing.T) {
		require.Equal(t, "3.1.0", spec["openapi"])

		info, ok := spec["info"].(map[string]any)
		require.True(t, ok, "info must be an object")
		assert.NotEmpty(t, info["title"])
		assert.NotEmpty(t, info["version"])

		components, ok := spec["components"].(map[string]any)
		require.True(t, ok, "components must be an object")

		schemas, ok := components["schemas"].(map[string]any)
		require.True(t, ok, "components.schemas must be an object")
		for _, name := range []string{"Error", "ImageList", "User", "ApiKey"} {
			assert.Contains(t, schemas, name)
		}

		schemes, ok := components["securitySchemes"].(map[string]any)
		require.True(t, ok, "components.securitySchemes must be an object")

		cookieAuth, ok := schemes["cookieAuth"].(map[string]any)
		require.True(t, ok, "cookieAuth must be defined")
		assert.Equal(t, "apiKey", cookieAuth["type"])
		assert.Equal(t, "cookie", cookieAuth["in"])
		assert.Equal(t, "koito_session", cookieAuth["name"])

		apiKeyAuth, ok := schemes["apiKeyAuth"].(map[string]any)
		require.True(t, ok, "apiKeyAuth must be defined")
		assert.Equal(t, "apiKey", apiKeyAuth["type"])
		assert.Equal(t, "header", apiKeyAuth["in"])
		assert.Equal(t, "Authorization", apiKeyAuth["name"])
		assert.Contains(t, apiKeyAuth["description"], "Token <key>")
	})

	ops := openAPIOperations(t, spec)

	t.Run("operation count", func(t *testing.T) {
		// T13: raise to 68 and assert exact equality with the router.
		require.Len(t, ops, openAPIOperationCount)
	})

	t.Run("operation structure", func(t *testing.T) {
		schemes, ok := spec["components"].(map[string]any)["securitySchemes"].(map[string]any)
		require.True(t, ok)

		ids := map[string]string{}
		for key, op := range ops {
			id, _ := op["operationId"].(string)
			require.NotEmpty(t, id, "%s missing operationId", key)
			assert.Regexp(t, `^[a-z][a-zA-Z0-9]*$`, id, "%s operationId must be camelCase", key)
			if prev, exists := ids[id]; exists {
				t.Errorf("duplicate operationId %q used by %s and %s", id, prev, key)
			}
			ids[id] = key

			tags, ok := op["tags"].([]any)
			require.True(t, ok, "%s tags must be a list", key)
			assert.NotEmpty(t, tags, "%s missing tags", key)
			assert.NotEmpty(t, op["summary"], "%s missing summary", key)

			responses, ok := op["responses"].(map[string]any)
			require.True(t, ok, "%s responses must be an object", key)
			require.NotEmpty(t, responses, "%s missing responses", key)
			for code, rawResp := range responses {
				resp, ok := rawResp.(map[string]any)
				require.True(t, ok, "%s %s response must be an object", key, code)
				assert.NotEmpty(t, resp["description"], "%s %s response missing description", key, code)
			}

			params, _ := op["parameters"].([]any)
			for _, rawParam := range params {
				param, ok := rawParam.(map[string]any)
				require.True(t, ok, "%s parameter must be an object", key)
				if param["in"] == "path" {
					assert.Equal(t, true, param["required"], "%s path parameter %v must be required", key, param["name"])
				}
			}

			security, ok := op["security"].([]any)
			require.True(t, ok, "%s security must be a list", key)
			for _, rawRequirement := range security {
				requirement, ok := rawRequirement.(map[string]any)
				require.True(t, ok, "%s security requirement must be an object", key)
				for schemeName := range requirement {
					assert.Contains(t, schemes, schemeName, "%s references unknown security scheme %q", key, schemeName)
				}
			}
		}
	})

	t.Run("login gate operations", func(t *testing.T) {
		expected := make(map[string]bool, len(loginGateOpenAPIOperations))
		for _, key := range loginGateOpenAPIOperations {
			expected[key] = true
			op, ok := ops[key]
			require.True(t, ok, "missing LoginGate operation %s", key)
			assert.Equal(t, "login-gate", op["x-koito-auth-mode"], "%s must declare x-koito-auth-mode", key)

			security, ok := op["security"].([]any)
			require.True(t, ok, "%s security must be a list", key)
			require.Len(t, security, 3, "%s must allow cookieAuth, apiKeyAuth and anonymous access", key)
			assert.True(t, hasSecurityRequirement(security, "cookieAuth"), "%s missing cookieAuth alternative", key)
			assert.True(t, hasSecurityRequirement(security, "apiKeyAuth"), "%s missing apiKeyAuth alternative", key)
			assert.True(t, hasEmptySecurityRequirement(security), "%s missing anonymous {} alternative", key)

			responses, ok := op["responses"].(map[string]any)
			require.True(t, ok, "%s responses must be an object", key)
			assert.Contains(t, responses, "401", "%s must document 401 when LoginGate is enabled", key)
		}

		for key, op := range ops {
			mode, _ := op["x-koito-auth-mode"].(string)
			if expected[key] {
				continue
			}
			assert.NotEqual(t, "login-gate", mode, "%s must not be marked as LoginGate", key)
		}
	})

	t.Run("internal refs resolve", func(t *testing.T) {
		assertInternalRefsResolve(t, spec)
	})

	t.Run("operations exist in router", func(t *testing.T) {
		routes := chiAPIOperations(t)
		for key := range ops {
			assert.Contains(t, routes, key, "operation %s is not registered in engine/routes.go", key)
		}
	})
}

func hasSecurityRequirement(security []any, scheme string) bool {
	for _, raw := range security {
		requirement, ok := raw.(map[string]any)
		if !ok || len(requirement) != 1 {
			continue
		}
		scopes, ok := requirement[scheme].([]any)
		if ok && len(scopes) == 0 {
			return true
		}
	}
	return false
}

func hasEmptySecurityRequirement(security []any) bool {
	for _, raw := range security {
		requirement, ok := raw.(map[string]any)
		if ok && len(requirement) == 0 {
			return true
		}
	}
	return false
}
