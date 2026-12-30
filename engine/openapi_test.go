package engine

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

const openAPIOperationCount = 72

var publicOpenAPIOperations = []string{
	"GET /image/{image_id}/{filename}",
	"GET /apis/web/v1/config",
	"GET /apis/web/v1/health",
	"POST /apis/web/v1/login",
	"POST /apis/web/v1/logout",
}

var listenBrainzOpenAPIOperations = []string{
	"POST /apis/listenbrainz/1/submit-listens",
	"GET /apis/listenbrainz/1/validate-token",
}

var sessionOrAPIKeyOpenAPIOperations = []string{
	"DELETE /apis/web/v1/artist/{id}",
	"DELETE /apis/web/v1/artist/{id}/aliases",
	"GET /apis/web/v1/artist/{id}/merge-preview",
	"POST /apis/web/v1/artist/{id}/merge",
	"POST /apis/web/v1/artist/{id}/aliases",
	"PATCH /apis/web/v1/artist/{id}",
	"PATCH /apis/web/v1/artist/{id}/image",
	"PATCH /apis/web/v1/artist/{id}/aliases/primary",
	"DELETE /apis/web/v1/album/{id}",
	"DELETE /apis/web/v1/album/{id}/aliases",
	"GET /apis/web/v1/album/{id}/merge-preview",
	"POST /apis/web/v1/album/{id}/merge",
	"POST /apis/web/v1/album/{id}/aliases",
	"PATCH /apis/web/v1/album/{id}",
	"PATCH /apis/web/v1/album/{id}/image",
	"PATCH /apis/web/v1/album/{id}/aliases/primary",
	"PATCH /apis/web/v1/album/{id}/artists/{artist_id}",
	"DELETE /apis/web/v1/track/{id}",
	"DELETE /apis/web/v1/track/{id}/aliases",
	"DELETE /apis/web/v1/track/{id}/artists/{artist_id}",
	"POST /apis/web/v1/track/{id}/merge",
	"POST /apis/web/v1/track/{id}/aliases",
	"POST /apis/web/v1/track/{id}/artists",
	"PATCH /apis/web/v1/track/{id}",
	"PATCH /apis/web/v1/track/{id}/aliases/primary",
	"PATCH /apis/web/v1/track/{id}/artists/{artist_id}",
	"POST /apis/web/v1/listens",
	"PATCH /apis/web/v1/redirects/{id}",
	"DELETE /apis/web/v1/redirects/{id}",
	"DELETE /apis/web/v1/listens/{id}",
	"DELETE /apis/web/v1/listens",
	"GET /apis/web/v1/user/apikeys",
	"POST /apis/web/v1/user/apikeys",
	"PATCH /apis/web/v1/user/apikeys/{id}",
	"DELETE /apis/web/v1/user/apikeys/{id}",
	"GET /apis/web/v1/user",
	"PATCH /apis/web/v1/user",
	"GET /apis/web/v1/export",
	"DELETE /apis/web/v1/data",
}

var loginGateOpenAPIOperations = []string{
	"GET /apis/web/v1/artist/{id}",
	"GET /apis/web/v1/artist/{id}/aliases",
	"GET /apis/web/v1/artist/{id}/interest",
	"GET /apis/web/v1/artist/{id}/resolution-candidates",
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
	"GET /apis/web/v1/artists/unresolved",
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

func resolveJSONPointer(t *testing.T, spec map[string]any, pointer string) any {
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
	return current
}

func resolveOpenAPIObject(t *testing.T, spec map[string]any, value any) map[string]any {
	t.Helper()

	obj, ok := value.(map[string]any)
	require.True(t, ok, "expected an object")
	if ref, ok := obj["$ref"].(string); ok {
		resolved, ok := resolveJSONPointer(t, spec, strings.TrimPrefix(ref, "#/")).(map[string]any)
		require.True(t, ok, "$ref %q must resolve to an object", ref)
		return resolved
	}
	return obj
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
		for _, name := range []string{"Error", "ImageList", "User", "ApiKey", "CreatedApiKey"} {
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
				param := resolveOpenAPIObject(t, spec, rawParam)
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

	t.Run("public operations", func(t *testing.T) {
		require.Len(t, publicOpenAPIOperations, 5)
		for _, key := range publicOpenAPIOperations {
			op, ok := ops[key]
			require.True(t, ok, "missing public operation %s", key)
			security, ok := op["security"].([]any)
			require.True(t, ok, "%s security must be a list", key)
			assert.Empty(t, security, "%s must declare security: []", key)
			_, hasMode := op["x-koito-auth-mode"]
			assert.False(t, hasMode, "%s must not declare x-koito-auth-mode", key)
		}
	})

	t.Run("session or api key operations", func(t *testing.T) {
		require.Len(t, sessionOrAPIKeyOpenAPIOperations, 39)
		for _, key := range sessionOrAPIKeyOpenAPIOperations {
			op, ok := ops[key]
			require.True(t, ok, "missing SessionOrAPIKey operation %s", key)
			security, ok := op["security"].([]any)
			require.True(t, ok, "%s security must be a list", key)
			require.Len(t, security, 2, "%s must allow exactly cookieAuth and apiKeyAuth", key)
			assert.True(t, hasSecurityRequirement(security, "cookieAuth"), "%s missing cookieAuth alternative", key)
			assert.True(t, hasSecurityRequirement(security, "apiKeyAuth"), "%s missing apiKeyAuth alternative", key)
			assert.False(t, hasEmptySecurityRequirement(security), "%s must not allow anonymous access", key)
			mode, _ := op["x-koito-auth-mode"].(string)
			assert.NotEqual(t, "login-gate", mode, "%s must not be marked as LoginGate", key)

			responses, ok := op["responses"].(map[string]any)
			require.True(t, ok, "%s responses must be an object", key)
			assert.Contains(t, responses, "401", "%s must document 401", key)
		}
	})

	t.Run("listenbrainz operations", func(t *testing.T) {
		require.Len(t, listenBrainzOpenAPIOperations, 2)
		for _, key := range listenBrainzOpenAPIOperations {
			op, ok := ops[key]
			require.True(t, ok, "missing ListenBrainz operation %s", key)
			security, ok := op["security"].([]any)
			require.True(t, ok, "%s security must be a list", key)
			require.Len(t, security, 1, "%s must require only apiKeyAuth", key)
			assert.True(t, hasSecurityRequirement(security, "apiKeyAuth"), "%s missing apiKeyAuth", key)
			assert.False(t, hasSecurityRequirement(security, "cookieAuth"), "%s must not accept cookieAuth", key)
			assert.False(t, hasEmptySecurityRequirement(security), "%s must not allow anonymous access", key)
			mode, _ := op["x-koito-auth-mode"].(string)
			assert.NotEqual(t, "login-gate", mode, "%s must not be marked as LoginGate", key)

			responses, ok := op["responses"].(map[string]any)
			require.True(t, ok, "%s responses must be an object", key)
			assert.Contains(t, responses, "401", "%s must document 401", key)
		}
	})

	t.Run("auth groups cover all operations", func(t *testing.T) {
		groups := map[string][]string{
			"public":            publicOpenAPIOperations,
			"login-gate":        loginGateOpenAPIOperations,
			"session-or-apikey": sessionOrAPIKeyOpenAPIOperations,
			"listenbrainz":      listenBrainzOpenAPIOperations,
		}
		seen := map[string]string{}
		for group, keys := range groups {
			for _, key := range keys {
				if prev, ok := seen[key]; ok {
					t.Errorf("operation %s appears in both %s and %s groups", key, prev, group)
				}
				seen[key] = group
				assert.Contains(t, ops, key, "group %s references missing operation %s", group, key)
			}
		}
		assert.Len(t, seen, openAPIOperationCount)
	})

	t.Run("api key one-time reveal contract", func(t *testing.T) {
		schemas := spec["components"].(map[string]any)["schemas"].(map[string]any)
		apiKeyProps := schemas["ApiKey"].(map[string]any)["properties"].(map[string]any)
		assert.NotContains(t, apiKeyProps, "key", "list metadata schema must not expose key")
		createdProps := schemas["CreatedApiKey"].(map[string]any)["properties"].(map[string]any)
		assert.Contains(t, createdProps, "key")
		createdRequired, ok := schemas["CreatedApiKey"].(map[string]any)["required"].([]any)
		require.True(t, ok)
		assert.Contains(t, createdRequired, "key")

		listOp := ops["GET /apis/web/v1/user/apikeys"]
		listResp := listOp["responses"].(map[string]any)["200"].(map[string]any)
		listSchema := listResp["content"].(map[string]any)["application/json"].(map[string]any)["schema"].(map[string]any)
		itemSchema := resolveOpenAPIObject(t, spec, listSchema["items"])
		assert.NotContains(t, itemSchema["properties"], "key")

		createOp := ops["POST /apis/web/v1/user/apikeys"]
		createResp := createOp["responses"].(map[string]any)["201"].(map[string]any)
		createSchema := resolveOpenAPIObject(t, spec, createResp["content"].(map[string]any)["application/json"].(map[string]any)["schema"])
		assert.Contains(t, createSchema["properties"], "key")
	})

	t.Run("merge preview contract", func(t *testing.T) {
		for path, wantOperationID := range map[string]string{
			"GET /apis/web/v1/artist/{id}/merge-preview": "previewArtistMerge",
			"GET /apis/web/v1/album/{id}/merge-preview":  "previewAlbumMerge",
		} {
			op, ok := ops[path]
			require.True(t, ok, "missing operation %s", path)
			assert.Equal(t, wantOperationID, op["operationId"], "%s operationId", path)
			responses, ok := op["responses"].(map[string]any)
			require.True(t, ok, "%s responses must be an object", path)
			for _, code := range []string{"200", "400", "401", "404", "500"} {
				assert.Contains(t, responses, code, "%s must document %s", path, code)
			}
		}

		schemas, ok := spec["components"].(map[string]any)["schemas"].(map[string]any)
		require.True(t, ok)
		for _, name := range []string{
			"MergePreview",
			"MergePreviewScope",
			"MergePreviewAlbum",
			"MergePreviewTrack",
			"MergePreviewMatchedTrack",
			"MergePreviewRedirect",
			"MergePreviewWarning",
			"MergePreviewAlbumMerge",
			"MergePreviewPair",
			"MergePreviewComponent",
			"AlbumMergeSelection",
		} {
			assert.Contains(t, schemas, name)
		}
		pairProps := schemas["MergePreviewPair"].(map[string]any)["properties"].(map[string]any)
		assert.Contains(t, pairProps["tier"].(map[string]any)["enum"], "hidden")
		componentProps := schemas["MergePreviewComponent"].(map[string]any)["properties"].(map[string]any)
		assert.Contains(t, componentProps["tier"].(map[string]any)["enum"], "hidden")
		mergeArtistProps := schemas["MergeArtistRequest"].(map[string]any)["properties"].(map[string]any)
		assert.Contains(t, mergeArtistProps, "album_merges")
		for _, field := range []string{"albums", "pairs", "components", "scope", "mode"} {
			previewProps := schemas["MergePreview"].(map[string]any)["properties"].(map[string]any)
			assert.Contains(t, previewProps, field)
		}
	})

	t.Run("deprecated delete listens", func(t *testing.T) {
		op, ok := ops["DELETE /apis/web/v1/listens"]
		require.True(t, ok, "missing deprecated DELETE /apis/web/v1/listens")
		assert.Equal(t, true, op["deprecated"], "DELETE /apis/web/v1/listens must be deprecated")

		byName := map[string]map[string]any{}
		params, _ := op["parameters"].([]any)
		for _, rawParam := range params {
			param := resolveOpenAPIObject(t, spec, rawParam)
			name, _ := param["name"].(string)
			byName[name] = param
		}
		for _, want := range []struct {
			name   string
			format string
		}{
			{name: "track_id", format: "int32"},
			{name: "unix", format: "int64"},
		} {
			param, ok := byName[want.name]
			require.True(t, ok, "DELETE /apis/web/v1/listens missing %s parameter", want.name)
			assert.Equal(t, "query", param["in"], "%s must be a query parameter", want.name)
			assert.Equal(t, true, param["required"], "%s must be required", want.name)
			schema, ok := param["schema"].(map[string]any)
			require.True(t, ok, "%s schema must be an object", want.name)
			assert.Equal(t, "integer", schema["type"], "%s must be an integer", want.name)
			assert.Equal(t, want.format, schema["format"], "%s has wrong format", want.name)
		}
	})

	t.Run("multipart image uploads", func(t *testing.T) {
		for _, key := range []string{
			"PATCH /apis/web/v1/artist/{id}/image",
			"PATCH /apis/web/v1/album/{id}/image",
		} {
			op, ok := ops[key]
			require.True(t, ok, "missing operation %s", key)
			requestBody, ok := op["requestBody"].(map[string]any)
			require.True(t, ok, "%s requestBody must be an object", key)
			content, ok := requestBody["content"].(map[string]any)
			require.True(t, ok, "%s requestBody content must be an object", key)
			media, ok := content["multipart/form-data"].(map[string]any)
			require.True(t, ok, "%s must define multipart/form-data content", key)
			schema := resolveOpenAPIObject(t, spec, media["schema"])
			props, ok := schema["properties"].(map[string]any)
			require.True(t, ok, "%s multipart schema must have properties", key)
			assert.Contains(t, props, "image_url", "%s must document image_url", key)
			assert.Contains(t, props, "image", "%s must document image", key)
		}
	})

	t.Run("export headers", func(t *testing.T) {
		op, ok := ops["GET /apis/web/v1/export"]
		require.True(t, ok, "missing GET /apis/web/v1/export")
		responses, ok := op["responses"].(map[string]any)
		require.True(t, ok)
		okResponse, ok := responses["200"].(map[string]any)
		require.True(t, ok)
		headers, ok := okResponse["headers"].(map[string]any)
		require.True(t, ok, "export 200 response must define headers")
		assert.Contains(t, headers, "Content-Disposition")
		content, ok := okResponse["content"].(map[string]any)
		require.True(t, ok)
		assert.Contains(t, content, "application/json")
	})

	t.Run("empty 204 and 201 responses", func(t *testing.T) {
		for key, op := range ops {
			responses, ok := op["responses"].(map[string]any)
			require.True(t, ok, "%s responses must be an object", key)
			if resp, ok := responses["204"].(map[string]any); ok {
				assert.NotContains(t, resp, "content", "%s 204 response must not define content", key)
			}
		}
		for _, key := range []string{
			"POST /apis/web/v1/artist/{id}/aliases",
			"POST /apis/web/v1/album/{id}/aliases",
			"POST /apis/web/v1/track/{id}/aliases",
			"POST /apis/web/v1/listens",
		} {
			op, ok := ops[key]
			require.True(t, ok, "missing operation %s", key)
			responses := op["responses"].(map[string]any)
			resp, ok := responses["201"].(map[string]any)
			require.True(t, ok, "%s must document 201", key)
			assert.NotContains(t, resp, "content", "%s 201 response must not define content", key)
		}
	})

	t.Run("path parameters match path template", func(t *testing.T) {
		paths, ok := spec["paths"].(map[string]any)
		require.True(t, ok)
		placeholderRe := regexp.MustCompile(`\{([^}]+)\}`)
		for path, rawItem := range paths {
			item, ok := rawItem.(map[string]any)
			require.True(t, ok, "path %s must be an object", path)

			pathLevel := map[string]map[string]any{}
			if rawParams, ok := item["parameters"].([]any); ok {
				for _, rawParam := range rawParams {
					param := resolveOpenAPIObject(t, spec, rawParam)
					if param["in"] == "path" {
						name, _ := param["name"].(string)
						assert.Equal(t, true, param["required"], "%s path-level path parameter %q must be required", path, name)
						pathLevel[name] = param
					}
				}
			}

			placeholders := map[string]bool{}
			for _, match := range placeholderRe.FindAllStringSubmatch(path, -1) {
				placeholders[match[1]] = true
			}

			for method, rawOp := range item {
				if !openAPIHTTPMethods[strings.ToLower(method)] {
					continue
				}
				op, ok := rawOp.(map[string]any)
				require.True(t, ok, "operation %s %s must be an object", method, path)

				params := map[string]map[string]any{}
				for name, param := range pathLevel {
					params[name] = param
				}
				if rawParams, ok := op["parameters"].([]any); ok {
					for _, rawParam := range rawParams {
						param := resolveOpenAPIObject(t, spec, rawParam)
						if param["in"] == "path" {
							name, _ := param["name"].(string)
							assert.Equal(t, true, param["required"], "%s %s path parameter %q must be required", strings.ToUpper(method), path, name)
							params[name] = param
						}
					}
				}
				for name := range placeholders {
					assert.Contains(t, params, name, "%s %s missing path parameter %q", strings.ToUpper(method), path, name)
				}
				for name := range params {
					assert.True(t, placeholders[name], "%s %s declares path parameter %q not present in path template", strings.ToUpper(method), path, name)
				}
			}
		}
	})

	t.Run("internal refs resolve", func(t *testing.T) {
		assertInternalRefsResolve(t, spec)
	})

	t.Run("operations match router exactly", func(t *testing.T) {
		routes := chiAPIOperations(t)
		var missing, extra []string
		for key := range routes {
			if _, ok := ops[key]; !ok {
				missing = append(missing, key)
			}
		}
		for key := range ops {
			if !routes[key] {
				extra = append(extra, key)
			}
		}
		sort.Strings(missing)
		sort.Strings(extra)
		assert.Empty(t, missing, "routes registered in engine/routes.go but missing from api/openapi.yaml: %v", missing)
		assert.Empty(t, extra, "operations in api/openapi.yaml not registered in engine/routes.go: %v", extra)
		assert.Equal(t, len(routes), len(ops))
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
