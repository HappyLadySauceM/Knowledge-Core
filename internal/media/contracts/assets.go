package contracts

import "context"

type AssetRequest struct{ ActorID, OrganizationID, ID string }
type Asset struct {
	SourceGroups                                      []string
	ID, OwnerID, Name, MIME, Kind, Visibility, Digest string
	Size, Generation                                  int64
}
type AssetMutation struct {
	SourceGroups                                        []string
	ActorID, OrganizationID, ID, Action, Name, UploadID string
	ExpectedGeneration                                  int64
}
type AssetReader interface {
	ReadAsset(context.Context, AssetRequest) (Asset, error)
}
type Assets interface {
	AssetReader
	ValidateAssetText(context.Context, string, string) error
	MutateAsset(context.Context, AssetMutation) (Asset, error)
}
type StageRequest struct {
	SourceGroups                                      []string
	ActorID, OrganizationID, TargetID, SourceID, Name string
	Text                                              *string
	ExpectedGeneration, ExpectedSourceGeneration      int64
	ConfirmPublicReplacement                          bool
}
type StagedAsset struct{ UploadID, AssetID string }
type Stager interface {
	PrepareAsset(context.Context, StageRequest) (StagedAsset, error)
	DiscardAsset(context.Context, string, string, string) error
}
