package auth

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/slashobserve/slashobserve/internal/forbidden"
)

func RequireRole(floor Role) gin.HandlerFunc {
	return func(c *gin.Context) {
		p, ok := FromContext(c.Request.Context())
		if ok && p.CLISession != "" && !personTokenReaches(floor) {
			refuseOutsideScope(c)
			return
		}
		if !ok || !reaches(p, floor) {
			c.AbortWithStatusJSON(http.StatusForbidden, forbidden.NeedsRole(string(neededRole(floor))))
			return
		}
		c.Next()
	}
}

func reaches(p Principal, floor Role) bool {
	switch floor {
	case RoleSignedIn:
		return true
	case RoleInstallAdmin:
		return p.InstallAdmin
	}
	return p.Role.AtLeast(floor)
}

func neededRole(floor Role) Role {
	if floor == RoleInstallAdmin {
		return RoleAdmin
	}
	return floor
}

type Routes struct {
	group *gin.RouterGroup
}

func NewRoutes(g *gin.RouterGroup) Routes {
	return Routes{group: g}
}

func (r Routes) Use(handlers ...gin.HandlerFunc) {
	r.group.Use(handlers...)
}

func (r Routes) GET(path string, floor Role, handlers ...gin.HandlerFunc) {
	r.handle(http.MethodGet, path, floor, handlers)
}

func (r Routes) POST(path string, floor Role, handlers ...gin.HandlerFunc) {
	r.handle(http.MethodPost, path, floor, handlers)
}

func (r Routes) PUT(path string, floor Role, handlers ...gin.HandlerFunc) {
	r.handle(http.MethodPut, path, floor, handlers)
}

func (r Routes) PATCH(path string, floor Role, handlers ...gin.HandlerFunc) {
	r.handle(http.MethodPatch, path, floor, handlers)
}

func (r Routes) DELETE(path string, floor Role, handlers ...gin.HandlerFunc) {
	r.handle(http.MethodDelete, path, floor, handlers)
}

func (r Routes) Group(path string, handlers ...gin.HandlerFunc) Routes {
	return Routes{group: r.group.Group(path, handlers...)}
}

func (r Routes) handle(method, path string, floor Role, handlers []gin.HandlerFunc) {
	r.group.Handle(method, path, append([]gin.HandlerFunc{RequireRole(floor)}, handlers...)...)
}
