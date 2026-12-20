# 阶段 19 · 五项桌面需求追溯

本表对应[任务书](ai-prompts/19-desktop-acceptance.md)。结果限定在本轮隔离环境。使用的浏览器脚本都在 frontend/scripts，Go 包路径相对 backend-go/internal，Python 路径相对 ai-service。具体步骤与开关见[验收记录](phase-19-acceptance.md)。

| 原始需求 | 用户入口与事实来源 | 实现位置 | 本轮验收及结果 | 剩余限制 |
|---|---|---|---|---|
| 一日一页，饮食与生活混排 | 饮食与手帐 → 记饮食 / 日页内选择图片 → 保存 → 月历。饮食只算确认记录 | CheckinView、CheckinConfirmView、JournalEditor、JournalCalendar，checkin、journal、file，app/api/routes_vision.py | 通过。TestJournalDesktop + journal-desktop.cjs 验证 150 g、180–210 kcal、第二张生活照、自动排版与文案回看。TestNutritionHTTPMySQL、TestJournalMySQL 验证并发、旧版本、引用与总量 | 文件传输和识别使用替身。真实 OSS、视觉服务与实际抠图边缘未验证 |
| 训练中实时姿态反馈 | 今日训练 → 动作 → 姿态教练 → 报告 → 确认导入。仅本人导入的组参与训练 | PoseSessionView、PoseReportView、PoseImport、src/pose、useSpeechFeedback，pose、workout | 通过。TestPoseDesktop + pose-desktop.cjs 验证三动作、语音请求、文字、拒绝相机后手填和回放。TestPoseImportMySQL、TestPosePlankAndDegradationMySQL 验证去重、纠错、降级 | 虚拟相机与合成点，中文发声为替身。真人精度、真实音频未验证 |
| 按次调整与动态周期 | AI 助手采纳 → 训练周历 → 实际组 → 今日状态 → 核对差异 → 周复盘 | HomeView、DailyCard、CycleView、CycleDiff、WorkoutView，daily、workout/{cycle,adaptive}.go | 通过。TestCycleTwoWeeksMySQL、TestCycleEquipmentMySQL、TestCycleDesktop + cycle-desktop.cjs 验证次日、接受、拒绝、撤销、历史快照和第二周。TestDailyDesktop 覆盖问卷重试、回看 | 计划样本为合成模板。周期算法不自动加重，器械以本人填报为准 |
| 多 Agent 联合事实、知识与记忆 | AI 助手、长期记忆和四处追问。个人事实由 Go 限定，知识与记忆分别检索 | ChatView、ResourceAsk、EvidencePanel，chat/service、workout/{chat,resource}.go、memory，app/agents 与 app/retrieval | 通过。TestAgentsDesktop + agents-desktop.cjs、TestMemoryBridge、TestMemoryDesktop、tests/test_stage18.py、tests/test_stage19.py 覆盖上周有效组、早餐、姿态、调课、风险、来源、无命中与撤权 | 生成与向量为替身或直接事实回答。真实语义质量、外部模型费用及原生 PG 未验证 |
| 器械搜索、教学与替代 | 管理端器械发布 → 器械库 → 胸肌 → 教学 → 查找替代动作 → 管理端下架 | AdminEquipmentView、EquipmentListView、EquipmentDetailView、ExercisePanel，equipment、workout，app/clients/go_internal.py | 通过。TestCatalogMySQL + catalog-desktop.cjs 浏览器从 3 件到 2 件，接续接口下架其他样本后用户和内部检索均为 0。TestResourceMySQL 确认不可再引用 | 步骤图读取模拟失败，核对文字教学。真实 Redis 和 OSS 待验 |

## 跨功能约束

- 首页和档案均读 GET /profile。next.test.ts 验证按钮分支，TestAgentsDesktop 验证第二账号从空档案到保存、两个窗口与焦点返回。TestResourceWire 和 TestResourceMySQL 验证伪造字段、两人隔离、旧版本、UUID 重放和更换引用。
- 模型异常、记忆索引延迟、共享缓存失效、限流与实测边界分别列在验收记录。记录在聊天中的历史回答保持可见，不能用它证明新查询仍有权限。
- 本轮没有新增角色、商业功能、社交入口、移动端或生产配置。