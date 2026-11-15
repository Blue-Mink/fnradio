# fnradio Go 源码存档

本目录是「世界之声」应用 Go 单二进制版（0.0.1 起）的完整源码存档，与
`source/app/bin/fnradio` 编译产物同源，用于追溯与重建。

## 结构

- `main.go` — 入口（单进程集成 /rb、/imgproxy、电台中继、网关 sidecar）
- `internal/core` — 电台数据模型（track、metadata）
- `internal/cover` — 封面渲染（自研 gosvg SVG 渲染器 + 内嵌素材）
- `internal/relay` — 飞牛音乐 socket 中继（含 10s 自愈 watchdog）
- `internal/gwproxy` — 统一网关 sidecar
- `internal/server` — HTTP 服务 + 前端（go:embed 内嵌 web/）
- `internal/takeover` — 飞牛音乐 socket 接管/恢复（SO_PEERCRED 身份识别）
- `scripts/` — 封面素材提取等辅助脚本

## 依赖

- 模块 `github.com/Blue-Mink/fnradio`（Go 1.27.3）
- `github.com/Blue-Mink/gosvg`（自研纯 Go SVG 渲染器，独立仓库，见
  `bluemink/gosvg`；`go.mod` 中 `replace github.com/Blue-Mink/gosvg => ../gosvg`
  指向其本地克隆，构建时需先就位该依赖）
- `golang.org/x/image`、`golang.org/x/sys`、`golang.org/x/text`

## 重建二进制

```bash
cd go-src
go build -trimpath -ldflags "-s -w" -o fnradio .
```

产物替换 `source/app/bin/fnradio` 后走 `build_gradio.py` 重打包 FPK。

## 版本对应

| 版本 | 主要变更 |
|------|----------|
| 0.0.20 | 首页标签卡双击收藏（红心外圈）+「收藏」页分组 + 标签卡黑白单 |
| 0.0.19 | 手势回退：下滑切下一首不退出卡片 / 取消双击退出 / 移除右上角 ✕ |
| 0.0.18 | 播放大卡片重设计 + 播放队列 + 手势重做（player-sheet 移出 bottom-dock / pointer 方向锁 / 下滑下一首 / 双击退出）|
| 0.0.17 | 播放小卡片改为底部一体化面板（紧贴 Dock / 去进度线）|
| 0.0.16 | 首页分类按音乐家族拆 5 组 + 拖动改过阻尼二阶弹簧 |
| 0.0.15 | 拖动让位改 rAF 指数弹簧（速度连续）+ 顶栏按钮去圆形外框 |
| 0.0.14 | 拖动改 dnd-kit rectSortingStrategy 模型（固定槽位 / DOM 顺序恒定）|
| 0.0.13 | 拖动视觉重做：ghost 占位洞 + DragOverlay 浮层 + FLIP + data-hue 身份色 |
| 0.0.12 | 首页卡片手势重做（直接拖动 / 移除叉自动收起 / 无 6 点手柄）|
| 0.0.11 | 图标圆角平滑度精修（SavGol+PCHIP+超采样 AA）|
| 0.0.10 | 立体陶土风「爱心地球 + 音符」图标定版 |
| 0.0.9 | 世界之声中继开关 / 偏好页黑名单 / 首页分类长按删除 |
| 0.0.8 | 首页多分组 + 专属图标 + 手动添加电台 + 数据源列表 |
| 0.0.18 | 播放大卡片重设计 + 播放队列 + 手势重做（player-sheet 移出 bottom-dock / pointer 方向锁 / 下滑下一首 / 双击退出）|
| 0.0.17 | 播放小卡片改为底部一体化面板（紧贴 Dock / 去进度线）|
| 0.0.16 | 首页分类按音乐家族拆 5 组 + 拖动改过阻尼二阶弹簧 |
| 0.0.15 | 拖动让位改 rAF 指数弹簧（速度连续）+ 顶栏按钮去圆形外框 |
| 0.0.14 | 拖动改 dnd-kit rectSortingStrategy 模型（固定槽位 / DOM 顺序恒定）|
| 0.0.13 | 拖动视觉重做：ghost 占位洞 + DragOverlay 浮层 + FLIP + data-hue 身份色 |
| 0.0.12 | 首页卡片手势重做（直接拖动 / 移除叉自动收起 / 无 6 点手柄）|
| 0.0.11 | 图标圆角平滑度精修（SavGol+PCHIP+超采样 AA）|
| 0.0.10 | 立体陶土风「爱心地球 + 音符」图标定版 |
| 0.0.9 | 世界之声中继开关 / 偏好页黑名单 / 首页分类长按删除 |
| 0.0.8 | 首页多分组 + 专属图标 + 手动添加电台 + 数据源列表 |
| 0.0.7 | relay socket 竞态修复（SetUnlinkOnClose + 停机判归属 + 10s 自愈 watchdog）|
| 0.0.6 | 网关封面图标 307 修复 + 列表连通状态圆点 |
| 0.0.1 | 架构重写为 Go 单二进制（去 Docker/Python）|
