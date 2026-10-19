# Claude Eino 本地补丁

来源：`github.com/cloudwego/eino-ext/components/model/claude v0.1.26`，保留 Apache-2.0 LICENSE 和原始版权头。原模块校验：`h1:TTf4TtKnEVEj0CD4Dw/vD/UFVfQW89V7MCVN2nH5k7Q=`；go.mod 校验：`h1:uZAs2dFp/lSqk5kK3g3vNdsjUahVOAmcIOjo4VAYkQ4=`。此目录仅含该版本生产源文件、原模块依赖清单与本说明，主模块通过明确 replace 使用它。

唯一代码改动：`claude.go` 的 `ChatModel.Stream` 将后台协程合并片段时写入的具名返回变量 `err` 改为已有的协程局部 `err_`。原实现在协程写入和主调用 `return ..., nil` 写入 `err` 之间发生竞争，`go test -race ./internal/agent/infrastructure` 的三协议工具流用例可复现。不改变协议、参数、模型结果或回调语义，不通过锁、延迟或忽略 race 规避。

升级时比较上游修复；确认稳定版本包含等价修复且三协议/工具/取消/race 全部通过后，删除 replace 和此目录。不得把此补丁描述为未经修改的上游组件，不直接修改 Go 模块缓存。
