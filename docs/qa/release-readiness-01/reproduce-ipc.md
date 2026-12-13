# 复现导入 IPC 顺序

为每次启动分配新的合成数据目录。在 GitHub main 基线与修复提交上分别执行。测试控制点只加入临时副本的 Wails 绑定，调用仍由正常 Go 服务和 SQLite 执行。

在临时副本的 `frontend/bindings/github.com/yumestk/shionari/app.ts` 将 SaveImport 的返回表达式改成下列形式。

```ts
return $CancellablePromise.resolve((async () => {
    await (globalThis as any).qaWaitForImport?.();
    return $Call.ByID(4173649645, input, ticket, downloadCover, allowDuplicate);
})());
```

在 WebView 测试驱动脚本中设置屏障。

```js
globalThis.qaImportCalls = 0;
globalThis.qaWaitForImport = () => {
  globalThis.qaImportCalls++;
  return new Promise(resolve => { globalThis.qaReleaseImport = resolve; });
};
```

1. 从空库手动添加「迟到保存 A」，提交并等待 qaReleaseImport 可调用。切到个人档案，确认作品数为 0。
2. **草稿场景。** 回到游戏库的添加页面，在手动模式填写「第二份未保存草稿」。执行 qaReleaseImport()。草稿应保留。取消后从库中能找到 A。基线在结果到达后切到 A 的详情。
3. **档案场景。** 使用另一个空库重复步骤 1，在个人档案页释放保存。作品数应自动变为 1。基线在观察窗内保持 0。
4. 分别检查 qaImportCalls 等于 1。使用 SQLite 只读查询检查各库恰好提交一条 A。

本轮使用 Wails production 标签、真实 WebView、React 控件及 IPC。界面驱动、时序屏障及日志采集来自隔离的临时探针。
