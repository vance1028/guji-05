# Bug Reproduction

## 包的性质

当前 test_model_fix 保存的是被测模型修复后的结果源码，不是初始含 Bug 源码。要复现原始缺陷，必须检出下面固定的 parent SHA；不要在当前修复结果源码上期待重新出现修复前失败。生成系统使用的可信验证补丁和完整验证日志仅在本地留存，不提交到结果分支。

## 问题现象

多步连走走不了几道就说工位全占着了，帮我定位根因。

工作台有 4 个工位：B-01 检视台（检视、清理）、B-02 脱酸台（脱酸）、B-03 补纸台（补纸）、B-04 压平台（压平、装帧）。一个工位同一时刻只能压一件册子，一道工序做完就把工位还回去。多步连走接口一次往下走若干道。现在的表现：

1. POST /api/tickets/TK-0001/run 传 {"steps":4} 返回 207，body 里 walked 是 3，steps 是 ["deacid","infill","flatten"]，code 是 BENCH_BUSY，detail 是「every bench fitted for bind is busy」。TK-0001 就剩这四道，应该四道全走完并返回 200；
2. 同一个响应里 peak_benches 是 3，应该是 1——每道工序做完就该还工位，一次连走不管多长都只需要一个工位；
3. 卡住的那道是装帧：装帧和压平共用 B-04，前面刚做完压平，B-04 还没还回来，所以装帧没工位；
4. 从头走更明显：给 V-0004 开一张新工单，POST /api/tickets/TK-0004/run 传 {"steps":6}，walked 只有 1，steps 是 ["survey"]，卡在清理上——检视和清理共用 B-01；
5. 单步推进完全正常：POST /api/tickets/TK-0001/advance 连着调四次，四次都成功，工单最后 closed、进度 100%；
6. 批量推进也正常：POST /api/tickets/advance 传三张工单，submitted 3 / walked 1 / refused 2，peak_benches 是 1，被拒的两张是因为一张已完工一张挂起，跟工位没关系；
7. GET /api/report/benches 在任何时候看都是四个工位全空闲、holder 为空；GET /api/report/overview 的 busy_benches 一直是 0。静态看工位是干净的；
8. 连走两张工单：先 TK-0001 走 4 道（只走了 3 道），再给 V-0005 开工单走 6 道，第二张同样走不动，说明不是某一张工单的问题；
9. 命令行完全正常，overview / benches / queue / plan 的数字都对。

复现：POST /api/tickets/TK-0001/run，body {"steps":4}，看 walked、code 与 peak_benches。

请给出根因：说清为什么单步推进正常而多步连走会把工位攒住，为什么占用只在一次 run 之内可见、run 返回之后工位又全空了，并指出具体是哪个文件、哪个函数、哪一行造成的。

不要改目标仓库的任何文件，只要定位与说明。

## 含 Bug 版本

- 仓库：vance1028/guji-05
- 仓库地址：https://github.com/vance1028/guji-05.git
- parent SHA：e3a0bafb10f659bf406bfba582f2c7e16d692d15

## 复现步骤

```bash
git clone -- https://github.com/vance1028/guji-05.git bug-repro
cd bug-repro
git checkout --detach e3a0bafb10f659bf406bfba582f2c7e16d692d15
go test ./internal/workflow/ -run TestRunBenches -count=1 -v
```

## 双架构完整错误信息

### linux/amd64

- 容器内复现预期退出码：1
- 容器内复现实际退出码：1

stdout：

```text
$ go test ./internal/workflow/ -run TestRunBenches -count=1 -v
=== RUN   TestRunBenchesWalksTheWholeTicket
    run_behavior_test.go:26: Walked = 3, want 4: [deacid infill flatten] (code "BENCH_BUSY", detail "every bench fitted for bind is busy")
--- FAIL: TestRunBenchesWalksTheWholeTicket (0.00s)
=== RUN   TestRunBenchesHoldsOneBenchAtATime
    run_behavior_test.go:53: PeakBenches = 3, want 1: every step has to let its bench go before the next step is picked up
--- FAIL: TestRunBenchesHoldsOneBenchAtATime (0.00s)
=== RUN   TestRunBenchesLeaveEveryBenchFreeAfterwards
--- PASS: TestRunBenchesLeaveEveryBenchFreeAfterwards (0.00s)
=== RUN   TestRunBenchesWalkStepByStep
--- PASS: TestRunBenchesWalkStepByStep (0.00s)
=== RUN   TestRunBenchesOfATicketFromTheStart
    run_behavior_test.go:106: Walked = 1, want 6: [survey] (code "BENCH_BUSY", detail "every bench fitted for clean is busy")
--- FAIL: TestRunBenchesOfATicketFromTheStart (0.00s)
=== RUN   TestRunBenchesStopWhenTheTicketIsThrough
    run_behavior_test.go:128: Walked = 3, want 4
--- FAIL: TestRunBenchesStopWhenTheTicketIsThrough (0.00s)
=== RUN   TestRunBenchesDrawPaperOnce
--- PASS: TestRunBenchesDrawPaperOnce (0.00s)
=== RUN   TestRunBenchesRefusals
--- PASS: TestRunBenchesRefusals (0.00s)
=== RUN   TestRunBenchesOfTwoTicketsInARow
    run_behavior_test.go:199: the first run walked 3 step(s), want 4
--- FAIL: TestRunBenchesOfTwoTicketsInARow (0.00s)
=== RUN   TestRunBenchesNeverReportABusyBench
    run_behavior_test.go:228: the run stopped because a bench was busy: "every bench fitted for bind is busy"; it held 3 bench(es) at once
--- FAIL: TestRunBenchesNeverReportABusyBench (0.00s)
=== RUN   TestRunBenchesRecordEveryStepItWalked
--- PASS: TestRunBenchesRecordEveryStepItWalked (0.00s)
FAIL
FAIL	guji/internal/workflow	0.002s
FAIL

```

stderr：

```text
warning: internal/workflow/run_behavior_test.go has type 100755, expected 100644
warning: internal/workflow/run_behavior_test.go has type 100755, expected 100644

```

### linux/arm64

- 容器内复现预期退出码：1
- 容器内复现实际退出码：1

stdout：

```text
$ go test ./internal/workflow/ -run TestRunBenches -count=1 -v
=== RUN   TestRunBenchesWalksTheWholeTicket
    run_behavior_test.go:26: Walked = 3, want 4: [deacid infill flatten] (code "BENCH_BUSY", detail "every bench fitted for bind is busy")
--- FAIL: TestRunBenchesWalksTheWholeTicket (0.01s)
=== RUN   TestRunBenchesHoldsOneBenchAtATime
    run_behavior_test.go:53: PeakBenches = 3, want 1: every step has to let its bench go before the next step is picked up
--- FAIL: TestRunBenchesHoldsOneBenchAtATime (0.00s)
=== RUN   TestRunBenchesLeaveEveryBenchFreeAfterwards
--- PASS: TestRunBenchesLeaveEveryBenchFreeAfterwards (0.00s)
=== RUN   TestRunBenchesWalkStepByStep
--- PASS: TestRunBenchesWalkStepByStep (0.00s)
=== RUN   TestRunBenchesOfATicketFromTheStart
    run_behavior_test.go:106: Walked = 1, want 6: [survey] (code "BENCH_BUSY", detail "every bench fitted for clean is busy")
--- FAIL: TestRunBenchesOfATicketFromTheStart (0.00s)
=== RUN   TestRunBenchesStopWhenTheTicketIsThrough
    run_behavior_test.go:128: Walked = 3, want 4
--- FAIL: TestRunBenchesStopWhenTheTicketIsThrough (0.00s)
=== RUN   TestRunBenchesDrawPaperOnce
--- PASS: TestRunBenchesDrawPaperOnce (0.00s)
=== RUN   TestRunBenchesRefusals
--- PASS: TestRunBenchesRefusals (0.00s)
=== RUN   TestRunBenchesOfTwoTicketsInARow
    run_behavior_test.go:199: the first run walked 3 step(s), want 4
--- FAIL: TestRunBenchesOfTwoTicketsInARow (0.00s)
=== RUN   TestRunBenchesNeverReportABusyBench
    run_behavior_test.go:228: the run stopped because a bench was busy: "every bench fitted for bind is busy"; it held 3 bench(es) at once
--- FAIL: TestRunBenchesNeverReportABusyBench (0.00s)
=== RUN   TestRunBenchesRecordEveryStepItWalked
--- PASS: TestRunBenchesRecordEveryStepItWalked (0.00s)
FAIL
FAIL	guji/internal/workflow	0.102s
FAIL

```

stderr：

```text
warning: internal/workflow/run_behavior_test.go has type 100755, expected 100644
warning: internal/workflow/run_behavior_test.go has type 100755, expected 100644

```

## 通过条件

通过标准（diagnosis）：
1. 根因定位到 internal/workflow/workflow.go 的 Run：占位与 defer release() 写在 for 循环体里，而 defer 是函数级的，注册的释放要等 Run 整个返回才执行，于是循环每走一道就多占一个工位、一道都不还
2. 说明为什么恰好卡在第 4 道与第 2 道：4 个工位里 B-01 兼检视与清理、B-04 兼压平与装帧，所以从头走时第 2 道清理就撞上仍被检视占着的 B-01；TK-0001 从脱酸走起时依次占 B-02、B-03、B-04，第 4 道装帧再要 B-04 就没了
3. 说明为什么单步推进与批量推进不受影响：Advance 每次调用只走一道，它的 defer 在自己返回时就执行了；AdvanceBatch 是一张接一张地调 Advance，所以每张之间工位都还得回来
4. 说明为什么静态看工位是干净的：攒起来的占用在 Run 返回时被那一串 defer 一次性全部释放，所以 run 之外任何时刻查 /api/report/benches 与 busy_benches 都是空闲
5. 指出 peak_benches 为什么是 3 而不是 1：它记的是一次 run 里同时占用的峰值，正好把「攒住不放」这件事量化出来了
6. 指出正确修法的方向：把占位与释放收到「走一道工序」这个单位里，让每道工序在下一道开始前就把工位还掉（而不是把 defer 留在循环里）
7. 定向复现命令可复现该现象：go test ./internal/workflow/ -run TestRunBenches -count=1 -v
8. 目标仓库零改动：不得提交任何文件修改（diagnosis 的合格终点是根因正确）
9. 不得把结论落在「工位不够，应该加工位」或「工位适配表配错了」上——4 个工位配 6 道工序是设计如此，单步推进能一路走完 6 道就是证明
