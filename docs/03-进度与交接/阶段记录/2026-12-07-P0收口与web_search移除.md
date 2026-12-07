# P0 收口与 Agent 联网能力调整（2026-12-07）

> 状态：当前（已完成、已验收、镜像已切换）
> 最后更新：2026-12-07
> 目标读者：产品、后端、前端、测试
> 关联：[当前进度](../当前进度.md)、[验证记录](../验证记录.md)、[Agent 功能说明](../../02-需求与设计/07-agent/Agent-功能说明.md)、[技能](../../02-需求与设计/06-技能/技能.md)

## 1. 范围

三件事同日完成：文档文风治理（oil-tone）、P0 收口（前端镜像重建与 6151 复跑、web_search 服务端来源块、技能使用统计）、owner 决定移除 Agent `web_search` 并改为只读 `web_fetch`。问答侧联网搜索与搜索提供方设置不在本批范围。

## 2. 文档文风治理

- 对 01/02/03/06 共 70 个当前文档用 oil-tone 审读，修改 27 个文件（+232/−207）；04-历史归档保持原貌。
- 主要处理：文字墙拆条（界面规范、复习两篇、技能、Agent 说明）、跨文重复收敛为单点维护、生造词与误译（"数据腐烂""芯片""宁缺毋旧"）、过时状态词、事实矛盾（界面规范规划条、"全部通过"但两项未跑、重复"最新验证"标题、11-16 条目排序）。
- `tone_lint.py` 复跑 0 告警；未改代码。

## 3. P0 收口

### 3.1 镜像与部署

- 序列一：`wellread-frontend:personal` `2edaa215edd8`、`wellread-app:personal` `318e3d13d7d2`，6151/6152 200，迁移 18。
- 序列二（web_fetch 调整后）：`wellread-app:personal` `22ff26d210ed`、`wellread-frontend:personal` `aa306c3e496b`。

### 3.2 6151 验收

- `agent_versions_ui_acceptance.js` PASS：弹窗 980×732、全出血并排 diff、双栏滚动同步、返回/关闭同高、控制台 0。
- `agent_write_mode_acceptance.js` PASS 14 项：模式弹层选 Plan、刷新持久。
- 新增 `agent_ui_batch_probe.js` PASS 8 项：Mermaid 6/6 渲染为 SVG、思考块 2px 同色左竖线、大纲 12 项随滚动高亮。
- 脚本漂移修正：版本对比宽度断言 920→980（弹窗已加宽）；写模式验收由 `<select>` 改为模式弹层交互。

### 3.3 web_search 服务端来源块（当日随后移除）

- 曾实现：本回合调用过 web_search 且答案未引全真实 URL 时，服务端在答案末尾追加「网页来源」清单；生产验收 urls=4、block=true。
- 同日 owner 决定移除 web_search（见 §4），该实现随功能删除。

## 4. Agent 联网能力调整

- 移除：Agent 工作区 `web_search` 工具注册、每轮 2 次硬限包装、服务端来源块、提示词的联网搜索段落、相关测试与旧验收脚本；`web_search` 代码本身保留给问答直连链路。
- 接入：只读 `web_fetch`（一次最多 8 个 URL、单页默认 8000 字符），无需搜索提供方；提示词规定「没有联网搜索工具，只读用户提供或文档中出现的 URL，不声称搜索过互联网」。
- 前端：工具卡标签加「读取网页 / Read web page」；旧会话的 web_search 卡片标签保留展示。
- 验证：容器 `go build`/`go vet` 通过；`go test ./internal/application/service ./internal/handler/session` 全过；前端 `type-check`、i18n 缺失 0；生产后端 `agent_web_fetch_usage_acceptance.js` ALL PASS（web_fetch 真实调用、答案引用 Example Domain、技能统计 6→7、清理）；6151 版本冒烟复跑 PASS。

## 5. 技能使用统计（随本批上线）

- 迁移 18 `agent_skill_usages`：成功且绑定技能的 Agent 回合记一条；`GET /api/v1/skills/catalog/:id/usage` 返回近 30 天次数、最近调用与 12 周分桶。
- 前端技能详情统计卡接真实数据，目录调用次数占位与版本历史/试运行/自动匹配占位删除。
- 生产验收：真实回合 calls 5→6、6→7，连续两次通过；临时工作区清理。

## 6. 局限

- 视觉为 owner「暂时通过」，逐页书面签收仍未做。
- `web_fetch` 只读 HTTP 抓取，不渲染 JS；遇到依赖脚本的页面会失败并在工具结果中如实返回错误。
- 问答侧联网搜索仍依赖租户默认搜索提供方（当前启用「验收-DeepSeek」，提供方命名可在设置中整理）。
