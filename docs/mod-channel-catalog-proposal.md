# Mod 接口重构草案（本地原型验证稿，未发布）

> 状态：本地原型已验证核心机制；尚未发到 GitHub，尚未拍板。
> 基线：PR #28 `codex/mod-systems`（依赖 PR #11 `codex/native-mods`）。
> 原型分支：`proto/mod-channel-catalog`（基于 fork `codex/mod-systems` @ 0e48bd6）。

## 1. 架构地图（已核对源码）

数据流从问卷到推演，一共五站：

1. **设置站** `src/ui/config.ts` 的 `toCfg(st)`：把问卷答案 `st.a` 和 mod 快照
   `st.modSnapshot` 翻成一份纯数字设置对象 `cfg`。mod 在这里被消费：
   `G.ModManifest.plan(st.modSnapshot)` 返回 `{rules, content, regions, periods, cells}`，
   然后 33 行手写 `if` 把 `rules[...]` 逐个抄进 `cfg.xxx` 字段；
   `content`（文化/宗教/物种条目）进 `customLibraries` 等字段；
   `regions` 进 `regionRules`，`periods` 进 `historyPeriods`。
2. **存档站**：`libraryDigest` 的稳定摘要把 `modSnapshot` 原文放进哈希。
   世界靠「种子 + mod 快照原文」复现；快照里的包在恢复时走 `restore()`，
   跳过游戏版本闸门（`src/mod-manifest.ts` 的 `snapshot` 符号）。
3. **传输站**：`cfg` 整份对象经 Worker 消息传进 sim worker。
   mod 专列只走 `cfg` 这条既有通道，没有新消息协议。
4. **消费站**：各子系统读 `cfg` 字段，缺失时回落公式默认值。例如
   `src/sim/parts/climate/03-body.ts:180` 的热带边界
   `cfg.tropicalEdge ?? clamp(30 + (cfg.day-24)*4/6, 18, 42)`；
   板块速度在 `planet/04-body.ts`，河道阈值在 `hydro/07-body.ts`，
   人口/农业/政体等在 society/polity 各段。
5. **校验站** `src/mod-manifest.ts` 的 `SCHEMA` 总表：每个键的类型、范围、作用域
   都在这里登记；`validate()` 拒绝未知键；`analyze()` 按依赖排序并对同键覆盖
   做「最后写入者必须被直接声明」检查。

已有的好底子（建议保留）：管理器、组合、ZIP 校验、依赖/冲突诊断、快照复现、
`libraries` 注册表进世界候选库、只读 `system` 指标、忽略未知字段的版本提示。

## 2. 问题根源

PR #28 有 33 个模拟参数键。每个键的成本是三份手写对齐：

- `SCHEMA` 里一行登记（类型/范围/作用域）；
- `toCfg` 里一行翻译（键名 → cfg 字段名，33 行）；
- 消费点一行读取（公式处 `cfg.xxx ?? 默认`）。

外加条件型规则另起三套写法：`regions`（按格子字段区间改农业/宜居/承载）、
`periods`（按年份区间改三个倍率）、`system`（只读算式）。三套判断逻辑互不相通，
作者学三遍，本体维护三份求值器。

合并文件替换（怪猎式虚拟文件系统）不适合本游戏：产物是算法结果不是文件，
替换代码文件等于复制源码、随版本腐烂、存档复现条件变成「文件逐字节相同」。

## 3. 提案：通道目录 + 通用修正器

**通道** = 公式入口前的一个命名阀门。mod-facing 的全部能力收成一张目录，
一行一个通道，字段：键名、cfg 字段、中文标签、范围、整数与否、作用模式。

- `set`：覆盖字段。用于默认值是常数或公式的通道（现有 33 个全属此类，
  tropicalEdge/polarEdge 的公式默认值由 set 覆盖）。
- `multiply`：乘现有字段值。用于字段已由问卷推导、mod 只想缩放的通道，
  例如原型的 `water.lakeFactor`（问卷湖泊档 0.45/1/2.2 已在 cfg 里）。

目录是唯一事实源：校验范围、cfg 落点、文档表、工作室控件都从它生成。

后续阶段（本次未做原型）：把 `regions` 条件、`periods` 时间窗、
`system` 判断统一成同一个条件引擎（字段+运算符+区间），
`applyChannels` 之外再加条件求值；注册表从文化/宗教/物种扩到奇观/工程。

## 4. 本地原型证据

原型只做一件事：把 33 个模拟键抽成目录，`toCfg` 的 33 行翻译换成一次
`G.ModManifest.applyChannels(rules, out)`，cfg 字段名与语义不变；
顺带按目录新增一行 `water.lakeFactor`（multiply）验证「加通道的边际成本」。

改动（src + 测试）：

```text
src/mod-manifest.ts         | 102 +++++++++++++++++++++++++++-----------------
src/ui/config.ts            |  35 +--------------
tests/mod-manifest.test.cjs |  25 +++++++++++
3 files changed, 89 insertions(+), 73 deletions(-)
```

新增通道 `water.lakeFactor` 的全部改动 = 目录一行 + 测试两例。
`config.ts`、hydro 消费点零改动，因为 `cfg.lakeFactor` 本来就存在，
multiply 直接缩放它。

验证命令与结果（原型工作区 `/tmp/opencode/mod-proto`）：

```text
npm run build:all            → 退出 0
npm run check:types          → 0 错误
node scripts/check-type-safety.cjs → ok，均不高于基线
node --test "tests/*.test.cjs"     → 243 通过 / 0 失败（含新增 2 例）
```

新增测试覆盖：无 mod 时 `tropicalEdge` 不出现在 cfg（走公式原路）；
mod 设 38 时 cfg 值就是 38，超范围 50 被拒；
`water.lakeFactor` 在问卷档 A（0.45）上乘 2 得到 0.9，超范围 5 被拒；
空规则不触碰目标对象。

未验证项，如实记录：条件型逐格规则的求值成本、IKR/工作室命中预览、
浏览器实机、快照跨词汇表版本的兼容处理（见第 6 节待拍板项）。

## 5. 通道目录样例行

```ts
{key:'climate.tropicalEdge', cfg:'tropicalEdge', label:'热带环流边界纬度', min:18, max:42, mode:'set'},
{key:'water.lakeFactor',     cfg:'lakeFactor',     label:'湖泊系数倍率',     min:0.1, max:4, mode:'multiply'},
{key:'geology.plateSpeed',   cfg:'plateSpeed',     label:'板块运动倍率',     min:0.2, max:3, mode:'set'},
```

## 6. 待拍板项

1. 词汇表版本化：目录变更（改范围、删键）进不进存档哈希？
   原型沿用现状（哈希存快照原文），目录只增不改时成立；删改键需版本闸门。
2. 条件引擎合并范围：regions/periods/system 三合一是否第一期就做，
   还是先收编 33 个全局键、条件型第二期？
3. 脚本层后置触发条件：出现三个以上真实 mod 需要「改行为逻辑」时再议；
   沙箱只挂在生成管线大阶段边界，不逐格回调。
4. 注册表扩围顺序：奇观、工程条目定义归属（history 域还是独立文件）。

## 7. 草稿 A：PR #28 评论（未发送）

> 响应本 PR「请优先评估声明格式、兼容策略和允许写入的范围」。
>
> 我的评估：管理器、快照、ZIP 校验、冲突诊断这套底子是对的，建议保留；
> 需要换轨的是参数接口。现在 33 个键每个要三处手写对齐，
> 应该收成一张通道目录：校验、cfg 落点、以后文档和工作室控件都从它生成。
> `set` 管覆盖（现有 33 个），`multiply` 管缩放问卷已有值
> （如 `lakeFactor`），公式默认值由 set 覆盖，消费点维持
> `cfg.x ?? 公式`，旧存档逐字节不变。
>
> 本地原型基于本分支验证过：目录一行新增 `water.lakeFactor`（multiply），
> `config.ts` 与 hydro 消费点零改动，问卷档 A（0.45）×2 = 0.9 落到 cfg；
> 全量测试 243/243、类型检查 0 错误、类型棘轮不升基线。
> 原型 diff：mod-manifest +102/-73、config -33 行手写翻译净删。
>
> 两个问题请作者表态：条件型规则（regions/periods/system 三套判断）
> 是否第一期合并成一个条件引擎；词汇表版本要不要进存档哈希。

## 8. 草稿 B：Feature issue（未发送）

标题：`[Feature] mod 接口重构：穷举参数表收编为通道目录（关联 #11 / #28）`

- **使用场景**：mod 作者与本体维护者。现接口每加一个可调参数要三处手写对齐
  （字段表、设置翻译、消费点），33 个参数后已成主要维护面；
  作者想改名单外的数值无回旋余地。
- **建议内容**：保留 #11 管理器/快照/校验底子；参数层改通道目录
  （set 覆盖公式默认值，multiply 缩放问卷已有值），目录为唯一事实源；
  条件型规则第二期合并为一个条件引擎；脚本层后置并写明触发条件。
  本地原型证据见 PR #28 评论（链接待补）。
- **影响范围**：☑ 世界生成或地形 ☑ 文明、历史或人物 ☑ 存档格式（仅新增可选字段）
  ☑ 构建、测试或文档
- **兼容性和性能**：无 mod 世界逐字节不变；旧快照靠原文进哈希与目录别名兼容；
  全局通道零额外求值，条件型的逐格成本待原型二期量测。
- **补充材料**：PR #11、PR #28、本地原型分支与测试证据、热带边界单例分析。
