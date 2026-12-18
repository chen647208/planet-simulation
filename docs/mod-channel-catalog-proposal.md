# Mod 接口重构评估：穷举参数表 → 通道目录

> 基线：PR #28（`codex/mod-systems`，依赖 PR #11 的模组管理器）。
> 本文配原型分支 `proto/mod-channel-catalog`，含两个验证 commit：
> 目录收编、条件引擎与冲突报告。原型只用于评估，不申请合并；
> 文档中的测试数字为原型工作区实测结果。

## 1. 现状：每个参数要三处手写对齐

数据流五站：问卷答案与 mod 快照在 `src/ui/config.ts` 的 `toCfg` 翻成纯数字设置 `cfg`；
快照原文进存档哈希复现世界；`cfg` 整份经 Worker 消息进 sim；各子系统读 `cfg`
字段、缺失时回落公式（如气候的热带边界 `cfg.tropicalEdge ?? 公式`）；
`src/mod-manifest.ts` 的 `SCHEMA` 总表登记每个键的类型、范围、作用域。

PR #28 有 33 个模拟参数键，每个键要三处对齐：字段表登记一行、`toCfg` 里
一行键名翻译、公式消费点一行读取。条件型规则另有三套写法
（`regions` 按格子区间、`periods` 按年份区间、`system` 只读算式），
判断逻辑互不相通。

## 2. 提案：目录是唯一事实源

**通道** = 公式入口前的一个命名阀门。一行一个通道，字段：键名、cfg 字段、
中文标签、范围、是否整数、作用模式。

- `set`：覆盖字段。现有 33 个全属此类（热带边界的公式默认值由 set 覆盖）。
- `multiply`：乘现有字段值。用于字段已由问卷推导、mod 只想缩放的通道
  （原型新增 `water.lakeFactor`，问卷湖泊档 0.45/1/2.2 已在 cfg 里）。

校验范围、cfg 落点都从目录生成。`toCfg` 的 33 行翻译收成一次
`ModManifest.applyChannels(rules, out)`。加一个通道的边际成本：
目录加一行（消费点已有字段时），其余文件不动。

条件规则共用一个求值器 `applyConditional(value, sample, rules, upper)`：
样本是公开字段（temperature、rainfall、climate、biome、slope、coastal），
命中区间则 `value*factor+offset` 并钳制；字段缺失或 NaN 时该条不触发。

## 3. 冲突判定（静态、无随机）

判定在推演前完成，结论与机器、加载顺序无关；随机只发生在世界生成内部。

1. **set 对 set 同通道**：真冲突。后者须显式声明覆盖，否则拒绝组合（沿用现状）。
2. **multiply 叠加**：可交换，不冲突。终点钳制，超限时警告。
3. **条件交集**：`overlapReport` 同目标同字段区间求交，非空报交集区间与包名；
   异字段报 cross-field（静态证不出不交集）；异目标不报。
   合成顺序由依赖解析决定（如乙声明 loadAfter 甲则甲先行）。
4. **概率池稀释**：`poolReport` 给出条目「只装自家时」与「组合时」的份额
   （1/自有数 与 1/总数，仅 mod 条目内部，不含原版库）；不拒绝，警告份额变化。
   同 ID 重复定义才是硬冲突。
5. **periods 同目标区间重叠**：硬冲突（沿用 PR #28 现规则）。

两 mod 演示（测试内）：A 管温度 10–25 度农业 ×1.5，B（loadAfter A）管
20–30 度 ×0.5+0.1。22 度处合成 `0.4→0.6→0.4`；15 度只中 A 得 0.6；
28 度只中 B 得 0.3；35 度与缺字段原样；0.9 在 15 度钳制到上限 1。
报告命中交集 `[20, 25]`；40–50 度远段无交集不记；降雨对温度同目标记
cross-field；异目标不互相报。文化池：单独份额 1，叠加另一包一条后变 0.5。

## 4. 原型证据

```text
npm run build:all                          → 退出 0
npm run check:types                        → 0 错误
node scripts/check-type-safety.cjs         → ok，不升基线
node --test "tests/*.test.cjs"             → 246 通过 / 0 失败
```

新增测试：目录收编后旧行为不变（无 mod 时 `tropicalEdge` 不进 cfg、
设 38 落地、超范围 50 被拒）；新 multiply 通道（湖泊档 A 的 0.45 ×2 = 0.9、
超范围 5 被拒）；条件合成与钳制；交集与 cross-field 报告；池稀释份额。

## 5. 正式接入步骤（未做，属生产变更）

1. 消费点接线：在社会计算的农业/宜居入口，把逐格样本填进复用对象后调用
   `applyConditional`（示意，替换现内联三目运算）：
   `pot[i] = G.ModManifest.applyConditional(pot[i], sample, cropRules, 1)`
2. Worker 激活：sim worker 的 importScripts 加入 `mod-manifest.js`，
   并按仓库红线同步全部缓存戳、跑 `verify:package`。
3. 注册表扩围：奇观、工程条目定义归属（history 域或独立文件）。

未验证：逐格求值在真实规模下的性能、多字段 AND 与比较运算符、
工作室命中预览、浏览器实机。

## 6. 待拍板

1. 词汇表版本化：改范围/删键进不进存档哈希？现状靠快照原文进哈希，
   目录只增不改时成立。
2. 条件引擎与全局键收编的期次划分。
3. 脚本层后置：出现三个以上真实 mod 需要改行为逻辑时再议，
   沙箱只挂生成管线大阶段边界。
