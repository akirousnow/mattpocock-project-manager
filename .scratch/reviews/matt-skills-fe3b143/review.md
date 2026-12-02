---
template: doc
theme: paper
title: Matt skills 工程阅读 GUI 审查
file: matt-skills-gui-review-fe3b143
lang: zh
source: mattpocock/skills@fe3b143
---
当前实现有 11 项待处理发现。其中 2 项 P1，分别涉及依赖计算和严格只读约定。应用源码保持审查开始时的状态。

## A 审查范围

审查对象是当前工作区全貌，包含已有的 Git 浏览器未提交改动。本地 HEAD 为 `0154bdb`，完整内容哈希见同目录的 manifest.json。

事实来源是[真实上游提交 fe3b143](https://github.com/mattpocock/skills/tree/fe3b143d813e0d9f0b22531e4e4c5f239745d643)，以及本地 .scratch/mattpocock-pm/spec.md 和两份 ADR。

| 轴 | 发现数 | 最高优先级 | 最高优先级的问题 |
| --- | --- | --- | --- |
| Spec 与上游约定 | 5 | P1 | 票名中的版本数字变成依赖 |
| 正确性与阅读交互 | 6 | P1 | 查看补丁会写入 partial clone 的对象库 |

P1 建议先修复。P2 包含兼容性问题和明确标注的交互判断。

本地 Markdown 工程属于 v1 范围。GitHub 和 GitLab issue 集成已由 ADR-0002 排除，本次不将其列为缺失功能。

## B Spec 与上游约定

| 编号 | 级别 | 触发条件与实际结果 | 位置与修复方向 |
| --- | --- | --- | --- |
| S1 | P1，明确上游约定 | `Blocked by: 01: Add OAuth 2.0` 得到依赖 `[1, 2]`。01 已解决且 02 不存在时，下游仍为 Blocked。 | [parser.go:240](/home/yee/work/self/mattpocock-project-manager/internal/model/parser.go:240)。只读取每条引用的编号，保留票名中的数字。 |
| S2 | P2，Markdown 兼容性 | `__Status:__ resolved` 解析成 `__ resolved`。已完成票因此进入 Frontier。 | [parser.go:187](/home/yee/work/self/mattpocock-project-manager/internal/model/parser.go:187)。统一处理星号和下划线粗体。 |
| S3 | P2，自定义标签兼容性 | 若自定义 wontfix 标签名为 `resolved`，Wayfinder 的同名生命周期状态会被覆盖。前置票显示 Resolved，下游却保持 Blocked。 | [parser.go:151](/home/yee/work/self/mattpocock-project-manager/internal/model/parser.go:151)。将 Wayfinder 生命周期与 triage 标签分开解析。 |
| S4 | P2，Markdown 兼容性 | GLOSSARY-MAP 使用引用式链接时，context 的词汇表和 ADR 均漏载。复现中应有 2 份词汇表和 1 份 ADR，实际为 1 和 0。 | [loader.go:336](/home/yee/work/self/mattpocock-project-manager/internal/model/loader.go:336)。使用 Markdown 链接解析结果，并让刷新复用该结果。 |
| S5 | P2，明确上游约定 | 验收项已经完成后，在 `## Comments` 追加待办。验收进度从 1/1 变成 1/2。 | [parser.go:140](/home/yee/work/self/mattpocock-project-manager/internal/model/parser.go:140)。将评论历史排除出验收统计。 |

S1 的依据是 [to-tickets 的本地票据格式](https://github.com/mattpocock/skills/blob/fe3b143d813e0d9f0b22531e4e4c5f239745d643/skills/engineering/to-tickets/SKILL.md#L75)。该格式明确允许依赖编号携带票名。

S3、S5 的依据是[本地 tracker 模板](https://github.com/mattpocock/skills/blob/fe3b143d813e0d9f0b22531e4e4c5f239745d643/skills/engineering/setup-matt-pocock-skills/issue-tracker-local.md#L11)。模板分别定义了评论区、Wayfinder 的 claimed 和 resolved 状态。

S2 检查本地 spec 对粗体元数据的兼容承诺。S4 检查标准 Markdown 引用式链接。上游的 [Glossary Map 示例](https://github.com/mattpocock/skills/blob/fe3b143d813e0d9f0b22531e4e4c5f239745d643/skills/engineering/domain-modeling/GLOSSARY-FORMAT.md#L37)使用 inline 链接，并未明确要求引用式链接。

## C 只读约束与 Git 正确性

| 编号 | 级别 | 触发条件与实际结果 | 位置与修复方向 |
| --- | --- | --- | --- |
| C1 | P1，违反 ADR-0002 | 在缺少 blob 的 partial clone 中查看补丁，Git 按需下载对象。实验中 .git/objects/pack 的文件数从 4 变成 8。 | [git.go:288](/home/yee/work/self/mattpocock-project-manager/internal/model/git.go:288)。Git 调用需禁用按需抓取，并明确显示缺失内容。 |
| C2 | P2，文件路径错误 | 默认 quotePath 配置下，`设计.md` 变成八进制转义字符串。普通文件 `before -> after.md` 又被截成 after.md。两者的内容预览均为空。 | [git.go:357](/home/yee/work/self/mattpocock-project-manager/internal/model/git.go:357)。使用 porcelain 的 NUL 协议，保留字面路径。 |
| C3 | P2，自动刷新漏检 | 未暂存源码、已打开的附属 Markdown、深层 branch ref 都可能变化而签名不变。轮询和窗口聚焦继续展示旧内容，Git Status 甚至保持 clean。 | [loader.go:115](/home/yee/work/self/mattpocock-project-manager/internal/model/loader.go:115)、[state.go:505](/home/yee/work/self/mattpocock-project-manager/internal/uiapp/state.go:505)。覆盖当前文档、工作树状态和相关 ref。 |
| C4 | P2，分支详情错误 | 在 Branches 选中 HEAD 历史之外的 side 分支，再按 F5。高亮仍是 side，详情却变成 main 的 base 提交。 | [state.go:916](/home/yee/work/self/mattpocock-project-manager/internal/uiapp/state.go:916)。刷新后从选中分支恢复详情。 |

C1 的实验只使用本机临时 origin。没有访问外部远程仓库。原调用仅设置 `--no-optional-locks`，这个选项不能禁止按需抓取。

同一项检查在设置 `GIT_NO_LAZY_FETCH=1` 后通过。这证明禁用按需抓取可阻止该次对象写入。缺失对象的 UI 提示仍需另外处理。

C3 的 branch 实验采用 `feature/team/foo`。单层 `feature/foo` 的更新能由目录 mtime 检出，未将其误报为失败。

## D 阅读交互

| 编号 | 级别 | 当前行为 | 建议行为 |
| --- | --- | --- | --- |
| C5 | P2，交互一致性判断 | 搜索只剩 02，详情仍为 01。筛选结果为空时，旧票详情也继续显示。 | 列表与详情保持一致，或明确显示详情来自保留选择。 |
| C6 | P2，部分规范与交互判断 | 相对链接跳到已知 Glossary 或 ADR 后没有返回按钮。普通文档连续打开 A、B 后，返回直接回原 tab。 | 保存来源与阅读历史，让返回恢复上一份文档。 |

C5 位于 [state.go:230](/home/yee/work/self/mattpocock-project-manager/internal/uiapp/state.go:230) 和 [state.go:393](/home/yee/work/self/mattpocock-project-manager/internal/uiapp/state.go:393)。C6 位于 [state.go:549](/home/yee/work/self/mattpocock-project-manager/internal/uiapp/state.go:549) 和 [view.go:697](/home/yee/work/self/mattpocock-project-manager/internal/uiapp/view.go:697)。

![原生窗口中，搜索只剩 02，详情仍显示 01。](/home/yee/work/self/mattpocock-project-manager/.scratch/reviews/matt-skills-fe3b143/captures/native-search-crop.png)

截图来自实际运行的原生窗口，已裁掉下方空白。临时应用副本仅增加 MyGo 官方 automation 插件的空导入，用于读取界面和截图。

## E 验证与重跑

原有 `go test ./...` 通过，`CGO_ENABLED=0 go build` 通过。原生窗口可启动、导航和输入。1240×800 与 860×540 的 headless 帧均成功渲染。

同目录的 verify.py 在临时目录复制当前应用，再加入 checks 中的定向检查。它不改应用源码，Git 复现实验只操作临时仓库。

```bash
python3 .scratch/reviews/matt-skills-fe3b143/verify.py
```

在本次工作区上，16 个定向检查失败，覆盖以上 11 项发现。失败用于记录当前行为，并包含 C5 的交互一致性预期。完整输出见 last-run.log。

manifest.json 记录了受审查源码的 SHA-256。15 份应用文件与审查开始时的副本逐字节一致。本次新增文件仅位于 .scratch/reviews/matt-skills-fe3b143/。

## F 解决

11 项发现已全部修复于 feat/reader-fidelity，最终提交 5a168fd。5 张 Ticket 已按本地 tracker 约定标为 resolved，验收项全部勾选，并在 Comments 中记录合并提交。最终验证：go test -count=1 ./...、CGO_ENABLED=0 go build ./...、go vet ./... 通过；15 项原始 review 检查和 8 项定向修复测试通过。原生窗口冒烟确认 5/5 Resolved，Spec 到 Glossary 的返回按钮可用。
