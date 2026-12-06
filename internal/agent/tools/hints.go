package tools

var destructiveTools = map[string]bool{
	nameUpdatePanels:            true,
	nameUpdateDashboard:         true,
	nameRestoreDashboardVersion: true,
	nameUpdateAnnotation:        true,
	nameUpdateBlock:             true,
	nameArrangeBlocks:           true,
	nameUpdateObservation:       true,
	nameUpdateSavedSearch:       true,
	nameUpdateSavedAgent:        true,
	nameEditComment:             true,
	nameRenameFolder:            true,
	nameRenameRun:               true,
	nameDiscardBlock:            true,
	nameDiscardProposal:         true,
	nameMergeProposal:           true,
	nameSetHomeDashboard:        true,
	nameClearHomeDashboard:      true,
	nameCancelRun:               true,
	nameSetChatScope:            true,
	nameSetInboxItemDone:        true,
}
