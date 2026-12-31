# Agent：Markdown 文档版本控制技术方案

> 状态：历史
> 版本：V1.2（对齐稿；2026-11-28 补充人工编辑）
> 日期：2026-11-28（2026-11-29 压缩整理；2026-12-25/27 回滚口径对齐；2026-12-31 标历史）
> 归档说明：本文的**表结构方案已被实现推翻**——实际落地复用既有 `doc_versions` 快照链，不新建 `document`/`content_blob`/`version_patch`/`doc_lineage` 表（见[当前进度](../../03-进度与交接/当前进度.md) §Markdown 文档版本控制 P0 与[阶段记录 2026-12-27-版本回滚统一全文替换](../../03-进度与交接/阶段记录/2026-12-27-版本回滚统一全文替换.md)）；写入确认按风险分级的口径已固化为 [ADR 0014](../../06-架构决策/0014-Agent会话级三档写入模式.md)。未实现且仍在待办的只有附录 C 的**行级 patch 与增量重切**，重新排期时以现行代码为准，不按本文设计直接施工。
> 适用对象：WellRead Personal 后端 / Agent / RAG 开发者
> 关联文档：[Agent 功能说明](Agent-功能说明.md)（本文的 Agent 工作台与风险分级以此为准）
> 目标：为平台内唯一用文本维护的格式 Markdown 提供版本控制、Diff 预览、回滚能力，并与 chunk 切分管线、Agent 写操作确认机制（apply_change / confirm_token）衔接。

## 0. 已对齐决策与设计要点（2026-11-26 对齐）

| 决策点 | 结论 |
|---|---|
| Agent 入口 | 左栏独立「智能体 / Agent」工作台；本文只描述其版本能力 |
| Agent 范围 | 首版为文档编辑 Agent；不覆盖完整 KB 写操作矩阵 |
| 写入确认 | 按风险分级：L1 自动 commit + 撤销；L2/L3 先 dry_run + Diff，confirm_token 后 apply/commit |
| 版本架构 | 自建线性版本链，不引入 git 引擎；版本与业务同事务 |
| 首版范围 | P0：版本表/CAS/commit/读/diff/revert + Agent commit；chunk 指纹复用与增量重切放 P1 |
| 人工编辑 | 知识库文档详情页与 Agent 工作台双入口；编辑实时保存后端草稿；显式提交生成 `user_edit` 版本；提交携带基础版本，冲突返回 409；草稿不参与检索，Agent 只读已提交版本 |
| 运行环境 | 个人版单 owner；内部 tenant 只作归属，不引入 RBAC、协作者、共享空间或分支合并 |
| 当前状态 | 仅设计文档；本轮不修改业务代码。实际 P0 落地按 owner 对齐复用现有 `doc_versions` 快照链，不新建本方案的 `document`/`content_blob`/`version_patch` 表；差异见[当前进度](../../03-进度与交接/当前进度.md) |
| 存储模型 | 自建版本链（document + version + commit 链）落业务库，内容用「内容寻址 blob（CAS）+ 快照/补丁混合」，不引入 git 引擎 |
| 版本模型 | 线性版本链（单文档单分支），版本号用单调递增 `seq`；不开放 branch，跨文档整合用「文档血缘（lineage）」表达 |
| Diff | 行级 Myers + patience 优化；存储快照 + patch 混合：首版及每 N 版存全量快照，中间版本存 unified patch |
| 回滚 | 前向 revert（回滚 = 生成内容等于历史版本的新版本），配合 chunk 指纹复用实现索引近零成本恢复 |
| 切分联动 | chunk 记录 `content_hash + doc_version`，md 更新后按结构 diff 增量重切，未变更 chunk 复用向量；回滚按指纹「复活」历史 chunk，不重嵌入 |
| Agent 衔接 | L1 成功后自动 commit；L2/L3 在 `apply_change` 消费 confirm_token 成功后自动 commit；dry_run 的 Diff 预览 = `diff(current_version, proposed_content)` |
| 并发 | 文档级写锁（沿用 V3 §4.3 续租锁）+ 乐观版本校验（`base_seq` 不符 409，调用方 rebase 重试） |
| 清理 | 软删除文档 → 冷归档版本 → 快照重压实，版本数按「时间 + 数量」双阈值控制 |

文中「V3 §N.N」是旧需求稿的追溯引用，落地以[Agent 功能说明](Agent-功能说明.md)与本节为准。

## 1. 存储模型选型

### 1.1 候选方案

| 维度 | A：直接用 git | B：自建版本表 | C：事件溯源 |
|---|---|---|---|
| 核心思路 | 每库/文档对应一个 git 仓库，md 为工作区文件 | 业务库建 `document`/`doc_version` 表，内容按 hash 寻址，parent 指针成链 | 每次变更建模为不可变事件流，当前内容 = 折叠结果 |
| 事务一致性 | ❌ 两套存储需双写，难保证原子性 | ✅ 版本与业务同库同事务 | ✅ 事件表即事实来源 |
| chunk 管线联动 | ⚠️ 需解析 git diff，文件树模型映射别扭 | ✅ chunk 可外键到 version，diff 结构化可查 | ⚠️ 需维护投影 |
| Diff/回滚 | ✅ 原生强大 | ✅ 成熟 diff 库自实现，够用可控 | ⚠️ 回滚 = 逆事件，重放成本高；diff 另算 |
| 部署运维 | ⚠️ libgit2 CGO；isomorphic-git 性能弱；仓库 GC 复杂 | ✅ 复用现有 DB + 对象存储 | ✅ 无新组件，但需投影与快照机制 |
| 并发 | ✅ 合并模型成熟，但本场景过重 | ✅ 线性链 + 乐观锁 + 写锁即可 | ✅ 无冲突写入，语义冲突仍需业务层 |
| 审计权限 | ⚠️ 无法承载 confirm_token，需旁路审计 | ✅ 版本行天然带 author/source/pending_task_id | ✅ 事件即审计 |
| 学习成本 | 中高 | 低 | 高 |
| 规模适配 | 大文档量时仓库膨胀与 GC 是负担 | 版本行数可控（配合 §5 清理） | 事件量 = 编辑次数 × 类型，折叠开销需运维 |

### 1.2 推荐：方案 B，吸收 A 的内容寻址思想

1. **一致性压倒一切**：版本必须与 Agent 审计（pending_task_id、confirm_token 消费记录）、chunk 映射、缓存失效事件在同一事务落库；git 无法参与业务库事务，双写窗口与 L2/L3 审计要求冲突。
2. **RAG 不需要 branch**：单文档、段落级、顺序修订（V3 §4.3 同一文档同一时刻只有一个写者），线性链 + 乐观锁足够；为不用能力引入 git 的仓库管理、GC、对象模型不划算。
3. **事件溯源过重**：真正需要的不可变事实只有 `doc_version`（谁、基于哪个版本、改成什么），一张 append-only 表即可，无需通用事件流 + 投影。
4. **吸收 git 两点**：内容寻址（`sha256` blob，相同内容天然去重，Agent 反复生成相同段落零成本）；快照 + 补丁混合存储（见 §2.4）。
5. **保留演进空间**：未来若需协作者分支编辑，可在版本链上加「工作副本 + 三方合并」层，无需推翻。

**不做 branch**：整合/拆分/移动等结构操作（V3 §4.1 merge_documents / split_document）用「文档血缘表」表达（§2.6），不用文档内分支；单人/单 Agent 串行编辑下，分支冲突价值远小于复杂度。

## 2. 数据模型与核心操作

### 2.1 表结构（DDL 示例，PostgreSQL 方言）

```sql
-- 文档主表（在现有 document 表上扩展字段；示意列出与版本控制相关字段）
CREATE TABLE document (
  doc_id          VARCHAR(32) PRIMARY KEY,          -- 如 'doc_x7Fk2a'
  kb_id           VARCHAR(32) NOT NULL,             -- 所属知识库
  title           VARCHAR(256) NOT NULL,
  current_seq     BIGINT NOT NULL DEFAULT 0,        -- 当前版本号（乐观锁依据）
  deleted_at      TIMESTAMPTZ,                      -- 软删除标记（§5.4）
  deleted_by      VARCHAR(64),
  created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_doc_kb ON document(kb_id) WHERE deleted_at IS NULL;

-- 版本表（append-only；清理只改 archive 状态，§5.3）
CREATE TABLE doc_version (
  version_id      VARCHAR(40) PRIMARY KEY,          -- 'ver_' || seq || '_' || 短hash
  doc_id          VARCHAR(32) NOT NULL REFERENCES document(doc_id),
  seq             BIGINT NOT NULL,                  -- 单文档内单调递增，1 起始
  parent_seq      BIGINT,                           -- 基于的版本；seq=1 时为 NULL
  content_hash    CHAR(64) NOT NULL,                -- sha256(规范化后的 md 全文)
  blob_key        VARCHAR(80) NOT NULL,             -- 内容寻址 blob 键（§2.3）
  storage_kind    VARCHAR(8) NOT NULL,              -- 'snapshot' | 'patch'
  op_type         VARCHAR(16) NOT NULL,             -- create|edit|revert|merge_in|split_out|archive|restore
  author_type     VARCHAR(8) NOT NULL,              -- 'user' | 'agent' | 'system'
  author_id       VARCHAR(64) NOT NULL,             -- 用户ID 或 Agent caller_id
  session_id      VARCHAR(64),                      -- Agent 会话（溯源）
  pending_task_id VARCHAR(64),                      -- L2/L3 待确认任务（审计链，V3 §4.2）
  message         VARCHAR(256),                     -- commit message
  add_lines       INT NOT NULL DEFAULT 0,           -- diff 统计（列表展示）
  del_lines       INT NOT NULL DEFAULT 0,
  created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
  UNIQUE (doc_id, seq)
);
CREATE INDEX idx_ver_doc ON doc_version(doc_id, seq DESC);

-- 内容 blob（内容寻址，同 hash 只存一份；大文本走对象存储，小文本内联）
CREATE TABLE content_blob (
  content_hash    CHAR(64) PRIMARY KEY,
  size_bytes      INT NOT NULL,
  inline_text     TEXT,                             -- size ≤ 64KB 内联，否则 NULL
  oss_key         VARCHAR(128),                     -- size > 64KB 对象存储键 'md-blob/{yy}/{hash}'
  ref_count       INT NOT NULL DEFAULT 1,           -- 引用计数（§5.3）
  created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- patch 存储（storage_kind='patch' 的版本）
CREATE TABLE version_patch (
  version_id      VARCHAR(40) PRIMARY KEY REFERENCES doc_version(version_id),
  base_hash       CHAR(64) NOT NULL,                -- 补丁基底内容 hash（防错配）
  unified_diff    TEXT NOT NULL                     -- unified diff，context=3
);

-- 文档血缘（merge/split 等结构操作，替代 branch）
CREATE TABLE doc_lineage (
  id              BIGSERIAL PRIMARY KEY,
  src_doc_id      VARCHAR(32) NOT NULL,
  src_seq         BIGINT NOT NULL,                  -- 操作发生时源文档版本
  dst_doc_id      VARCHAR(32) NOT NULL,
  dst_seq         BIGINT NOT NULL,                  -- 产出文档版本
  relation        VARCHAR(16) NOT NULL,             -- merged_from | split_from | copied_from
  created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);
```

> 归属与隔离：版本表按 `doc_id` 归属知识库；个人版单 owner，内部 tenant 只作归属，版本接口沿用现有文档读取守卫，不做独立权限模型。

### 2.2 版本号设计

- `seq`：`document` 内单调递增整数，`current_seq` 即当前版本；展示为 `v{seq}`（如 v42）。
- `version_id`：`ver_{seq}_{content_hash前8位}`，便于日志与审计人工比对。
- 无全局 commit id、无 branch 名；跨文档操作用 `doc_lineage` + `pending_task_id`（同一任务动多份文档时各版本行携带同一 `pending_task_id`，按任务聚出关联 commit 集）。
- 乐观锁：所有写请求携带 `base_seq`；服务端校验 `base_seq == current_seq`，不符返回 `409 VERSION_CONFLICT`（§4.3）。

### 2.3 内容寻址与规范化

commit 前对 md 做规范化（仅用于 hash 与 diff，不影响展示原文）：行尾统一 `\n`（去 `\r`）；去除文末多余空行（保留一个）；不做语法级转换（不重排标题、不改列表符号）。

`content_hash = sha256(normalize(md_text))`。规范化函数与 parser_version 一样纳入配置管理，升级触发全量 re-hash 校验任务（低频、离线）。

### 2.4 diff 算法与快照/patch 混合存储

Diff：行级 Myers O(ND) 为基线，叠加 patience diff（以唯一行为锚点，优先标题行 `^#{1,6} `），降低结构性编辑噪声；大文件（>2MB）按一级/二级标题分块后只在变化块内跑行级 diff；统一输出 unified diff（context=3）。

存储切换规则：

| 条件 | 存储 | 理由 |
|---|---|---|
| seq = 1（首版） | snapshot | 链头必须有完整内容 |
| `seq % 20 == 0` | snapshot | 周期锚点，限制回溯深度 |
| 与 parent 的 patch 体积 > 全文体积 × 0.6 | snapshot | 大改时 patch 不划算 |
| patch 链长 ≥ 20（距最近 snapshot） | snapshot | 控制重建重放成本 |
| 其余 | patch | 日常小编辑省存储 |

读取重建：

```
content_at(seq):
  v = version(doc_id, seq)
  while v.storage_kind == 'patch':
      v = version(doc_id, v.parent_seq)          # patch 的 parent 必为 snapshot 或更早 patch
  text = blob.read(v.blob_key)                    # 从最近 snapshot 出发
  for p in patches(snapshot_seq+1 .. seq):        # 顺序应用（校验 base_hash 链）
      text = apply_unified_patch(text, p)
  return text
```

常见读路径（当前版本、回滚目标、切分管线取内容）优先命中 snapshot 或短链 patch；热文档（近 7 天读 >10 次）的重建结果写 Redis（key `docver:{doc_id}:{seq}`，随版本天然失配，TTL 1h）。

### 2.5 核心接口（内部服务 API）

```
POST   /v1/docs/{doc_id}/versions              # 提交新版本（所有写通道统一入口）
  body: { base_seq, content, op_type, message, author_type, author_id,
          session_id?, pending_task_id? }
  resp: { ok, data: { version_id, seq, content_hash, diff_stat: {add, del} } }

GET    /v1/docs/{doc_id}/versions              # 版本列表（分页）
  resp: data.items = [{ version_id, seq, op_type, author, message,
                        add_lines, del_lines, created_at }]   # 不含正文

GET    /v1/docs/{doc_id}/versions/{seq}/content     # 取某版本全文（重建算法）
GET    /v1/docs/{doc_id}/diff?from_seq=41&to_seq=42 # 两版本 diff（行级 unified + 结构化 hunks）
POST   /v1/docs/{doc_id}/preview                    # 不落版本的 Diff 预览（dry_run，§4.1）
  body: { base_seq, proposed_content }
  resp: { hunks: [...], diff_stat, target_content_hash }

POST   /v1/docs/{doc_id}/revert                # 回滚（前向 revert，§2.7）
  body: { target_seq, message, author..., pending_task_id? }   # L2 走确认流
```

`POST /versions` 服务端事务（伪代码）：

```python
def commit_version(doc_id, base_seq, content, meta):
    with db.transaction():
        doc = lock_row("SELECT * FROM document WHERE doc_id=%s FOR UPDATE", doc_id)
        assert doc.current_seq == base_seq, VersionConflict(doc.current_seq)
        normalized = normalize(content)
        h = sha256(normalized)
        parent = last_version(doc_id)
        patch = make_unified_patch(parent.content, normalized)
        kind = decide_snapshot_or_patch(seq=parent.seq+1, patch, normalized)
        upsert_blob(h, normalized)                  # content_blob ref_count+1
        v = insert_doc_version(doc_id, seq=parent.seq+1, parent_seq=base_seq,
                               content_hash=h, storage_kind=kind, blob_key=blob_key_of(h), **meta)
        if kind == 'patch': insert_version_patch(v.id, parent.content_hash, patch)
        update document set current_seq = v.seq, updated_at = now()
        outbox.insert(event('doc.updated', {doc_id, seq: v.seq, changed: h != parent.content_hash}))
    # 提交后 outbox 投递 doc.updated，驱动切分管线与缓存失效（§3）
    return v
```

关键点：写锁 + `FOR UPDATE` 行锁 + 乐观校验三重保险；outbox 保证「版本落库」与「下游事件」同生共死（对齐 V3 §3.5）。

### 2.6 op_type 与结构操作落版本规则

| op_type | 触发场景 | 落版本行为 |
|---|---|---|
| create | create_document | seq=1，snapshot |
| edit | edit_document_section / 编辑器保存 / 用户手动编辑 | 常规 commit |
| revert | 回滚（§2.7） | 内容 = 目标历史版本，parent 仍是当前最新版本（不改写历史） |
| merge_in | merge_documents 确认后 | 目标文档新版本（整合稿）；各源文档生成 `archive` 版本或软删除，血缘记 `merged_from` |
| split_out | split_document 确认后 | 每个子文档 seq=1，血缘记 `split_from`；源文档可生成 archive 版本或软删除 |
| archive / restore | 归档与恢复 | 不改内容；恢复时内容缺失可从血缘源重建 |

### 2.7 回滚实现：前向 revert

理由：① 历史不可变是审计与 L1 可撤销的地基，指针回退会丢弃中间版本；② 回滚产生新版本，完全复用「更新 → 增量重切」链路；③ 前端统一：回滚到 v38 就是 v43（`op_type=revert`，message「回滚至 v38：xxx」）。

```python
def revert(doc_id, target_seq, actor, pending_task_id=None):
    target_text = content_at(doc_id, target_seq)
    return commit_version(doc_id, base_seq=current_seq(doc_id), content=target_text,
                          op_type='revert', message=f'回滚至 v{target_seq}',
                          pending_task_id=pending_task_id)
```

风险等级：回滚定为 L2（chunk 大范围变化、检索结果变化），走 dry_run → Diff 预览 → confirm_token → apply_change。L1 编辑的「撤销按钮」是「一键 revert 到上一版本」的快捷封装：目标内容确定且范围单文档，通知卡片内直接确认（确认事件仍由用户真实点击产生，token 仍由确认服务签发）。

## 3. 与切分管线的联动

### 3.1 chunk 数据模型扩展

```sql
CREATE TABLE chunk (
  chunk_id      VARCHAR(40) PRIMARY KEY,
  doc_id        VARCHAR(32) NOT NULL,
  born_version  BIGINT NOT NULL,        -- 首次出现的版本 seq
  last_version  BIGINT NOT NULL,        -- 最近一次内容不变的版本 seq
  chunk_index   INT NOT NULL,           -- 在当版文档中的序号
  section_path  VARCHAR(512),           -- 结构树路径，如 'H1[2]/H2[1]'（V3 §2.2）
  content_hash  CHAR(64) NOT NULL,      -- sha256(chunk 文本)，指纹复用关键
  char_count    INT NOT NULL,
  embedding_key VARCHAR(80),            -- 向量记录键（按 content_hash 寻址）
  status        VARCHAR(12) NOT NULL,   -- active | superseded | orphan
  UNIQUE (doc_id, born_version, chunk_index)
);
CREATE INDEX idx_chunk_active ON chunk(doc_id) WHERE status = 'active';
CREATE INDEX idx_chunk_hash ON chunk(doc_id, content_hash);
```

向量库侧：向量记录以 `content_hash` 为逻辑键（`emb:{content_hash}`），同一段文本无论出现在哪个版本/chunk_index，向量只有一份——这是回滚近零成本恢复的基础。

### 3.2 md 更新后的增量重切

由 `doc.updated` 事件驱动（消费端幂等，按 `(doc_id, seq)` 去重）：

```
输入: doc_id, new_seq
1. old_chunks = active chunks of doc_id（上一版本）
2. new_chunks = chunker.split(content_at(doc_id, new_seq))   # 结构感知切分
3. 对齐: 逐个计算 content_hash，与 old_chunks 按 hash 匹配
   ├─ 命中 → 复用：更新 chunk_index/section_path/last_version，向量零操作
   └─ 未命中 → 候选变更集
4. 局部校准：
   - 编辑距离 ≤15% 字符变化 → 判定「同 chunk 微改」，保留 chunk_id 重嵌入（保证引用回链）
   - 纯结构变化（合并/拆分/移动）→ 按新结构生成新 chunk_id，旧 chunk 置 superseded
5. 事务落库：更新/插入/状态翻转 chunk + 写 doc_chunk_map(doc_id, seq, chunk_id) 快照映射
6. 嵌入：仅对内容 hash 首次出现的 chunk 调 embedding（emb:{hash} 已存在则跳过写入，只更新引用）
7. 发布 doc.chunks.updated → 失效 C2 检索缓存（该 doc 关联）、C4 知识产物缓存（V3 §3.5）
```

`doc_chunk_map` 记录某版本下的 chunk 集合，支持回答：引用（V3 §2.2 携带 version）当时对应哪个 chunk；v38 的检索快照（直接用该版本 chunk 集 + embedding_key）。

### 3.3 回滚后的索引恢复：指纹复活，不重嵌入

回滚到 v38 时，新版本 `content_hash` 与 v38 相同，增量重切照常执行，但 hash 匹配会命中 chunk 历史表（含 superseded）：直接把历史 chunk 复活（status → active，chunk_id 不变，born_version/last_version 更新），embedding_key 不变，向量库零写入零删除。

效果：索引恢复成本 ≈ 一次 DB 批量 UPDATE，P95 < 1s；仅「回滚目标从未被切分过」的极端情况（理论上不会发生）才需全量重嵌入。

对照：纯重建更简单，但一次回滚 = 全文档重嵌入，成本高且写放大；指纹复活只加一条「历史 hash 命中即复活」规则，改动小、收益大。

### 3.4 失败与一致性

- 事件消费失败：重试 5 次指数退避后进死信队列，文档标 `chunk_lag`，检索层降权并告警：宁可文档滞后，也不返回过期结果（对齐 V3 §3.5）。
- chunk 状态与版本一致性以 `doc_chunk_map` 为准；检索层只信任 active 且 `last_version ≤ current_seq` 的 chunk。
- parser_version 升级：沿用 V3 §3.4 双版本并行 + 惰性迁移；升级会改变 chunk 边界导致指纹大面积失配，按知识库灰度重切，不复用跨 parser 版本的指纹。

## 4. 与平台现有机制的衔接

### 4.1 Agent 写操作如何落版本

原则：所有写通道（用户编辑器、Agent 工具、第三方 API）收敛到 `POST /versions`，版本服务是唯一 commit 入口；差异只在上游确认流程。

| 通道 / 风险级 | 落版本时机 | Diff 预览来源 | 审计字段 |
|---|---|---|---|
| 用户编辑器手动保存（L1） | 保存即 commit（`base_seq` 冲突走 §4.3 rebase） | 编辑器本地 diff | author_type=user |
| Agent `edit_document_section`（L1） | 工具成功后自动 commit，通知卡片带撤销入口 | 执行前计算，随通知展示摘要 | author_type=agent, session_id |
| Agent `create_document`（L1） | 成功后 commit seq=1 | — | 同上 |
| L2/L3（merge/split/revert/删除覆盖等） | `apply_change` 校验 pending_task_id + confirm_token 通过、执行成功后才 commit | dry_run 复用版本服务 `POST /preview`，保证预览所见 = commit 所得 | pending_task_id 必填 |

diff 即预览：

1. L2/L3 dry_run 时 Agent 产出 `proposed_content`，版本服务 `POST /preview` 计算 `diff(current_version, proposed_content)` 返回结构化 hunks——与最终 commit 的 diff 同一函数同一输入。
2. preview 摘要（diff_stat + 目标 content_hash）写入 `pending_task.payload`；`apply_change` 校验最终内容 hash 与 preview 的 `target_content_hash` 一致；等待确认期间 Agent 不得静默改稿，改稿需重新 dry_run、pending_task 作废重建。
3. confirm 链路沿用 V3 §4.2：用户确认 → 确认服务签发 HMAC token（绑定 pending_task_id + 用户 + 10 分钟）→ `apply_change` 一次性消费 → 执行 → commit（携带 pending_task_id）→ 审计留痕。版本系统不引入新确认语义，只做确认链路的最终落点。

### 4.2 版本信息与 RAG 元数据贯通

V3 §2.2 要求召回片段携带 `{doc_id, doc_title, section_path, version, score, updated_at}`。映射：`version` → `doc_chunk_map.seq`（或 chunk.last_version）；`updated_at` → `doc_version.created_at`；引用回链 → `doc_id + seq + section_path` 锚点，历史版本引用也可回链到版本快照页。

### 4.3 单 owner 多任务 / 多 Agent 并发编辑冲突

第一层串行化（防物理覆盖）：沿用 V3 §4.3 文档级写锁（30s 续租 / 60s 无续租回收）。

第二层乐观版本校验（防逻辑丢失更新）：写请求携带 `base_seq`。相等放行；小于 `current_seq` 返回 `409 VERSION_CONFLICT`，响应带 `current_seq + current 内容（或 diff）`，调用方 rebase：

- Agent：冲突作为工具错误返回（结构化信封，V3 §4.2），Agent 自行「基于最新版重算 / 提示用户裁决」；重试带 step_id 幂等键，不产生重复 commit。
- 编辑器：弹三方对照（用户稿 vs 最新版），提供「以最新版为基础重放我的修改」。
- 段落级微并发（P1 可选）：`edit_document_section` 编辑区间与当前版本实际变更区间不重叠时自动 rebase 合并（section 内容替换到最新版再 commit）；重叠则人工裁决。依赖「编辑不重叠 → 语义可合并」假设，作为渐进增强。

多 Agent 同时操作同一文档被写锁互斥排队；同一 pending_task 组内多步编辑建议合并为单次 commit，减少版本碎片。

### 4.4 L1 撤销闭环

```
Agent L1 编辑 commit → 通知卡片（diff 摘要 + 撤销按钮）
  → 用户点击撤销（真实确认事件）→ 确认服务签发一次性 token（5min，绑定撤销意图）
  → revert(doc_id, target_seq=current_seq-1) → 新版本 op_type=revert
  → chunk 指纹复活（§3.3）→ 撤销动作写审计
```

## 5. 并发、性能与清理

### 5.1 性能预算

| 操作 | 目标 | 依赖优化 |
|---|---|---|
| 读当前版本 | P95 ≤ 50ms | current_seq 取 blob 直读；热文档 Redis |
| 读历史版本（重建） | P95 ≤ 150ms | snapshot 锚点限深 ≤20 patch；热版本缓存 |
| 两版本 diff | P95 ≤ 100ms（≤1MB 文档） | Myers+patience；大文件分段 |
| commit（含乐观校验） | P95 ≤ 120ms | 单事务、blob 现算现存 |
| 增量重切（小编辑） | 异步，P95 ≤ 5s 端到端失效 | 指纹复用，绝大多数 chunk 零嵌入 |
| 回滚索引恢复 | P95 ≤ 1s | 指纹复活（§3.3） |

### 5.2 并发控制汇总

- 写：文档行锁（事务级）+ 写锁（跨事务，续租）+ `base_seq` 乐观校验，三层缺一不可。
- 读：无锁快照读（append-only 表适合 MVCC）。
- 切分管线：同一 `(doc_id, seq)` 幂等消费；同一 doc 的重切按 seq 串行，跨 doc 并行。

### 5.3 版本数量控制与打包归档

| 规则 | 默认值 | 说明 |
|---|---|---|
| 热保留期 | 近 90 天全部版本保留 | 可 diff/回滚/查 |
| 数量上限 | 单文档 >500 版触发压实 | Agent 高频编辑（V3 §4.4 限流 20 次/分钟可触达） |
| 冷归档 | 热保留期外版本 → 冷存储 | 见下 |

压实：对超出阈值的连续版本段 [a..b]，重建 `content_at(a)`/`content_at(b)`，用「新 snapshot(a) + 单条合并 patch(a→b)」替换原段存储；version 元数据行保留（历史列表不缺行），`storage_kind` 重标 `archived`；patch 链中间 blob 引用计数递减，`ref_count=0` 转冷层或按策略删除；archived 版本仍可「取内容」与「回滚」，仅段内逐版本 diff 受限（返回段合并 diff 并提示）。

打包归档：知识库整体归档时，把全部版本重建成最终快照 + 版本清单（JSONL：seq/hash/author/op_type/时间/任务ID）打成 zstd 归档包存对象存储，热库只留 `doc_version` 元数据行 + 归档包指针；恢复按包回放。适用于下线项目空间、法务留存。

### 5.4 软删除

- 删除文档（L3，走 `apply_change`）→ `deleted_at` 置位，版本数据一律保留：索引侧 chunk 置 `orphan`（不删、保留向量），检索层硬过滤 orphan；C2/C3/C4 按 V3 §3.5 失效。
- 恢复：`deleted_at` 清空，orphan chunk 批量复活为 active（指纹同 §3.3，零重嵌入）。
- 物理清除仅两个入口：① 回收站「彻底删除」（L3 二次确认 + 审计）；个人版 2026-12-22 起明确保留 `doc_versions` 审计链不删（仅清理草稿/pending/lineage 并扣减空间）；② 合规删除请求（保留 30 天缓冲）。均不可恢复，操作前建议自动生成归档包（§5.3）留存 180 天。

### 5.5 监控指标

| 指标 | 告警阈值（初始） |
|---|---|
| commit 失败率 / VERSION_CONFLICT 率 | 失败率 >1%；冲突率 >10% |
| chunk 重切积压（lag 事件数） | >100 持续 10min |
| 指纹复用率（重切复用 chunk 占比） | <60% 日级 |
| 版本重建 P95 | >300ms |
| blob 存储增长速率 | 超预算 80% 预警 |

## 6. 分期落地

| 阶段 | 范围 |
|---|---|
| P0（随平台 MVP，4~6 周） | 版本表/blob/patch 存储 + commit/读/diff/revert 接口；L1 自动 commit + 撤销快捷 revert；L2/L3 经 apply_change 落版本（含 pending_task_id 审计链）；乐观锁 409 + Agent rebase 错误信封 |
| P1（+4 周） | chunk 指纹复用 + 增量重切 + 回滚索引复活；doc_chunk_map 与 RAG 元数据 version 贯通；段落级自动 rebase；压实与保留策略 |
| P2（+6 周） | 冷归档打包、物理清除合规流；重建与 diff 性能调优；第三方通道（kb.document.edit）复用同一 commit 入口与冲突语义 |

首版（P0）不实现 chunk 指纹复用、增量重切、归档压实与多人协作文档模型；不阻塞 Agent 工作台的版本列表、Diff 与回滚。当前仅出设计，不落代码。

## 附录 A：完整链路示例（Agent 整合两篇文档）

```
1. Agent 调 merge_documents(dry_run=true) → 产出整合稿 proposed_content
2. 版本服务 POST /preview → diff(current v12, proposed) → hunks + target_content_hash
3. pending_task 建立（awaiting_confirm），payload 存 diff 摘要 + target_content_hash
4. 用户在 E2 向导确认 → 确认服务签发 confirm_token（10min）
5. Agent 调 apply_change(pending_task_id, confirm_token)
   → token 校验 → 执行整合 → POST /versions commit（op_type=merge_in, pending_task_id 落库）
6. 事务内更新 document.current_seq → v13；outbox 发布 doc.updated
7. 切分管线消费事件 → 增量重切 → 变更 chunk 重嵌入、其余复用 → 失效 C2/C4
8. 源文档软删除，doc_lineage 记 merged_from；检索层过滤
9. 用户发现整合稿不理想 → 「回滚本次整合」
   → revert 预览（L2 确认）→ v14 = v12 内容（op_type=revert）
   → chunk 指纹复活，索引秒级恢复
```

## 附录 B：关键边界情况

| # | 边界情况 | 处理 |
|---|---|---|
| 1 | 提交内容与当前版本完全相同（hash 相等） | 不产生新版本，返回 `{seq: current_seq, no_change: true}`，防 Agent 空转 |
| 2 | pending_task 等待期间文档被编辑 | apply_change 前重校验 current_seq 与 dry_run 不一致则任务失效，要求重新 dry_run |
| 3 | 回滚目标版本处于 archived 段 | 内容重建路径不变，可正常 revert；diff 预览跨压实段返回合并 diff 并提示 |
| 4 | parser_version 升级后回滚 | 指纹仅在相同 parser_version 内复用；跨版本回滚触发该文档全量重切（灰度队列） |
| 5 | blob 引用计数并发竞态 | ref_count 变更与版本写入同事务（blob 行 FOR UPDATE）；压实/清理为单实例定时任务 |
| 6 | 版本列表撑上下文 | 强制分页（limit ≤ 20），默认只返回统计不返回正文 |
| 7 | 第三方 L1 编辑并发 | 与平台内同语义：409 + rebase；第三方无 L2，不涉及确认链 |

## 附录 C：当前实现与差距（个人版，2026-12-01）

- 全文/章节提交按新 Markdown **全量重切**：旧文本块与父块软删，新块全部新 UUID；未实现本文档正文描述的 chunk `content_hash` 指纹复用与增量重切，未变更块也会重新嵌入。
- 因 chunk ID 全换：块级启用状态、手动追加/生成的辅助召回问题、块编辑历史都会随之失效。2026-12-01 已补两项一致性：提交事务内**清理该文档的 `chunk_revisions`**（避免孤儿数据）；提交后按知识库 `question_generation_config` **自动批量重生成辅助召回问题**（20 块/批、带前后边界上下文）。
- 文档版本回滚（2026-12-27 已实现）：统一走全文替换管线——取目标版本快照中启用分块的 Markdown（禁用分块不回滚）→ 按当前切分配置全量重切新 chunk ID → 单事务替换 chunk 集并清理 `chunk_revisions` → 生成新的 `rollback` 版本（source_id 指向目标版本）→ 重建文档图、发布入库、按知识库配置异步全量重生成辅助召回问题；不再还原旧 chunk ID，旧的 `ApplyDocVersionRollback` 还原路径已删除；parent-text 元数据仍不恢复（已知差距；已完成文档从回收站恢复改为按保留 chunks 重推，不再重解析）。
- **增量重切（按内容 hash/标题锚定复用 chunk ID，保留父块、问题、启用状态与历史）**已记入[当前进度](../../03-进度与交接/当前进度.md) P2，后续对齐后再排期。
