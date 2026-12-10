package tools

var moduleTools = map[string]bool{
	nameDraftAgent:      true,
	nameDraftQuery:      true,
	nameClaimDraft:      true,
	nameFinishDraft:     true,
	nameClaimModelList:  true,
	nameFinishModelList: true,
	nameListModels:      true,
}

func (t Tool) Module() bool { return moduleTools[t.Name] }
