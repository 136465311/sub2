package routes

import (
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/handler"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestPoolDashboardRoutesAreRegisteredForUsersAndAdmins(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	handlers := mcpRouteHandlers()
	handlers.PoolDashboard = handler.NewPoolDashboardHandler(nil)
	rateLimiter := &middleware.PanelRateLimiter{}
	v1 := router.Group("/api/v1")
	RegisterUserRoutes(v1, handlers, middleware.JWTAuthMiddleware(mcpRouteNext), middleware.AuditLogMiddleware(mcpRouteNext), nil, rateLimiter)
	RegisterAdminRoutes(v1, handlers, middleware.AdminAuthMiddleware(mcpRouteNext), middleware.AuditLogMiddleware(mcpRouteNext), middleware.StepUpAuthMiddleware(mcpRouteNext), nil, rateLimiter)

	registered := make(map[string]bool)
	for _, route := range router.Routes() {
		registered[route.Method+" "+route.Path] = true
	}
	for _, endpoint := range []string{
		"GET /api/v1/user/pool-dashboard/access",
		"GET /api/v1/user/pool-dashboard/:groupId/usage",
		"POST /api/v1/user/pool-dashboard/:groupId/trace",
		"GET /api/v1/admin/groups/:id/pool-dashboard-grants",
		"PUT /api/v1/admin/groups/:id/pool-dashboard-grants",
	} {
		require.True(t, registered[endpoint], "missing route %s", endpoint)
	}
}
