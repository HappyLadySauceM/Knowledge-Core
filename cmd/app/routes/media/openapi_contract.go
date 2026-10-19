package media

import (
	v1 "github.com/HappyLadySauceM/Knowledge-Core/cmd/app/types/api/v1"
	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/types/common"
)

var _ common.BaseResponse

// listContract documents paged authorized metadata, never object keys.
// listContract 声明分页授权元数据，不返回对象键。
// @Summary 列出可读附件
// @Tags media
// @Produce json
// @Security SessionCookie
// @Param organization_id path string true "Organization"
// @Param offset query int false "Offset" minimum(0)
// @Param limit query int false "Limit" minimum(1) maximum(100) default(50)
// @Param q query string false "Name search"
// @Param kind query string false "Kind" Enums(image,document,archive,other)
// @Param visibility query string false "Visibility" Enums(public,private)
// @Success 200 {object} common.BaseResponse{data=[]v1.AssetResponse}
// @Failure 400,401,403,503 {object} common.BaseResponse
// @Router /api/v1/organizations/{organization_id}/files [get]
func listContract() {}

// getContract documents an authorized attachment snapshot.
// getContract 声明经过授权的附件快照。
// @Summary 读取附件元数据
// @Tags media
// @Produce json
// @Security SessionCookie
// @Param organization_id path string true "Organization"
// @Param id path string true "Attachment"
// @Success 200 {object} common.BaseResponse{data=v1.AssetResponse}
// @Failure 400,401,403,404,503 {object} common.BaseResponse
// @Router /api/v1/organizations/{organization_id}/files/{id} [get]
func getContract() {}

// referencesContract hides unreadable consumer identities.
// referencesContract 隐藏不可读的消费方身份。
// @Summary 读取可见引用位置
// @Tags media
// @Produce json
// @Security SessionCookie
// @Param organization_id path string true "Organization"
// @Param id path string true "Attachment"
// @Success 200 {object} common.BaseResponse{data=[]v1.AssetReferenceResponse}
// @Failure 401,403,404,503 {object} common.BaseResponse
// @Router /api/v1/organizations/{organization_id}/files/{id}/references [get]
func referencesContract() {}

// beginContract reserves logical and staging capacity before transfer.
// beginContract 在传输前预留逻辑及暂存容量。
// @Summary 预留上传或同 ID 覆盖
// @Tags media
// @Accept json
// @Produce json
// @Security SessionCookie
// @Param organization_id path string true "Organization"
// @Param X-CSRF-Token header string true "CSRF token"
// @Param request body v1.UploadRequest true "Name, actual size and optional replacement generation"
// @Success 200 {object} common.BaseResponse{data=v1.UploadResponse}
// @Failure 400,401,403,404,409,503 {object} common.BaseResponse
// @Router /api/v1/organizations/{organization_id}/uploads [post]
func beginContract(_ v1.UploadRequest) {}

// beginBatchContract returns each reservation result without claiming all-or-nothing uploads.
// beginBatchContract 返回逐项预留结果，不声称整批上传原子完成。
// @Summary 批量预留（最多 30 个、总计 100 MiB）
// @Tags media
// @Accept json
// @Produce json
// @Security SessionCookie
// @Param organization_id path string true "Organization"
// @Param X-CSRF-Token header string true "CSRF token"
// @Param request body v1.UploadBatchRequest true "Files"
// @Success 200 {object} common.BaseResponse{data=[]v1.UploadItemResponse}
// @Failure 400,401,403,503 {object} common.BaseResponse
// @Router /api/v1/organizations/{organization_id}/uploads/batch [post]
func beginBatchContract(_ v1.UploadBatchRequest) {}

// transferContract consumes a single reservation and rechecks its authority after streaming.
// transferContract 消费单次预留，并在流传输后复核授权。
// @Summary 传输原始字节并登记附件
// @Tags media
// @Accept octet-stream
// @Produce json
// @Security SessionCookie
// @Param organization_id path string true "Organization"
// @Param upload_id path string true "Reservation"
// @Param X-CSRF-Token header string true "CSRF token"
// @Param request body string true "Exact reserved byte length; default maximum 20 MiB"
// @Success 200 {object} common.BaseResponse{data=v1.AssetResponse}
// @Failure 400,401,403,404,409,413,503,504 {object} common.BaseResponse
// @Router /api/v1/organizations/{organization_id}/uploads/{upload_id}/bytes [put]
func transferContract() {}

// cancelContract releases the logical reservation; bytes already committed are not rolled back.
// cancelContract 释放逻辑预留；已提交字节不会回滚。
// @Summary 取消未完成上传
// @Tags media
// @Produce json
// @Security SessionCookie
// @Param organization_id path string true "Organization"
// @Param upload_id path string true "Reservation"
// @Param X-CSRF-Token header string true "CSRF token"
// @Success 200 {object} common.BaseResponse
// @Failure 400,401,403,404,503 {object} common.BaseResponse
// @Router /api/v1/organizations/{organization_id}/uploads/{upload_id} [delete]
func cancelContract() {}

// updateContract applies one generation-checked metadata change.
// updateContract 应用一次代次校验后的元数据变更。
// @Summary 重命名或切换可见性
// @Tags media
// @Accept json
// @Produce json
// @Security SessionCookie
// @Param organization_id path string true "Organization"
// @Param id path string true "Attachment"
// @Param X-CSRF-Token header string true "CSRF token"
// @Param request body v1.AssetMutationRequest true "Expected generation and name or visibility"
// @Success 200 {object} common.BaseResponse{data=v1.AssetResponse}
// @Failure 400,401,403,404,409,503 {object} common.BaseResponse
// @Router /api/v1/organizations/{organization_id}/files/{id} [patch]
func updateContract(_ v1.AssetMutationRequest) {}

// removeContract refuses removal while any consumer still references the attachment.
// removeContract 在任何消费方仍引用附件时拒绝删除。
// @Summary 删除无引用附件
// @Tags media
// @Accept json
// @Produce json
// @Security SessionCookie
// @Param organization_id path string true "Organization"
// @Param id path string true "Attachment"
// @Param X-CSRF-Token header string true "CSRF token"
// @Param request body v1.AssetMutationRequest true "Expected generation"
// @Success 200 {object} common.BaseResponse
// @Failure 400,401,403,404,409,503 {object} common.BaseResponse
// @Router /api/v1/organizations/{organization_id}/files/{id} [delete]
func removeContract(_ v1.AssetMutationRequest) {}

// batchContract records per-item results and does not hide partial failures.
// batchContract 记录逐项结果，不隐藏部分失败。
// @Summary 批量删除或切换可见性（最多 30 项）
// @Tags media
// @Accept json
// @Produce json
// @Security SessionCookie
// @Param organization_id path string true "Organization"
// @Param X-CSRF-Token header string true "CSRF token"
// @Param request body v1.AssetBatchRequest true "Action and expected generations"
// @Success 200 {object} common.BaseResponse{data=[]v1.AssetBatchResult}
// @Failure 400,401,403,503 {object} common.BaseResponse
// @Router /api/v1/organizations/{organization_id}/files/batch [post]
func batchContract(_ v1.AssetBatchRequest) {}

// bytesContract uses authenticated reads and standard conditional Range semantics.
// bytesContract 使用认证读取及标准条件 Range 语义。
// @Summary 下载或预览可读附件
// @Tags media
// @Security SessionCookie
// @Param organization_id path string true "Organization"
// @Param id path string true "Attachment"
// @Param Range header string false "Byte range"
// @Success 200,206,304 {file} binary
// @Failure 401,403,404,416,503 {object} common.BaseResponse
// @Router /api/v1/organizations/{organization_id}/files/{id}/bytes [get]
func bytesContract() {}

// publicBytesContract revalidates current visibility even for conditional requests.
// publicBytesContract 即使条件请求也复核当前可见性。
// @Summary 读取当前公开附件
// @Tags media
// @Param id path string true "Attachment"
// @Param Range header string false "Byte range"
// @Success 200,206,304 {file} binary
// @Failure 404,416,503 {object} common.BaseResponse
// @Router /api/v1/files/{id}/bytes [get]
func publicBytesContract() {}
