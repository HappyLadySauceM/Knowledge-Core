package collaboration

import (
	v1 "github.com/HappyLadySauceM/Knowledge-Core/cmd/app/types/api/v1"
	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/types/common"
	app "github.com/HappyLadySauceM/Knowledge-Core/internal/collaboration/application"
	"github.com/gin-gonic/gin"
)

func (h handler) resources(c *gin.Context) {
	q, e := query(c)
	if e != nil {
		fail(c, e)
		return
	}
	var b v1.GroupReferencesRequest
	if !common.DecodeJSON(c, &b) {
		return
	}
	cmd := app.GroupReferencesCommand{OrganizationID: q.OrganizationID, ActorID: q.ActorID, GroupID: q.GroupID, ExpectedVersion: b.ExpectedVersion}
	for _, r := range b.References {
		cmd.References = append(cmd.References, app.Reference{Kind: r.Kind, ID: r.ID, Revision: r.Revision})
	}
	v, e := h.service.SetGroupReferences(c.Request.Context(), cmd)
	if e != nil {
		fail(c, e)
		return
	}
	common.Success(c, group(v))
}
