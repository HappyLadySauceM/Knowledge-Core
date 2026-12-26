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
		siteID, err := owners.OwnedSiteID(c.Request.Context(), p.UserID)
		if err != nil {
			c.AbortWithStatus(503)
			return
		}
		if siteID == "" {
			c.AbortWithStatus(403)
			return
		}
		c.Set("site", siteID)
	}
}
