# ReMemos Android 设计文档（Kotlin + Miuix）

- **文档版本**：v1.0
- **日期**：2026-12-21
- **适用服务端**：Memos 26.10+（REST `/api/*` 网关）
- **对标基线**：ReMemos Desktop v0.3.2（macOS / Windows）

---

## 1. 项目定位与设计目标

ReMemos Android 是面向自托管 **Memos 26.10+** 的原生安卓客户端，采用 **Kotlin + Jetpack Compose + Miuix** 构建。目标是在移动端完整继承 ReMemos 桌面端的高效、离线优先与 AI 增强体验，同时遵循 HyperOS 风格与单手交互直觉，并补齐移动端独有的快捷采集能力。

### 核心设计原则
1. **Local-First（离线优先）**：启动秒开、本地筛选/搜索零网络延迟，弱网或断网状态下支持离线写入与自动后台补偿同步。
2. **统一的完整编辑体验**：新建笔记与编辑现有笔记复用同一套宽敞编辑器与键盘上方工具栏，彻底避免卡片内小输入框的局促感。
3. **原生 HyperOS 质感**：基于 Miuix 组件体系（`miuix-ui`、`miuix-preference`、`miuix-blur`/`miuix-glass`、`miuix-squircle`、`miuix-nav`），在 Android 13+ 提供渐进毛玻璃与连续曲率圆角，在低版本自动平滑降级。
4. **轻量可控**：不引入重型 SDK，本地向量搜索、字体管理、分享卡片导出全部端侧原生实现。

### 平台与兼容性目标
- **minSdk**：26（Android 8.0）
- **targetSdk / compileSdk**：35+（Android 15+，完整适配 Edge-to-Edge 与预测性返回）
- **架构定位**：Pure Android 工程起步（独立仓库 `ReMemos-Android`），但核心领域层与数据模型保持纯 Kotlin，必要时可平滑迁移至 KMP。

---

## 2. 技术栈选型与依赖矩阵

| 领域 | 选型 | 说明 |
| --- | --- | --- |
| 语言与并发 | Kotlin 2.x + Coroutines + Flow | 统一异步、取消与响应式状态流 |
| UI 框架 | Jetpack Compose + **Miuix** | `miuix-ui`、`miuix-preference`、`miuix-icons-symbol`、`miuix-squircle`、`miuix-blur`、`miuix-glass`、`miuix-nav` |
| 本地数据库 | **Room (SQLite + FTS5)** + Paging 3 | 替代桌面端 `snapshot.json`，支持大笔记量分页与毫秒级本地全文检索 |
| 配置与密钥 | **DataStore (Preferences/Proto)** + **Android Keystore / Tink** | 非敏感偏好走 DataStore；Memos PAT 与 AI API Key 经 Keystore 加密存储 |
| 网络层 | **Ktor Client (OkHttp 引擎)** + `kotlinx.serialization` | 轻量、协程原生、类型安全，统一复用 Memos 与 OpenAI 兼容接口 |
| 图片加载 | **Coil 3** | 内存/磁盘二级缓存、自动缩略图降采样、自定义 `Authorization: Bearer` 拦截器 |
| Markdown 渲染 | `multiplatform-markdown-renderer`（或 CommonMark + 自定义 Compose 节点） | 支持交互式待办复选框回写、`---` 分割线、独立代码字体与自定义图片组件 |
| 后台任务 | **WorkManager** | 离线写入队列（Outbox）重试、后台增量同步、后台增量向量嵌入 |
| 桌面小组件 | **Jetpack Glance** | 快速记录入口、未完成待办清单（支持直接勾选）、写作热力图 |
| 依赖注入 | **Hilt** 或 **Koin** | 推荐 Koin（纯 Kotlin 无注解处理开销，后续如扩展 KMP 零改造成本） |

---

## 3. 工程结构与分层架构

采用清晰的 **Clean-ish 三层架构 + 单向数据流（UDF）**：`UI (Compose/Miuix)` -> `ViewModel (StateFlow / Intent)` -> `Domain (UseCase)` -> `Data (Repository / Room / Ktor)`。

```text
app/src/main/java/com/brycewg/rememos/
├── ReMemosApp.kt                  # Application 入口、Koin 初始化、Coil/WorkManager 配置
├── MainActivity.kt                # Edge-to-Edge、Share Intent 接收、ThemeController 宿主
├── data/
│   ├── remote/
│   │   ├── memos/
│   │   │   ├── MemosApiClient.kt  # Memos 26.10+ REST 客户端（严格对齐桌面端）
│   │   │   └── MemosDto.kt        # Memo / Attachment / User / UserStats DTO
│   │   └── ai/
│   │       ├── OpenAiClient.kt    # /models, /chat/completions, /embeddings
│   │       └── AiPrompts.kt       # 标签建议、Markdown 排版、多预设润色 Prompt
│   ├── local/
│   │   ├── db/
│   │   │   ├── ReMemosDatabase.kt # Room 数据库定义
│   │   │   ├── MemoEntity.kt      # memos + memos_fts (FTS5)
│   │   │   ├── AttachmentEntity.kt
│   │   │   ├── PendingOpEntity.kt # 离线写入队列 (Outbox)
│   │   │   ├── EmbeddingEntity.kt # 本地向量表 (FloatArray Blob)
│   │   │   └── Dao/*.kt
│   │   ├── prefs/
│   │   │   ├── AppPreferences.kt  # DataStore 配置读写（对齐桌面端 config.json 字段）
│   │   │   └── SecureVault.kt     # Keystore + Tink 加密保存 PAT / API Key
│   │   └── fonts/
│   │       └── FontManager.kt     # 4 角色字体下载、本地导入与 Typeface 缓存
│   ├── sync/
│   │   ├── SyncEngine.kt          # 全量游标同步 + Outbox 队列冲刷
│   │   └── SyncWorker.kt          # WorkManager 周期与网络恢复触发任务
│   └── repository/
│       ├── MemoRepository.kt
│       ├── AttachmentRepository.kt
│       ├── AiRepository.kt
│       └── VectorSearchRepository.kt
├── domain/
│   ├── model/                     # 领域模型（Memo, TagNode, BatchAction, PolishPreset 等）
│   ├── TagTreeBuilder.kt          # 多级标签树构建与聚合计数（同桌面端逻辑）
│   ├── BatchEngine.kt             # 批量标签增删改、可见性、置顶、归档、导出、删除
│   └── TaskToggler.kt             # 按行精准切换 Markdown 待办复选框
├── ui/
│   ├── theme/
│   │   ├── ReMemosTheme.kt        # Miuix ThemeController + 暖石色/Monet 主题适配
│   │   └── Typography.kt          # 4 角色字体（UI / 编辑器 / 正文 / 代码）映射
│   ├── navigation/
│   │   └── AppNavGraph.kt         # miuix-nav 路由表（Timeline/Calendar/Attachments/Settings/Editor/Detail）
│   ├── components/
│   │   ├── MemoCard.kt            # 笔记卡片（折叠渐变、非对称图片宫格、标签胶囊、长按多选）
│   │   ├── MarkdownContent.kt     # Markdown 渲染组件（含分割线修复与待办点击回调）
│   │   ├── ImageLightbox.kt       # 手势缩放/滑动切换全屏图片灯箱
│   │   ├── ShareCardSheet.kt      # 分享卡片实时预览 + GraphicsLayer 导出 Bitmap
│   │   ├── AiTagDialog.kt         # AI 推荐标签勾选确认 OverlayDialog
│   │   └── TagTreeDrawer.kt       # 侧滑抽屉：月历热力图 + 视图预设 + 多级标签树
│   ├── screen/
│   │   ├── timeline/              # 时间线主页 + 搜索浮层（关键词 / AI 语义双模式）+ 批量管理栏
│   │   ├── editor/                # 统一新建/编辑页（大视野输入 + 实时预览 + 吸附键盘工具栏）
│   │   ├── detail/                # 笔记聚焦阅读页（双击/点击编辑无缝切换至 Editor）
│   │   ├── calendar/              # 完整月历视图 + 当日笔记列表
│   │   ├── attachments/           # 附件库网格 + 跳转所在笔记
│   │   └── settings/              # 基于 miuix-preference 的分层设置页
│   └── widget/
│       ├── QuickCaptureWidget.kt  # Glance 快速记录小组件
│       ├── TasksWidget.kt         # Glance 未完成待办小组件
│       └── QuickCaptureTile.kt    # 通知栏 Quick Settings Tile
└── util/
```

---

## 4. Miuix 视觉与交互设计规范

### 4.1 主题与色彩策略
- 使用 Miuix 的 `ThemeController` 统一托管 **跟随系统 / 浅色 / 深色** 三态切换，并提供开关允许用户选择：
  - **默认 ReMemos 暖石色盘**（延续桌面端克制纸感：浅色画布 `#F7F6F3`、卡片 `#FFFFFF`、深色画布 `#191918`、卡片 `#232320`）。
  - **Monet 动态取色**（开启后通过 `ThemeController` 透传系统壁纸种子色）。
- 所有卡片与弹窗统一采用 `miuix-squircle` 连续曲率圆角；Android 13+ 设备启用 `miuix-blur` / `miuix-glass` 实现 `GlassTopAppBar` 与底栏渐进模糊。

### 4.2 主框架与导航结构
- **顶层容器**：Miuix `Scaffold` + 底部 `NavigationBar`（4 个一级 Tab）：
  1. **笔记（Timeline）**：主信息流、顶栏左侧抽屉按钮、右侧搜索图标与显示/排序弹窗按钮。
  2. **日历（Calendar）**：完整月历热力图 + 选中日期笔记列表。
  3. **附件（Attachments）**：瀑布流/网格附件库，点击图片进灯箱，点击芯片直达所在笔记。
  4. **设置（Settings）**：基于 `miuix-preference` 的原生 HyperOS 分组设置页。
- **侧滑抽屉（TagTreeDrawer）**：承载桌面端左侧栏的高频筛选能力：
  - 紧凑月历热力图（点击日期立即本地筛选）
  - 视图预设：**未完成待办 / 含附件 / 已置顶 / 已归档**
  - 可折叠**多级标签树**（父标签匹配所有子标签，选中标签不隐藏同级标签）
  - 底部账号状态与手动同步入口

### 4.3 桌面端核心体验的移动端映射

| 桌面端能力 | 安卓端（Miuix）交互实现 |
| --- | --- |
| 顶部输入框 + 聚焦写作 + 悬浮聚焦编辑 | 时间线右下角 `FloatingActionButton` 新建；点击卡片「编辑」或详情页双击正文编辑。**新建与编辑共用同一套全屏 `MemoEditorScreen`（或可展开 `OverlayBottomSheet`）**。键盘上方通过 `Modifier.imePadding()` 吸附横向工具栏：`[拍照/选图] [待办] [标签] [加粗] [代码块] | [AI 标签] [AI 排版] [AI 润色▾] [撤销] | [可见性▾]`；顶栏右上角一键切换**实时 Markdown 预览**与**保存**。 |
| 批量管理模式 | **长按任意笔记卡片**触发触觉反馈并直接进入批量选择模式（也可从筛选条「批量管理结果」进入）。顶栏切换为「已选 N 条 · 全选当前筛选 · 反选 · 退出」，底部弹出固定操作栏：`标签管理`、`可见性`、`置顶`、`归档`、`导出 Markdown`、`删除`（通过 `OverlayDialog` 二次确认）。 |
| 悬浮阅读视图 | 点击笔记卡片进入 `MemoDetailScreen`（支持预测性边缘返回），展示完整 Markdown、可点击待办复选框、图片宫格、附件与标签；顶栏提供 `分享图片`、`AI 标签`、`编辑`、`复制`。 |
| 悬浮搜索（Cmd+K） | 顶栏搜索按钮打开独立搜索页/全屏浮层，顶部 Tab 切换 **「关键词搜索」**（Room FTS5 + `#标签` 混合令牌 + 范围胶囊）与 **「AI 语义搜索」**（本地向量余弦检索 + 相似度百分比胶囊）。 |
| 分享为图片 | 点击「分享图片」弹出 `OverlayBottomSheet`，支持切换主题（极简/暖纸/暗夜等）、开关日期/标签/水印；通过 Compose `rememberGraphicsLayer()` 将预览卡片直接捕获为高分 `Bitmap`，支持「分享到其他应用」与「保存到相册」。 |
| 偏好设置 | 使用 `miuix-preference` 的 `SuperArrow`、`SuperSwitch`、`SuperDropdown`、`SuperSlider` 组织为 5 个子页：**账号与同步 / 外观与字体 / 编辑器 / AI 助手 / 关于与更新**。 |

---

## 5. 数据模型与离线优先（Local-First）引擎

### 5.1 Room 数据库表结构

```kotlin
// 1. 笔记主表
@Entity(tableName = "memos")
data class MemoEntity(
    @PrimaryKey val name: String,          // 服务端资源名 "memos/xxx"；离线新建暂用 "local/<uuid>"
    val uid: String,
    val state: String,                     // "NORMAL" | "ARCHIVED"
    val content: String,
    val visibility: String,                // "PRIVATE" | "PROTECTED" | "PUBLIC"
    val pinned: Boolean,
    val tagsJson: String,                  // JSON 数组，便于快速聚合标签树
    val attachmentsJson: String,           // 内嵌附件列表快照
    val createTimeEpochMs: Long,
    val updateTimeEpochMs: Long,
    val displayTimeEpochMs: Long,
    val syncStatus: String                 // "SYNCED" | "PENDING_CREATE" | "PENDING_UPDATE" | "PENDING_DELETE"
)

// 2. FTS5 全文检索虚表（与 memos 联动）
@Fts4(contentEntity = MemoEntity::class) // 或通过 Room Callback 创建 FTS5 unicode61/trigram 表
@Entity(tableName = "memos_fts")
data class MemoFtsEntity(
    val content: String,
    val tagsJson: String
)

// 3. 附件库缓存表
@Entity(tableName = "attachments")
data class AttachmentEntity(
    @PrimaryKey val name: String,
    val filename: String,
    val mimeType: String,
    val size: Long,
    val externalLink: String,
    val memoName: String?,
    val createTimeEpochMs: Long
)

// 4. 离线写入队列（Outbox）
@Entity(tableName = "pending_ops")
data class PendingOpEntity(
    @PrimaryKey(autoGenerate = true) val id: Long = 0,
    val targetMemoName: String,            // "local/<uuid>" 或 "memos/xxx"
    val opType: String,                    // "CREATE" | "UPDATE" | "DELETE" | "UPLOAD_ATTACHMENT"
    val payloadJson: String,               // 请求体快照（含 updateMask 或本地文件 URI）
    val createdAtMs: Long,
    val retryCount: Int = 0,
    val lastError: String? = null
)

// 5. 本地向量索引表
@Entity(tableName = "memo_embeddings")
data class EmbeddingEntity(
    @PrimaryKey val memoName: String,
    val contentHash: String,               // SHA-256，内容未变不重复请求 Embedding
    val model: String,
    val dimension: Int,
    val embedImages: Boolean,
    val vectorBlob: ByteArray,             // 小端 float32 连续字节流（1536维 ≈ 6KB）
    val updatedAtMs: Long
)
```

### 5.2 同步与冲突处理策略
1. **读路径（永远读本地）**：UI 只订阅 Room 的 `Flow`；启动时 0ms 展示本地缓存，同时后台静默触发 `SyncEngine.sync()`。
2. **写路径（乐观更新 + Outbox）**：
   - 用户发布/编辑/勾选待办/置顶/归档/删除时，立即更新 `memos` 表并在 `pending_ops` 写入一条操作记录。
   - 若当前在线，立即冲刷 Outbox；若离线或请求超时，保留 `PENDING_*` 标记（卡片右上角显示细微「待同步」图标），并调度带 `NetworkType.CONNECTED` 约束的 `WorkManager` 任务在网络恢复后自动重放。
   - 离线新建笔记的临时主键 `local/<uuid>` 在 `POST /api/memos` 成功后，原子替换为服务端返回的真实 `memos/<id>`，并级联更新关联的 `pending_ops` 和 `memo_embeddings`。
3. **全量拉取策略**：对齐桌面端 `fetchAllMemos`，使用 `pageSize=100` + `pageToken` 游标拉取 `NORMAL` 与 `ARCHIVED` 笔记（带 `parent == null` 过滤，防止 Memos 26.11.2+ 将评论混入主时间线），并与 `/api/users/{user}:getStats` 合并补齐历史热力图时间戳。
4. **冲突原则**：采用 **Local Pending 优先**：全量拉取覆盖本地表时，跳过当前存在未完成 `pending_ops` 的记录，避免远端旧数据冲掉用户刚刚离线修改的内容。

---

## 6. Memos 26.10+ API 与 AI 服务对接规范

### 6.1 Memos REST 接口清单（与桌面端 100% 兼容）
- **认证头**：`Authorization: Bearer <PAT>`，自动规范化 `ServerURL`（去除末尾 `/api`、`/api/v1`、`/api/v2`）。
- **核心端点**：
  - `GET /api/auth/me`：验证 PAT 并获取当前用户（兼容 `{ "user": {...} }` 与直接返回 `User` 两种结构）。
  - `GET /api/users/{id}:getStats`：获取全局标签统计与历史 `memoDisplayTimestamps`。
  - `GET /api/memos?pageSize=100&pageToken=...&state=NORMAL|ARCHIVED&filter=parent == null`：分页拉取顶层笔记。
  - `POST /api/memos`：创建笔记（支持 `content`、`visibility`、`attachments`）。
  - `PATCH /api/memos/{id}?updateMask=content,visibility,pinned,state`：按需局部更新。
  - `DELETE /api/memos/{id}`：永久删除笔记。
  - `GET /api/attachments?pageSize=100` 与 `POST /api/attachments`（Base64 上传，移动端上传前对超大照片提供可选无损/高质量压缩）。
  - 附件直链规则：优先 `externalLink`，否则 `{baseURL}/file/{attachment.name}/{urlEncode(filename)}`。

### 6.2 AI 助手与本地向量搜索
完全复用桌面端 `config.AI` 的模型与交互协议，方便用户直接迁移相同配置：
- **OpenAI 兼容接口**：支持预设供应商快速填充 Base URL（OpenAI / DeepSeek / 硅基流动 / OpenRouter / Ollama 等），支持 `GET /models` 一键拉取模型列表，Embedding 默认复用 Chat 的 Base URL 与 API Key（可独立关闭复用）。
- **三大编辑期 AI 能力**：
  1. **AI 推荐标签**：将当前笔记 + 本地按频次排序的已有标签体系发给对话模型，弹出 `AiTagDialog` 区分「已有」与「新」标签，用户勾选确认后写入正文。
  2. **AI 优化排版**：仅优化 Markdown 结构（标题层级、列表、代码块、间距），严禁改写原意；写入前在编辑器内存保留 `undoSnapshot`，支持一键撤销。
  3. **AI 润色预设**：内置 5 套默认预设（流畅自然 / 精炼简洁 / 书面专业 / 温柔叙事 / 地道英文），支持在设置页增删改自定义 Prompt，编辑页工具栏下拉一键触发并支持一键撤销。
- **端侧向量搜索**：
  - 调用 `POST /embeddings` 时**不传 `dimensions` 参数**，自动兼容任意维度模型（768 / 1024 / 1536 / 3072 等）。
  - 检索时将 `memo_embeddings` 中与查询向量维度一致的记录载入内存，在 `Dispatchers.Default` 上计算余弦相似度取 Top 15（3000 条 1536 维向量约 18MB，检索耗时 < 25ms）。
  - 新建/编辑笔记成功后，通过 `WorkManager` 静默增量嵌入单条笔记。

---

## 7. 自定义字体与 Markdown 渲染方案

### 7.1 四角色字体体系（对齐桌面端）
支持为以下 4 个功能角色独立配置字体与字号：
1. **界面字体（UI）**
2. **编辑器字体（Editor）**
3. **笔记正文字体（Note）**
4. **代码字体（Code）**

- **字体来源**：内置开源精选字体清单（支持按需下载至 `filesDir/fonts/`）+ 通过 Android SAF（`ActivityResultContracts.OpenDocument`）导入本地 `.ttf` / `.otf` 文件。
- **实时生效**：通过 `CompositionLocalProvider` 将动态加载的 `FontFamily` 注入全局 `ReMemosTheme` 与 `MarkdownContent`，切换字体无需重启 Activity。

### 7.2 Markdown 渲染关键细节
- **交互式待办**：每个 `- [ ]` / `- [x]` 绑定源文本行号，点击后调用 `TaskToggler.toggleLine()` 乐观更新 Room 并入队 `PATCH` 请求。
- **分割线（`---`）**：显式使用 `HorizontalDivider(modifier = Modifier.fillMaxWidth().padding(vertical = 8.dp))` 渲染，确保视觉清晰。
- **单换行保留**：默认开启 `preserveLineBreaks = true`（可在设置中关闭），对齐 Memos 网页端与桌面端习惯。
- **长笔记自动折叠**：支持配置折叠高度阈值（默认 `360dp`，`0` 为关闭），超出时底部叠加强过渡遮罩与「展开 / 收起」胶囊按钮。
- **图片宫格**：1 张大图、2 张并排、3 张左大右双叠（非对称布局）、4+ 张自适应网格；点击进入支持双指缩放与左右翻页的 `ImageLightbox`。

---

## 8. 移动端专属能力设计

1. **系统分享接收（Share Target）**：
   - 在 `AndroidManifest.xml` 为 `MainActivity`（或轻量透明 `ShareReceiverActivity`）声明 `ACTION_SEND`（`text/plain`、`image/*`）与 `ACTION_SEND_MULTIPLE`（`image/*`）。
   - 收到外部内容后直接拉起半屏快速记录弹窗，自动预填文本/链接并挂载待上传图片，点保存后自动关闭并返回原 App。
2. **Jetpack Glance 桌面小组件**：
   - **快速记录小组件（2×1 / 4×1）**：点击直达编辑器并自动弹起键盘。
   - **未完成待办小组件（4×2 / 4×3）**：直接读取 Room 中含未完成待办的笔记，支持在桌面勾选复选框并后台同步。
3. **通知栏快捷磁贴（Quick Settings Tile）**：
   - 下拉控制中心一键唤起快速记录页，对应桌面端的全局快捷键（`Cmd/Ctrl+Shift+M`）。
4. **应用内更新检查**：
   - 同样基于 GitHub 仓库的 `version.json`（可配置独立 `android-version.json`），检测到新版本后在时间线顶部展示提示条并跳转 GitHub Releases 下载 APK。

---

## 9. 安全、性能与质量保障

### 安全性
- Memos PAT 与 AI API Key 统一经 Android Keystore 托管主密钥 + Tink AEAD 加密后存储，不以明文落盘，不打印到 Logcat。
- `android:allowBackup="false"` 或在 `backup_rules.xml` 中显式排除密钥文件，防止敏感 Token 随系统云备份泄露。

### 性能基线
- **冷启动**：Room 首屏只查询前 20 条笔记，目标冷启动首帧 < 300ms。
- **列表流畅度**：所有 `MemoUiModel` 标记 `@Immutable`，在 `LazyColumn` 中使用 `key = { it.name }`，Markdown AST 解析结果按 `(memo.name, memo.updateTimeEpochMs)` 做轻量 LRU 缓存，避免滑动时重复解析。
- **图片内存**：列表缩略图通过 Coil `size(400)` 降采样，仅在进入 `ImageLightbox` 时解码高清图。

### 测试策略
- **纯 Kotlin 单元测试**：覆盖 `MemosApiClient`（Ktor `MockEngine`）、`TagTreeBuilder`、`BatchEngine`、`TaskToggler`、`VectorSearch` 余弦排序与 `Outbox` 同步状态机。
- **Room 仪器测试**：验证 FTS5 搜索、离线新建 ID 替换与迁移脚本。
- **Compose UI 测试**：验证时间线筛选、编辑页键盘工具栏与预览切换、长按批量多选与删除二次确认。

---

## 10. 分阶段实施路线图

### Phase 1：可用 MVP（核心读写与离线基础）
- 初始化 `ReMemos-Android` Gradle 工程（Version Catalog + Miuix + Koin + Room + Ktor + Coil 3）。
- 完成账号连接页（PAT 校验 + Keystore 加密存储）、全量游标同步与 Room 缓存。
- 实现时间线列表（Markdown 渲染、待办勾选、图片宫格与灯箱、长笔记折叠）。
- 实现统一的 `MemoEditorScreen`（新建/编辑复用、吸附键盘格式化工具栏、实时 Markdown 预览、可见性切换、图片上传）。

### Phase 2：核心效率与移动端增强
- 侧滑抽屉（月历热力图、视图预设、多级标签树）+ 完整月历页 + 附件库页。
- 长按多选批量管理（批量标签/可见性/置顶/归档/导出 Markdown/删除）。
- 离线写入队列（Outbox + `WorkManager`）与系统分享接收（Share Target）。
- FTS5 本地关键词 + `#标签` 混合搜索。

### Phase 3：AI 套件、个性化与生态完善
- AI 助手全套能力（OpenAI 兼容配置、AI 推荐标签、AI 优化排版、自定义润色预设与一键撤销）。
- 本地向量库（Room Blob 存储 + 自动增量嵌入 + AI 语义搜索）。
- 分享卡片多主题离屏导出（`GraphicsLayer` -> 系统分享/相册）。
- 4 角色自定义字体（在线下载 + 本地导入）、Glance 桌面小组件与通知栏快捷磁贴。

---

## 附录 A：基于 Miuix 0.9.5-rc06 的修订（2026-12-22）

本附录依据 `.agents/skills/miuix-components`、`.agents/skills/miuix-guidelines`（来源 [limczhh/miuix-skill](https://github.com/limczhh/miuix-skill)，commit `408b6f5`）以及 Miuix `v0.9.5-rc06` 源码整理。**与正文冲突时以本附录为准。** 写 Miuix 界面前先查这两个 skill，不要凭 Material 3 的习惯猜 API。

### A.1 构建基线（修订 §1、§2）

| 项 | 取值 | 原因 |
| --- | --- | --- |
| compileSdk | 37.2：`release(37) { minorApiLevel = 2 }` | Miuix AAR 声明 `minCompileSdk=37`、`minCompileMinorSdk=2`，正文的 35 无法编译 |
| AGP / Gradle | 9.5.3 / 9.9.4 | 上述 DSL 需要 AGP 9.x |
| Kotlin / JVM target | 2.5.0 / 21 | `miuix-nav` 在 Java 17 目标下报 `INLINE_FROM_HIGHER_PLATFORM` |
| minSdk | **33（Android 13）** | 与 `miuix-blur` 的 minSdk 一致，不需要 `overrideLibrary`，也不需要维护 Android 12 及更早版本的降级外观 |
| Miuix 坐标 | `top.yukonga.miuix.kmp:miuix-*-android:0.9.5-rc06` | 纯 Android 工程用 `-android` 后缀；`miuix-squircle` 由 `miuix-ui` 传递引入 |

- 版本策略：新项目没有历史负担，一律采用最新稳定版与当前推荐 API；只有 Miuix 使用 rc06。
- 数据库使用 **Room 3**（`androidx.room3` 3.0.3）+ `androidx.sqlite:sqlite-bundled` 2.7.1，替代正文的 Room 2.x。
- 工程放在 Windows 盘，由 Windows 侧的 JDK、Android SDK 与 `gradlew.bat` 构建。

### A.2 主框架与导航（修订 §4.2）

- 根部只有一个 `miuix-nav` 的 `NavDisplay`，路由为 `Shell`、`Detail(name)`、`Editor(name?)`、`Search`、设置子页。该库 v1 仅支持单一扁平返回栈，不支持弹窗/抽屉类场景。
- 4 个一级 Tab 是 `Shell` 内的 `HorizontalPager`，由一个 `ShellSelectionCoordinator` 统一管理选中态；切换 Tab 不压栈。
- 卡片到详情页使用 `NavTransitions.expansion` + `Modifier.navTransitionSource`，实现卡片展开过渡；详情页支持 `swipeDismiss`。
- Miuix 没有抽屉组件，`TagTreeDrawer` 需自行实现，并接管返回手势与焦点。
- 平板与折叠屏在宽窗口（`width >= 840dp`，或 `>= 600dp` 且高宽比 < 1.2）改用 `NavigationRail`，与底栏共用同一选中态。

### A.3 组件替换（修订 §4.3）

| 正文写法 | rc06 对应 |
| --- | --- |
| `SuperArrow` / `SuperSwitch` / `SuperSlider` | `ArrowPreference` / `SwitchPreference` / `SliderPreference` |
| `SuperDropdown` | `OverlayDropdownPreference`（带图标或摘要时用 `OverlaySpinnerPreference`） |
| 编辑器字符串状态 | `TextFieldState`（`value` 重载已弃用）；工具栏通过 `state.edit {}` 按选区插入 |
| 显示/排序弹窗、润色下拉 | `OverlayIconDropdownMenu`，展开状态由组件自管 |
| `if (show) OverlayDialog(...)` | 始终保留在组合中，用 `show` 控制，否则退场动画丢失 |
| 即时反馈 | Miuix `Snackbar`，不用 `Toast` |

- 搜索页使用 `SearchBar` + `InputField`。`GlassSearchOverlay` 无法回写查询词，也没有 `onSearch` 回调，不适合最近搜索与 `#标签` 令牌。
- 图标来自 `miuix-icons-symbol`，名称与 Material 不同（如 `HomeScreen`、`Ok`、`Close1`），使用前先查证。

### A.4 主题与玻璃效果（修订 §4.1）

- 暖石色盘通过 `ThemeController(lightColors = ..., darkColors = ...)` 注入，配 `System/Light/Dark` 模式；动态取色切换到 `MonetSystem/MonetLight/MonetDark`。
- `keyColor` 为空时取系统壁纸色，此时自定义 `paletteStyle` 与 `colorSpec` 不生效。
- minSdk 33 起，模糊、玻璃与连续圆角在所有支持的设备上可用，正文中的「低版本自动降级」不再适用。库没有全局模糊开关，由应用统一提供一个「模糊效果」偏好，关闭时逐组件按 skill 的降级矩阵处理。
- 玻璃效果用于顶栏、底栏、弹窗与底部面板；列表中的笔记卡片使用普通 `Card`，避免大面积实时模糊影响滚动。

### A.5 本地检索（修订 §5.1）

- 正文示例使用 `@Fts4`，改用 Room 3 自带的 `@Fts5` 注解。系统自带 SQLite 不保证包含 FTS5，因此统一使用 `sqlite-bundled` 驱动，Phase 1 建库时就要确定。
- 中文采用 `trigram` 分词。它无法匹配少于 3 个字符的查询，而两字词在中文里很常见，因此短查询退回 `LIKE '%…%'`。

### A.6 路线图补充（修订 §10）

- 新增 **Phase 0：工程骨架**：版本目录、主题、`NavDisplay` + 四 Tab 外壳、Koin、Room 编译链路，以 `assembleDebug` 通过为验收标准。
