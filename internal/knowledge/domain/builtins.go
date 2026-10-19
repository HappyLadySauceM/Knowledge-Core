package domain

// BuiltinSkills is the immutable version-one registry; future changes must retain old revision content.
// BuiltinSkills 为不可变首版注册表；今后升级必须保留旧修订正文，不得重写已固定快照。
func BuiltinSkills() []Skill {
	values := []SkillState{
		{ID: "00000000-0000-4000-8000-000000000101", Name: "知识库写作", Description: "按当前授权和固定版本整理明确委托的文档。", Instruction: "先读取授权文档与基础版本，梳理证据，再修改草稿。冲突保留结果，仅在任务明确选择发布时公开。", Builtin: true},
		{ID: "00000000-0000-4000-8000-000000000102", Name: "文档校对", Description: "检查结构、措辞和论证，不扩大目标及操作。", Instruction: "检查结构、措辞与论证。记录不确定性，以授权工具直接编辑或提交提案。Skill 不授予目标、角色或额外工具权限。", Builtin: true},
		{ID: "00000000-0000-4000-8000-000000000103", Name: "素材整理", Description: "整理获授权附件，保持引用保护与安全预览边界。", Instruction: "检查附件类型、最新内容与引用。默认私有，替换公开素材须明确选择，不执行上传内容。只执行任务明确委托的目标和动作。", Builtin: true},
	}
	out := make([]Skill, 0, len(values))
	for _, v := range values {
		s, e := NewSkill(v)
		if e != nil {
			panic("invalid built-in Skill registry")
		}
		out = append(out, s)
	}
	return out
}
func BuiltinSkill(id string) (Skill, bool) {
	for _, v := range BuiltinSkills() {
		if v.Snapshot().ID == id {
			return v, true
		}
	}
	return Skill{}, false
}
