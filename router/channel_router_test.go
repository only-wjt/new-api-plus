package router

import (
	"net/http"
	"reflect"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/controller"
	"github.com/QuantumNous/new-api/service/authz"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestChannelHealthRoutesUseRequiredPermissions(t *testing.T) {
	readRoutes := []struct {
		path    string
		handler any
	}{
		{path: "/cooldown", handler: controller.GetChannelCooldowns},
		{path: "/health", handler: controller.GetChannelHealthStats},
	}
	for _, route := range readRoutes {
		assertChannelRoutePermission(t, http.MethodGet, route.path, authz.ChannelRead, route.handler)
	}

	assertChannelRoutePermission(t, http.MethodDelete, "/cooldown", authz.ChannelOperate, controller.ClearAllCooldowns)
	assertChannelRoutePermission(t, http.MethodDelete, "/cooldown/:id", authz.ChannelOperate, controller.ClearChannelCooldown)
}

func TestChannelHealthRoutesRejectUnauthorizedRoles(t *testing.T) {
	assert.False(t, authz.Can(0, common.RoleCommonUser, authz.ChannelRead))
	assert.False(t, authz.Can(0, common.RoleCommonUser, authz.ChannelOperate))
}

func TestChannelRoutesRegisterOnceWithoutConflict(t *testing.T) {
	seen := make(map[string]struct{}, len(channelPermissionRoutes))
	for _, route := range channelPermissionRoutes {
		key := route.method + " " + route.path
		_, duplicate := seen[key]
		assert.False(t, duplicate, "duplicate channel route %s", key)
		seen[key] = struct{}{}
	}

	gin.SetMode(gin.TestMode)
	engine := gin.New()
	api := engine.Group("/api")
	require.NotPanics(t, func() {
		registerChannelRoutes(api)
	})
}

func TestChannelStatusRoutesUseOperatePermission(t *testing.T) {
	assertChannelRoutePermission(t, http.MethodPost, "/:id/status", authz.ChannelOperate, controller.UpdateChannelStatus)
	assertChannelRoutePermission(t, http.MethodPost, "/status/batch", authz.ChannelOperate, controller.BatchUpdateChannelStatus)
	assertChannelRoutePermission(t, http.MethodPut, "/", authz.ChannelWrite, controller.UpdateChannel)
}

func TestChannelDeleteRoutesUseSensitiveWritePermission(t *testing.T) {
	assertChannelRoutePermission(t, http.MethodDelete, "/:id", authz.ChannelSensitiveWrite, controller.DeleteChannel)
	assertChannelRoutePermission(t, http.MethodPost, "/batch", authz.ChannelSensitiveWrite, controller.DeleteChannelBatch)
	assertChannelRoutePermission(t, http.MethodDelete, "/disabled", authz.ChannelSensitiveWrite, controller.DeleteDisabledChannel)
	assertChannelRoutePermission(t, http.MethodPut, "/", authz.ChannelWrite, controller.UpdateChannel)
	assertChannelRoutePermission(t, http.MethodPut, "/tag", authz.ChannelWrite, controller.EditTagChannels)
	assertChannelRoutePermission(t, http.MethodPost, "/batch/tag", authz.ChannelWrite, controller.BatchSetChannelTag)
}

func TestChannelStatusRoutesRegisterWithoutConflict(t *testing.T) {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	api := engine.Group("/api")

	require.NotPanics(t, func() {
		registerChannelRoutes(api)
	})
}

func assertChannelRoutePermission(t *testing.T, method string, path string, permission authz.Permission, handler any) {
	t.Helper()
	for _, route := range channelPermissionRoutes {
		if route.method == method && route.path == path {
			assert.Equal(t, permission, route.permission)
			assert.Equal(t, reflect.ValueOf(handler).Pointer(), reflect.ValueOf(route.handler).Pointer())
			return
		}
	}
	t.Fatalf("route %s %s not found", method, path)
}
