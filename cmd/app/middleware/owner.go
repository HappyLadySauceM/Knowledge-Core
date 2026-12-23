package middleware

import (
	organization "github.com/HappyLadySauceM/Knowledge-Core/internal/organization/application"
	"github.com/gin-gonic/gin"
)

// SiteOwner resolves the site's storage scope from the authenticated owner.
// SiteOwner 仅从已验证的站主身份解析站点存储范围。
func SiteOwner(owners *organization.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		p, ok := RequirePrincipal(c)
		if !ok {
			return
		}
		sites, err := owners.List(c.Request.Context(), p.UserID)
		if err != nil {
			c.AbortWithStatus(503)
			return
		}
		if len(sites) != 1 || sites[0].Role != "owner" {
			c.AbortWithStatus(403)
			return
		}
		c.Set("site", sites[0].ID)
	}
}
