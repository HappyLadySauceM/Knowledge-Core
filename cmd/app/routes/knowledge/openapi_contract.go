package knowledge

// listDomains documents the bounded domain catalog.
// listDomains 记录有界领域目录。
// @Summary List knowledge domains
// @Tags Knowledge
// @Security SessionCookie
// @Param organization_id path string true "Organization ID"
// @Param offset query int false "Offset"
// @Param limit query int false "Limit, at most 100"
// @Success 200 {object} common.BaseResponse{data=[]v1.KnowledgeDomainResponse}
// @Router /organizations/{organization_id}/knowledge/domains [get]
func listDomains() {}

// createDomain documents human-maintained domain configuration.
// createDomain 记录人类维护的领域配置。
// @Summary Create knowledge domain
// @Tags Knowledge
// @Security SessionCookie
// @Param organization_id path string true "Organization ID"
// @Param X-CSRF-Token header string true "Session CSRF token"
// @Param body body v1.KnowledgeDomainRequest true "Domain configuration"
// @Success 200 {object} common.BaseResponse{data=v1.KnowledgeDomainResponse}
// @Router /organizations/{organization_id}/knowledge/domains [post]
func createDomain() {}

// updateDomain documents configuration CAS.
// updateDomain 记录配置 CAS。
// @Summary Update knowledge domain
// @Tags Knowledge
// @Security SessionCookie
// @Param organization_id path string true "Organization ID"
// @Param id path string true "Domain ID"
// @Param X-CSRF-Token header string true "Session CSRF token"
// @Param body body v1.KnowledgeDomainRequest true "Configuration and expected version"
// @Success 200 {object} common.BaseResponse{data=v1.KnowledgeDomainResponse}
// @Router /organizations/{organization_id}/knowledge/domains/{id} [patch]
func updateDomain() {}

// listEntries documents authorized knowledge filtering.
// listEntries 记录授权知识筛选。
// @Summary List knowledge entries
// @Tags Knowledge
// @Security SessionCookie
// @Param organization_id path string true "Organization ID"
// @Param domain_id query string false "Domain ID"
// @Param status query string false "active or disabled"
// @Param q query string false "Search"
// @Param offset query int false "Offset"
// @Param limit query int false "Limit, at most 100"
// @Success 200 {object} common.BaseResponse{data=[]v1.KnowledgeEntryResponse}
// @Router /organizations/{organization_id}/knowledge/entries [get]
func listEntries() {}

// getEntry documents current source authorization.
// getEntry 记录当前来源授权。
// @Summary Read knowledge entry and sources
// @Tags Knowledge
// @Security SessionCookie
// @Param organization_id path string true "Organization ID"
// @Param id path string true "Knowledge ID"
// @Success 200 {object} common.BaseResponse{data=v1.KnowledgeEntryResponse}
// @Router /organizations/{organization_id}/knowledge/entries/{id} [get]
func getEntry() {}

// entryVersions documents immutable history.
// entryVersions 记录不可变历史。
// @Summary List knowledge revisions
// @Tags Knowledge
// @Security SessionCookie
// @Param organization_id path string true "Organization ID"
// @Param id path string true "Knowledge ID"
// @Param offset query int false "Offset"
// @Param limit query int false "Limit, at most 100"
// @Success 200 {object} common.BaseResponse{data=[]v1.KnowledgeVersionResponse}
// @Router /organizations/{organization_id}/knowledge/entries/{id}/versions [get]
func entryVersions() {}

// entryStatus documents disabling without erasing history.
// entryStatus 记录停用且不删除历史。
// @Summary Set knowledge active status
// @Tags Knowledge
// @Security SessionCookie
// @Param organization_id path string true "Organization ID"
// @Param id path string true "Knowledge ID"
// @Param X-CSRF-Token header string true "Session CSRF token"
// @Param body body v1.KnowledgeStatusRequest true "Status and expected version"
// @Success 200 {object} common.BaseResponse{data=v1.KnowledgeEntryResponse}
// @Router /organizations/{organization_id}/knowledge/entries/{id}/status [post]
func entryStatus() {}

// restoreEntry documents append-only restoration.
// restoreEntry 记录追加式恢复。
// @Summary Restore historical knowledge as a new revision
// @Tags Knowledge
// @Security SessionCookie
// @Param organization_id path string true "Organization ID"
// @Param id path string true "Knowledge ID"
// @Param X-CSRF-Token header string true "Session CSRF token"
// @Param body body v1.KnowledgeRestoreRequest true "Historical revision and current knowledge/document versions"
// @Success 200 {object} common.BaseResponse{data=v1.KnowledgeEntryResponse}
// @Router /organizations/{organization_id}/knowledge/entries/{id}/restore [post]
func restoreEntry() {}

// entryFeedback documents durable human feedback.
// entryFeedback 记录持久人类反馈。
// @Summary List knowledge feedback
// @Tags Knowledge
// @Security SessionCookie
// @Param organization_id path string true "Organization ID"
// @Param id path string true "Knowledge ID"
// @Param offset query int false "Offset"
// @Param limit query int false "Limit, at most 100"
// @Success 200 {object} common.BaseResponse{data=[]v1.KnowledgeFeedbackResponse}
// @Router /organizations/{organization_id}/knowledge/entries/{id}/feedback [get]
func entryFeedback() {}

// postFeedback documents idempotent helpful votes and pending corrections.
// postFeedback 记录幂等有用反馈及待审纠错。
// @Summary Submit knowledge feedback without changing formal content
// @Tags Knowledge
// @Security SessionCookie
// @Param organization_id path string true "Organization ID"
// @Param id path string true "Knowledge ID"
// @Param X-CSRF-Token header string true "Session CSRF token"
// @Param body body v1.KnowledgeFeedbackRequest true "Pinned revision and feedback"
// @Success 200 {object} common.BaseResponse{data=v1.KnowledgeFeedbackResponse}
// @Router /organizations/{organization_id}/knowledge/entries/{id}/feedback [post]
func postFeedback() {}

// listSkills documents readable fixed-version instructions.
// listSkills 记录可读固定版本指令。
// @Summary List Skills
// @Tags Knowledge
// @Security SessionCookie
// @Param organization_id path string true "Organization ID"
// @Param domain_id query string false "Domain ID"
// @Param status query string false "active or disabled"
// @Param q query string false "Search"
// @Param offset query int false "Offset"
// @Param limit query int false "Limit, at most 100"
// @Success 200 {object} common.BaseResponse{data=[]v1.KnowledgeSkillResponse}
// @Router /organizations/{organization_id}/knowledge/skills [get]
func listSkills() {}

// getSkill documents current source checks.
// getSkill 记录当前来源检查。
// @Summary Read Skill and fixed knowledge references
// @Tags Knowledge
// @Security SessionCookie
// @Param organization_id path string true "Organization ID"
// @Param id path string true "Skill ID"
// @Success 200 {object} common.BaseResponse{data=v1.KnowledgeSkillResponse}
// @Router /organizations/{organization_id}/knowledge/skills/{id} [get]
func getSkill() {}

// createSkill documents explicit human maintenance.
// createSkill 记录显式人类维护。
// @Summary Create organization Skill
// @Tags Knowledge
// @Security SessionCookie
// @Param organization_id path string true "Organization ID"
// @Param X-CSRF-Token header string true "Session CSRF token"
// @Param body body v1.KnowledgeSkillRequest true "Instructions and pinned knowledge revisions"
// @Success 200 {object} common.BaseResponse{data=v1.KnowledgeSkillResponse}
// @Router /organizations/{organization_id}/knowledge/skills [post]
func createSkill() {}

// updateSkill documents independent revision CAS.
// updateSkill 记录独立修订 CAS。
// @Summary Update organization Skill
// @Tags Knowledge
// @Security SessionCookie
// @Param organization_id path string true "Organization ID"
// @Param id path string true "Skill ID"
// @Param X-CSRF-Token header string true "Session CSRF token"
// @Param body body v1.KnowledgeSkillRequest true "Instructions, references and expected version"
// @Success 200 {object} common.BaseResponse{data=v1.KnowledgeSkillResponse}
// @Router /organizations/{organization_id}/knowledge/skills/{id} [patch]
func updateSkill() {}

// skillVersions documents immutable instruction history.
// skillVersions 记录不可变指令历史。
// @Summary List Skill revisions
// @Tags Knowledge
// @Security SessionCookie
// @Param organization_id path string true "Organization ID"
// @Param id path string true "Skill ID"
// @Param offset query int false "Offset"
// @Param limit query int false "Limit, at most 100"
// @Success 200 {object} common.BaseResponse{data=[]v1.KnowledgeSkillResponse}
// @Router /organizations/{organization_id}/knowledge/skills/{id}/versions [get]
func skillVersions() {}

// skillStatus documents current execution eligibility.
// skillStatus 记录当前执行资格。
// @Summary Set Skill active status
// @Tags Knowledge
// @Security SessionCookie
// @Param organization_id path string true "Organization ID"
// @Param id path string true "Skill ID"
// @Param X-CSRF-Token header string true "Session CSRF token"
// @Param body body v1.KnowledgeStatusRequest true "Status and expected version"
// @Success 200 {object} common.BaseResponse{data=v1.KnowledgeSkillResponse}
// @Router /organizations/{organization_id}/knowledge/skills/{id}/status [post]
func skillStatus() {}

// restoreSkill documents append-only historical instructions.
// restoreSkill 记录追加式恢复历史指令。
// @Summary Restore Skill as a new revision
// @Tags Knowledge
// @Security SessionCookie
// @Param organization_id path string true "Organization ID"
// @Param id path string true "Skill ID"
// @Param X-CSRF-Token header string true "Session CSRF token"
// @Param body body v1.KnowledgeRestoreRequest true "Historical revision and expected version"
// @Success 200 {object} common.BaseResponse{data=v1.KnowledgeSkillResponse}
// @Router /organizations/{organization_id}/knowledge/skills/{id}/restore [post]
func restoreSkill() {}

// listCandidates documents source-filtered pending work.
// listCandidates 记录按来源过滤的待审工作。
// @Summary List knowledge candidates
// @Tags Knowledge
// @Security SessionCookie
// @Param organization_id path string true "Organization ID"
// @Param domain_id query string false "Domain ID"
// @Param status query string false "Candidate status"
// @Param offset query int false "Offset"
// @Param limit query int false "Limit, at most 100"
// @Success 200 {object} common.BaseResponse{data=[]v1.KnowledgeCandidateResponse}
// @Router /organizations/{organization_id}/knowledge/candidates [get]
func listCandidates() {}

// getCandidate documents current source revalidation.
// getCandidate 记录当前来源复核。
// @Summary Read review candidate
// @Tags Knowledge
// @Security SessionCookie
// @Param organization_id path string true "Organization ID"
// @Param id path string true "Candidate ID"
// @Success 200 {object} common.BaseResponse{data=v1.KnowledgeCandidateResponse}
// @Router /organizations/{organization_id}/knowledge/candidates/{id} [get]
func getCandidate() {}

// createCandidate documents manual entry, not simulated model extraction.
// createCandidate 记录人工录入，不冒充模型提炼。
// @Summary Register a sourced manual candidate
// @Tags Knowledge
// @Security SessionCookie
// @Param organization_id path string true "Organization ID"
// @Param X-CSRF-Token header string true "Session CSRF token"
// @Param body body v1.KnowledgeCandidateRequest true "Candidate and verifiable server message sources"
// @Success 200 {object} common.BaseResponse{data=v1.KnowledgeCandidateResponse}
// @Router /organizations/{organization_id}/knowledge/candidates [post]
func createCandidate() {}

// editCandidate documents local review CAS.
// editCandidate 记录本地审核 CAS。
// @Summary Edit candidate content or Skill instructions
// @Tags Knowledge
// @Security SessionCookie
// @Param organization_id path string true "Organization ID"
// @Param id path string true "Candidate ID"
// @Param X-CSRF-Token header string true "Session CSRF token"
// @Param body body v1.KnowledgeCandidateEditRequest true "Edited fields and expected version"
// @Success 200 {object} common.BaseResponse{data=v1.KnowledgeCandidateResponse}
// @Router /organizations/{organization_id}/knowledge/candidates/{id} [patch]
func editCandidate() {}

// approveCandidate documents one atomic review decision.
// approveCandidate 记录单次原子审核决定。
// @Summary Apply knowledge and optionally Skill without publication
// @Tags Knowledge
// @Security SessionCookie
// @Param organization_id path string true "Organization ID"
// @Param id path string true "Candidate ID"
// @Param X-CSRF-Token header string true "Session CSRF token"
// @Param body body v1.KnowledgeReviewRequest true "Decision and expected version"
// @Success 200 {object} common.BaseResponse{data=v1.KnowledgeCandidateResponse}
// @Router /organizations/{organization_id}/knowledge/candidates/{id}/approve [post]
func approveCandidate() {}

// rejectCandidate documents explicit rejection.
// rejectCandidate 记录显式驳回。
// @Summary Reject pending candidate or remaining Skill review
// @Tags Knowledge
// @Security SessionCookie
// @Param organization_id path string true "Organization ID"
// @Param id path string true "Candidate ID"
// @Param X-CSRF-Token header string true "Session CSRF token"
// @Param body body v1.KnowledgeRejectRequest true "Reason and expected version"
// @Success 200 {object} common.BaseResponse{data=v1.KnowledgeCandidateResponse}
// @Router /organizations/{organization_id}/knowledge/candidates/{id}/reject [post]
func rejectCandidate() {}

// recheckCandidate documents re-targeting against current bases.
// recheckCandidate 记录针对当前基础版的重新定位。
// @Summary Relocate or recheck candidate after conflict
// @Tags Knowledge
// @Security SessionCookie
// @Param organization_id path string true "Organization ID"
// @Param id path string true "Candidate ID"
// @Param X-CSRF-Token header string true "Session CSRF token"
// @Param body body v1.KnowledgeCandidateRecheckRequest true "Explicit targets and expected version"
// @Success 200 {object} common.BaseResponse{data=v1.KnowledgeCandidateResponse}
// @Router /organizations/{organization_id}/knowledge/candidates/{id}/recheck [post]
func recheckCandidate() {}

// readExtractionConfiguration documents the current site extraction agent.
// readExtractionConfiguration 记录当前站点提炼 Agent。
// @Summary Read extraction configuration
// @Tags Knowledge
// @Security SessionCookie
// @Param organization_id path string true "Organization ID"
// @Success 200 {object} common.BaseResponse{data=v1.KnowledgeExtractionConfigurationResponse}
// @Router /organizations/{organization_id}/knowledge/extraction/configuration [get]
func readExtractionConfiguration() {}

// saveExtractionConfiguration documents owner-only agent pinning with CAS.
// saveExtractionConfiguration 记录仅所有者可用的 Agent 固定与 CAS。
// @Summary Configure extraction agent
// @Tags Knowledge
// @Security SessionCookie
// @Param organization_id path string true "Organization ID"
// @Param X-CSRF-Token header string true "Session CSRF token"
// @Param body body v1.KnowledgeExtractionConfigurationRequest true "Agent ID and expected version"
// @Success 200 {object} common.BaseResponse{data=v1.KnowledgeExtractionConfigurationResponse}
// @Router /organizations/{organization_id}/knowledge/extraction/configuration [post]
func saveExtractionConfiguration() {}

// readQuietWindow documents the group opt-in state.
// readQuietWindow 记录群显式开启状态。
// @Summary Read group quiet window
// @Tags Knowledge
// @Security SessionCookie
// @Param organization_id path string true "Organization ID"
// @Param id path string true "Group ID"
// @Success 200 {object} common.BaseResponse{data=v1.KnowledgeQuietWindowResponse}
// @Router /organizations/{organization_id}/knowledge/groups/{id}/quiet-window [get]
func readQuietWindow() {}

// saveQuietWindow documents group-owner opt-in with recorded authorizer.
// saveQuietWindow 记录群主开启及授权人。
// @Summary Enable or disable group quiet window
// @Tags Knowledge
// @Security SessionCookie
// @Param organization_id path string true "Organization ID"
// @Param id path string true "Group ID"
// @Param X-CSRF-Token header string true "Session CSRF token"
// @Param body body v1.KnowledgeQuietWindowRequest true "Enabled flag and expected version"
// @Success 200 {object} common.BaseResponse{data=v1.KnowledgeQuietWindowResponse}
// @Router /organizations/{organization_id}/knowledge/groups/{id}/quiet-window [put]
func saveQuietWindow() {}

// listExtractions documents bounded extraction history.
// listExtractions 记录有界提炼历史。
// @Summary List extractions
// @Tags Knowledge
// @Security SessionCookie
// @Param organization_id path string true "Organization ID"
// @Param id query string false "Filter by readable group ID"
// @Param offset query int false "Offset"
// @Param limit query int false "Limit, at most 100"
// @Success 200 {object} common.BaseResponse{data=[]v1.KnowledgeExtractionResponse}
// @Router /organizations/{organization_id}/knowledge/extractions [get]
func listExtractions() {}

// requestExtraction documents explicit manual or due quiet trigger.
// requestExtraction 记录显式手工或到期安静窗口触发。
// @Summary Request extraction
// @Tags Knowledge
// @Security SessionCookie
// @Param organization_id path string true "Organization ID"
// @Param X-CSRF-Token header string true "Session CSRF token"
// @Param body body v1.KnowledgeExtractionRequest true "Group and trigger"
// @Success 200 {object} common.BaseResponse{data=v1.KnowledgeExtractionResponse}
// @Router /organizations/{organization_id}/knowledge/extractions [post]
func requestExtraction() {}

// readExtraction documents one extraction record.
// readExtraction 记录单次提炼记录。
// @Summary Read extraction
// @Tags Knowledge
// @Security SessionCookie
// @Param organization_id path string true "Organization ID"
// @Param id path string true "Extraction ID"
// @Success 200 {object} common.BaseResponse{data=v1.KnowledgeExtractionResponse}
// @Router /organizations/{organization_id}/knowledge/extractions/{id} [get]
func readExtraction() {}
