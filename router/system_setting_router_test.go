package router

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/gin-contrib/sessions"
	"github.com/gin-contrib/sessions/cookie"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSystemSettingRoutesRequireRootAndReachControllers(t *testing.T) {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	engine.Use(sessions.Sessions("session", cookie.NewStore([]byte("system-setting-route-test"))))
	engine.Use(func(c *gin.Context) {
		c.Set(string(constant.ContextKeyAuditLogged), true)
		c.Next()
	})
	engine.GET("/login/:role", func(c *gin.Context) {
		role := common.RoleCommonUser
		switch c.Param("role") {
		case "admin":
			role = common.RoleAdminUser
		case "root":
			role = common.RoleRootUser
		}
		session := sessions.Default(c)
		session.Set("username", c.Param("role"))
		session.Set("role", role)
		session.Set("id", role)
		session.Set("status", common.UserStatusEnabled)
		session.Set("group", "default")
		require.NoError(t, session.Save())
		c.Status(http.StatusNoContent)
	})
	registerSystemSettingRoutes(engine.Group("/api"))

	clients := map[string]*http.Client{"anonymous": {}}
	for _, role := range []string{"user", "admin", "root"} {
		jar := newTestCookieJar()
		client := &http.Client{Jar: jar, Transport: localRoundTripper{handler: engine}}
		response, err := client.Get("http://example.test/login/" + role)
		require.NoError(t, err)
		require.Equal(t, http.StatusNoContent, response.StatusCode)
		clients[role] = client
	}
	clients["anonymous"].Transport = localRoundTripper{handler: engine}

	routes := []struct {
		method       string
		path         string
		rootStatus   int
		rootContains string
	}{
		{http.MethodGet, "/api/concurrency/setting", http.StatusOK, `"free_default"`},
		{http.MethodPut, "/api/concurrency/setting", http.StatusBadRequest, "无效的请求参数"},
		{http.MethodGet, "/api/time-dynamic-ratio/", http.StatusOK, `"rules"`},
		{http.MethodPut, "/api/time-dynamic-ratio/", http.StatusBadRequest, "请求参数无效"},
		{http.MethodGet, "/api/region-block/", http.StatusOK, `"countries"`},
		{http.MethodPut, "/api/region-block/", http.StatusOK, "无效的请求参数"},
	}

	for _, route := range routes {
		t.Run(route.method+" "+route.path, func(t *testing.T) {
			for _, role := range []string{"anonymous", "user", "admin"} {
				response, body := performSystemSettingRequest(t, clients[role], role, route.method, route.path)
				assert.NotContains(t, body, route.rootContains)
				if role == "anonymous" {
					assert.Equal(t, http.StatusUnauthorized, response.StatusCode)
				} else {
					assert.Contains(t, body, "auth.insufficient_privilege")
				}
			}

			response, body := performSystemSettingRequest(t, clients["root"], "root", route.method, route.path)
			assert.Equal(t, route.rootStatus, response.StatusCode)
			assert.Contains(t, body, route.rootContains)
		})
	}
}

type localRoundTripper struct{ handler http.Handler }

func (transport localRoundTripper) RoundTrip(request *http.Request) (*http.Response, error) {
	recorder := httptest.NewRecorder()
	transport.handler.ServeHTTP(recorder, request)
	return recorder.Result(), nil
}

type testCookieJar struct{ cookies []*http.Cookie }

func newTestCookieJar() *testCookieJar                                   { return &testCookieJar{} }
func (jar *testCookieJar) SetCookies(_ *url.URL, cookies []*http.Cookie) { jar.cookies = cookies }
func (jar *testCookieJar) Cookies(_ *url.URL) []*http.Cookie             { return jar.cookies }

func performSystemSettingRequest(t *testing.T, client *http.Client, role, method, path string) (*http.Response, string) {
	t.Helper()
	request, err := http.NewRequest(method, "http://example.test"+path, strings.NewReader("{"))
	require.NoError(t, err)
	if role != "anonymous" {
		roleID := common.RoleCommonUser
		if role == "admin" {
			roleID = common.RoleAdminUser
		} else if role == "root" {
			roleID = common.RoleRootUser
		}
		request.Header.Set("New-Api-User", strconv.Itoa(roleID))
	}
	response, err := client.Do(request)
	require.NoError(t, err)
	defer response.Body.Close()
	bodyBytes, err := io.ReadAll(response.Body)
	require.NoError(t, err)
	return response, string(bodyBytes)
}
