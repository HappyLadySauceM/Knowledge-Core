package collaboration

// @Summary List current readable groups
// @Description Lists only current human memberships; administrators do not bypass private groups.
// @Tags collaboration
// @Security SessionCookie
// @Param organization_id path string true "Organization ID"
// @Param q query string false "Name filter"
// @Param offset query int false "Offset"
// @Param limit query int false "Limit (maximum 100)"
// @Success 200 {object} common.BaseResponse{data=[]v1.GroupResponse}
// @Router /organizations/{organization_id}/groups [get]
func listContract() {}

// @Summary Create a persistent group
// @Tags collaboration
// @Security SessionCookie
// @Param organization_id path string true "Organization ID"
// @Param X-CSRF-Token header string true "Session CSRF token"
// @Param body body v1.GroupRequest true "Group and human/Agent participants"
// @Success 200 {object} common.BaseResponse{data=v1.GroupResponse}
// @Router /organizations/{organization_id}/groups [post]
func createContract() {}

// @Summary Read a group under current membership
// @Tags collaboration
// @Security SessionCookie
// @Param organization_id path string true "Organization ID"
// @Param group_id path string true "Group ID"
// @Success 200 {object} common.BaseResponse{data=v1.GroupResponse}
// @Router /organizations/{organization_id}/groups/{group_id} [get]
func getContract() {}

// @Summary Update group metadata and owner-managed readership
// @Tags collaboration
// @Security SessionCookie
// @Param organization_id path string true "Organization ID"
// @Param group_id path string true "Group ID"
// @Param X-CSRF-Token header string true "Session CSRF token"
// @Param body body v1.GroupRequest true "Expected version and configuration"
// @Success 200 {object} common.BaseResponse{data=v1.GroupResponse}
// @Router /organizations/{organization_id}/groups/{group_id} [patch]
func updateContract() {}

// @Summary Transfer group ownership to a current human participant
// @Tags collaboration
// @Security SessionCookie
// @Param organization_id path string true "Organization ID"
// @Param group_id path string true "Group ID"
// @Param X-CSRF-Token header string true "Session CSRF token"
// @Param body body v1.GroupOwnershipRequest true "Expected version and next human"
// @Success 200 {object} common.BaseResponse{data=v1.GroupResponse}
// @Router /organizations/{organization_id}/groups/{group_id}/ownership [post]
func transferContract() {}

// @Summary Read a bounded message page with current source authorization
// @Tags collaboration
// @Security SessionCookie
// @Param organization_id path string true "Organization ID"
// @Param group_id path string true "Group ID"
// @Param before query int false "Exclusive sequence boundary"
// @Param limit query int false "Maximum 100, default 50"
// @Success 200 {object} common.BaseResponse{data=[]v1.GroupMessageResponse}
// @Router /organizations/{organization_id}/groups/{group_id}/messages [get]
func messagesContract() {}

// @Summary Send a human message with pinned document and stable file references
// @Description Message, references and audit commit atomically. A client_key makes a retried send return the already committed message; agent mentions enqueue explicit delegated replies.
// @Tags collaboration
// @Security SessionCookie
// @Param organization_id path string true "Organization ID"
// @Param group_id path string true "Group ID"
// @Param X-CSRF-Token header string true "Session CSRF token"
// @Param body body v1.MessageRequest true "Message and explicit references"
// @Success 200 {object} common.BaseResponse{data=v1.GroupMessageResponse}
// @Router /organizations/{organization_id}/groups/{group_id}/messages [post]
func sendContract() {}

// @Summary Advance the current human read cursor without regression
// @Tags collaboration
// @Security SessionCookie
// @Param organization_id path string true "Organization ID"
// @Param group_id path string true "Group ID"
// @Param X-CSRF-Token header string true "Session CSRF token"
// @Param body body v1.ReadCursorRequest true "Known message sequence"
// @Success 200 {object} common.BaseResponse
// @Router /organizations/{organization_id}/groups/{group_id}/read [put]
func readContract() {}

// @Summary Pin a saved document revision and stable attachments
// @Description Replaces at most ten references (one document) under current source authorization and expected group version. Pins, asset protection and audit commit atomically; this grants no read authority.
// @Tags collaboration
// @Security SessionCookie
// @Param organization_id path string true "Organization ID"
// @Param group_id path string true "Group ID"
// @Param X-CSRF-Token header string true "Session CSRF token"
// @Param body body v1.GroupReferencesRequest true "Expected version and pinned references"
// @Success 200 {object} common.BaseResponse{data=v1.GroupResponse}
// @Router /organizations/{organization_id}/groups/{group_id}/resources [put]
func referencesContract() {}
