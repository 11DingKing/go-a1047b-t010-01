# Bug Reproduction

## 包的性质

当前 test_model_fix 保存的是被测模型修复后的结果源码，不是初始含 Bug 源码。要复现原始缺陷，必须检出下面固定的 parent SHA；不要在当前修复结果源码上期待重新出现修复前失败。生成系统使用的可信验证补丁和完整验证日志仅在本地留存，不提交到结果分支。

## 问题现象

旺季配载出问题了。高信用的货代排在等待队列里，前面那家 4 小时没付定金被系统释放，队列里的单子被提上来锁到了舱位，可一转头就付不了定金。

```
$ go test ./internal/service/ -run 'TestPromoted|TestDepositWindow' -count=1
--- FAIL: TestDepositWindowStartsWhenSpaceIsLocked (0.00s)
    deposit_window_test.go:55: expected deposit deadline 2026-06-01 18:00:00 +0000 UTC, got 2026-06-01 12:00:00 +0000 UTC
--- FAIL: TestPromotedWaitlistBookingGetsFreshDepositWindow (0.00s)
    deposit_window_test.go:102: promoted booking deadline 2026-06-01 12:00:00 +0000 UTC is not in the future (now 2026-06-01 13:00:00 +0000 UTC)
--- FAIL: TestPromotedBookingSurvivesNextSchedulerPass (0.00s)
    deposit_window_test.go:144: the just-promoted booking must not be released by the next sweep
--- FAIL: TestPromotedAfterCancellationGetsFreshDepositWindow (0.00s)
    deposit_window_test.go:183: promoted booking must get a future deposit deadline, got 2026-06-01 12:00:00 +0000 UTC
FAIL
```

现场表现就是这样：刚提上来的单子，付定金接口直接拒，说定金时限已过；后台巡检下一轮又把它的舱位释放掉，再提下一个，下一个也一样。这个舱位就在「提上来—立刻算过期—又被释放」之间来回弹，谁都锁不住。客户很火，明明看到有舱位却付不了钱。

另外提交之后没有马上配载、在队列里放了几个小时才配上的单子也是一样的毛病；当天提交、马上配载的单子是正常的。走取消退舱那条路提上来的单子，同样付不了定金。

按规矩，舱位一旦锁给某一家，就该从锁舱那一刻起给足 4 小时付定金，不管这单是什么时候提交、在队列里等了多久。麻烦帮我修掉，让被提升的单子能正常付定金、不会被下一轮巡检立刻收回去。已有测试跑一遍不要有回归。

## 含 Bug 版本

- 仓库：11DingKing/go-a1047b-t010-01
- 仓库地址：https://github.com/11DingKing/go-a1047b-t010-01.git
- parent SHA：5ee8881915f763bd8cd2c534d0b5afb72a117f37

## 复现步骤

```bash
git clone -- https://github.com/11DingKing/go-a1047b-t010-01.git bug-repro
cd bug-repro
git checkout --detach 5ee8881915f763bd8cd2c534d0b5afb72a117f37
go test ./internal/service/ ./internal/domain/ -run "TestDepositWindowStartsWhenSpaceIsLocked|TestPromotedWaitlistBookingGetsFreshDepositWindow|TestPromotedBookingSurvivesNextSchedulerPass|TestPromotedAfterCancellationGetsFreshDepositWindow|TestDepositRejectedAfterWindowLapses" -count=1 -timeout=120s
```

## 双架构完整错误信息

### linux/amd64

- 容器内复现预期退出码：1
- 容器内复现实际退出码：1

stdout：

```text
$ go test ./internal/service/ ./internal/domain/ -run "TestDepositWindowStartsWhenSpaceIsLocked|TestPromotedWaitlistBookingGetsFreshDepositWindow|TestPromotedBookingSurvivesNextSchedulerPass|TestPromotedAfterCancellationGetsFreshDepositWindow|TestDepositRejectedAfterWindowLapses" -count=1 -timeout=120s
--- FAIL: TestDepositWindowStartsWhenSpaceIsLocked (0.01s)
    deposit_window_test.go:55: expected deposit deadline 2026-06-01 18:00:00 +0000 UTC, got 2026-06-01 12:00:00 +0000 UTC
--- FAIL: TestPromotedWaitlistBookingGetsFreshDepositWindow (0.00s)
    deposit_window_test.go:102: promoted booking deadline 2026-06-01 12:00:00 +0000 UTC is not in the future (now 2026-06-01 13:00:00 +0000 UTC)
--- FAIL: TestPromotedBookingSurvivesNextSchedulerPass (0.00s)
    deposit_window_test.go:144: the just-promoted booking must not be released by the next sweep
--- FAIL: TestPromotedAfterCancellationGetsFreshDepositWindow (0.00s)
    deposit_window_test.go:183: promoted booking must get a future deposit deadline, got 2026-06-01 12:00:00 +0000 UTC
FAIL
FAIL	arcticexpress/internal/service	0.042s
ok  	arcticexpress/internal/domain	0.036s [no tests to run]
FAIL

```

stderr：

```text
(empty)
```

### linux/arm64

- 容器内复现预期退出码：1
- 容器内复现实际退出码：1

stdout：

```text
$ go test ./internal/service/ ./internal/domain/ -run "TestDepositWindowStartsWhenSpaceIsLocked|TestPromotedWaitlistBookingGetsFreshDepositWindow|TestPromotedBookingSurvivesNextSchedulerPass|TestPromotedAfterCancellationGetsFreshDepositWindow|TestDepositRejectedAfterWindowLapses" -count=1 -timeout=120s
--- FAIL: TestDepositWindowStartsWhenSpaceIsLocked (0.00s)
    deposit_window_test.go:55: expected deposit deadline 2026-06-01 18:00:00 +0000 UTC, got 2026-06-01 12:00:00 +0000 UTC
--- FAIL: TestPromotedWaitlistBookingGetsFreshDepositWindow (0.00s)
    deposit_window_test.go:102: promoted booking deadline 2026-06-01 12:00:00 +0000 UTC is not in the future (now 2026-06-01 13:00:00 +0000 UTC)
--- FAIL: TestPromotedBookingSurvivesNextSchedulerPass (0.00s)
    deposit_window_test.go:144: the just-promoted booking must not be released by the next sweep
--- FAIL: TestPromotedAfterCancellationGetsFreshDepositWindow (0.00s)
    deposit_window_test.go:183: promoted booking must get a future deposit deadline, got 2026-06-01 12:00:00 +0000 UTC
FAIL
FAIL	arcticexpress/internal/service	0.002s
ok  	arcticexpress/internal/domain	0.002s [no tests to run]
FAIL

```

stderr：

```text
(empty)
```

## 通过条件

定向测试与全量回归在 linux/amd64、linux/arm64 双架构下均通过。
订舱被锁定舱位后，DepositDeadline 等于锁舱时刻 + 4 小时；SpaceLockedAt 记录的就是锁舱时刻。
在队列里等待数小时后才被配载、或被等待队列提升（定金超时释放与主动取消两条路径）的订舱，其定金窗口从提升时刻重新起算，可以正常付定金。
刚被提升的订舱不会被紧随其后的下一轮定金巡检释放，其占用的舱位仍然计入航次已用运力。
真正超时的付款仍然被拒：恰好落在截止时刻算未超时，晚一秒算超时。
不得放宽或删除既有断言，不得改测试来迁就实现。
